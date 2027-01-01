// Self-monitoring for the admin dashboard (docs/14): GET /ui-api/monitor
// reports this process (the "pod" is the single control-plane binary —
// there is no separate agent) — pid/parent, version, Go runtime heap/GC/
// goroutine stats, OS process CPU/RSS/virtual/FDs from the Prometheus
// process collector, a server-side 1-second sample ring for the last
// hour, and a goroutine-stack flame tree built from runtime/pprof.
package controlplane

import (
	"bytes"
	"log/slog"
	"net/http"
	"os"
	"runtime"
	"runtime/pprof"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/pointflick/control-plane/internal/model"
	"github.com/pointflick/control-plane/internal/utils"
)

const (
	monitorWindow       = time.Hour
	monitorTick         = time.Second
	monitorVersion      = "0.1.0-ws1"
	monitorFlameMaxD    = 8
	monitorFlameMaxC    = 16
	monitorFlameTick    = 5 * time.Second
	monitorFlameMaxWin  = 900 // seconds; longest aggregatable flame window (15m)
	monitorFlameDefault = 300 // seconds; dashboard default window (5m)
)

// stackSample is one timed capture of every goroutine's frame list
// (root-first), used to build time-windowed flame graphs.
type stackSample struct {
	T      int64
	Stacks [][]string
}

type monitorRing struct {
	mu         sync.Mutex
	samples    []model.MonitorSample
	stacks     []stackSample
	prevCPU    float64
	prevT      time.Time
	prevCPUSet bool
}

var globalMonitor monitorRing
var monitorOnce sync.Once

// startMonitorSampler launches the process-global 1s sampler once (every
// Server in this process — prod has exactly one — shares the ring; the
// metrics are process-wide anyway). sampleFn is the first Server's
// process sampler.
func startMonitorSampler(logger *slog.Logger, sampleFn func() (model.MonitorSample, float64)) {
	monitorOnce.Do(func() {
		utils.Go(logger, "monitor sampler", func() {
			t := time.NewTicker(monitorTick)
			defer t.Stop()
			ft := time.NewTicker(monitorFlameTick)
			defer ft.Stop()
			// Capture one stack sample immediately so a fresh process can
			// serve a windowed flame without waiting for the first tick.
			utils.Recover(logger, "monitor flame sample", func() {
				globalMonitor.recordStacks(time.Now().Unix(), captureStacks())
			})
			for {
				select {
				case <-t.C:
					utils.Recover(logger, "monitor sample", func() {
						samp, cpuSeconds := sampleFn()
						globalMonitor.record(samp, cpuSeconds)
					})
				case now := <-ft.C:
					utils.Recover(logger, "monitor flame sample", func() {
						globalMonitor.recordStacks(now.Unix(), captureStacks())
					})
				}
			}
		})
	})
}

func (r *monitorRing) record(samp model.MonitorSample, cpuSeconds float64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.samples = append(r.samples, samp)
	cutoff := samp.T - int64(monitorWindow.Seconds())
	i := 0
	for i < len(r.samples) && r.samples[i].T < cutoff {
		i++
	}
	if i > 0 {
		r.samples = append([]model.MonitorSample(nil), r.samples[i:]...)
	}
	r.prevCPU, r.prevT, r.prevCPUSet = cpuSeconds, time.Unix(samp.T, 0), true
}

func (r *monitorRing) snapshot() []model.MonitorSample {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]model.MonitorSample, len(r.samples))
	copy(out, r.samples)
	return out
}

func (r *monitorRing) recordStacks(t int64, stacks [][]string) {
	if len(stacks) == 0 {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.stacks = append(r.stacks, stackSample{T: t, Stacks: stacks})
	cutoff := t - monitorFlameMaxWin
	i := 0
	for i < len(r.stacks) && r.stacks[i].T < cutoff {
		i++
	}
	if i > 0 {
		r.stacks = append([]stackSample(nil), r.stacks[i:]...)
	}
}

// stacksIn returns the stack samples inside the last windowSec seconds.
func (r *monitorRing) stacksIn(windowSec int) []stackSample {
	r.mu.Lock()
	defer r.mu.Unlock()
	cutoff := time.Now().Unix() - int64(windowSec)
	out := []stackSample{}
	for _, s := range r.stacks {
		if s.T >= cutoff {
			out = append(out, s)
		}
	}
	return out
}

func mb(v float64) float64 { return v / 1048576.0 }

// processGauges reads the named Prometheus gauges/counters from the
// registry (process_* from the process collector, go_* from the Go
// collector) without scraping text.
func (s *Server) processGauges() map[string]float64 {
	out := map[string]float64{}
	if s.cp.Metrics == nil || s.cp.Metrics.Registry == nil {
		return out
	}
	fams, err := s.cp.Metrics.Registry.Gather()
	if err != nil {
		return out
	}
	for _, fam := range fams {
		metrics := fam.GetMetric()
		if len(metrics) == 0 {
			continue
		}
		m := metrics[0]
		switch {
		case m.GetGauge() != nil:
			out[fam.GetName()] = m.GetGauge().GetValue()
		case m.GetCounter() != nil:
			out[fam.GetName()] = m.GetCounter().GetValue()
		}
	}
	return out
}

// sampleProcess builds one sample from runtime + process collectors and
// returns the cumulative process CPU seconds (for delta computation).
func (s *Server) sampleProcess() (model.MonitorSample, float64) {
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	g := s.processGauges()
	cpuSeconds := g["process_cpu_seconds_total"]
	now := time.Now()
	cpuPct := 0.0
	globalMonitor.mu.Lock()
	if globalMonitor.prevCPUSet && now.After(globalMonitor.prevT) {
		cpuPct = 100.0 * (cpuSeconds - globalMonitor.prevCPU) / now.Sub(globalMonitor.prevT).Seconds()
		if cpuPct < 0 {
			cpuPct = 0
		}
	}
	globalMonitor.mu.Unlock()
	samp := model.MonitorSample{
		T:            now.Unix(),
		CPUPercent:   round3(cpuPct),
		HeapAllocMB:  round3(mb(float64(ms.HeapAlloc))),
		HeapSysMB:    round3(mb(float64(ms.HeapSys))),
		ResidentMB:   round3(mb(g["process_resident_memory_bytes"])),
		Goroutines:   runtime.NumGoroutine(),
		Threads:      int(g["go_threads"]),
		GCCPUPercent: round3(ms.GCCPUFraction * 100),
		NumGC:        ms.NumGC,
		HeapObjects:  int(ms.HeapObjects),
		OpenFDs:      g["process_open_fds"],
	}
	return samp, cpuSeconds
}

func round3(v float64) float64 {
	return float64(int64(v*1000+0.5)) / 1000
}

// --- goroutine flame tree -------------------------------------------------

func goroutineFrames(sb *bytes.Buffer) [][]string {
	var stacks [][]string
	var cur []string
	for _, line := range strings.Split(sb.String(), "\n") {
		if strings.HasPrefix(line, "goroutine ") {
			if len(cur) > 0 {
				stacks = append(stacks, cur)
				cur = nil
			}
			continue
		}
		if line == "" || strings.HasPrefix(line, "\t") || strings.HasPrefix(line, " ") ||
			strings.HasPrefix(line, "created by") {
			continue
		}
		cur = append(cur, line)
	}
	if len(cur) > 0 {
		stacks = append(stacks, cur)
	}
	// Reverse each stack: flame root = outermost caller (printed last).
	for i, st := range stacks {
		for j, k := 0, len(st)-1; j < k; j, k = j+1, k-1 {
			st[j], st[k] = st[k], st[j]
		}
		if len(st) > monitorFlameMaxD {
			st = st[:monitorFlameMaxD]
		}
		stacks[i] = st
	}
	return stacks
}

type flameBuilder struct {
	node     *model.FlameNode
	children map[string]*flameBuilder
}

func buildFlame(stacks [][]string) *model.FlameNode {
	root := &model.FlameNode{Name: "goroutines"}
	rootB := &flameBuilder{node: root, children: map[string]*flameBuilder{}}
	for _, st := range stacks {
		root.Value++
		b := rootB
		for _, frame := range st {
			child, ok := b.children[frame]
			if !ok {
				child = &flameBuilder{
					node:     &model.FlameNode{Name: frame},
					children: map[string]*flameBuilder{},
				}
				b.children[frame] = child
				b.node.Children = append(b.node.Children, child.node)
			}
			child.node.Value++
			b = child
		}
	}
	normalizeFlame(root)
	return root
}

func normalizeFlame(n *model.FlameNode) {
	if len(n.Children) == 0 {
		return
	}
	sort.Slice(n.Children, func(i, j int) bool {
		return n.Children[i].Value > n.Children[j].Value
	})
	if len(n.Children) > monitorFlameMaxC {
		other := 0
		for _, c := range n.Children[monitorFlameMaxC:] {
			other += c.Value
		}
		n.Children = append(n.Children[:monitorFlameMaxC],
			&model.FlameNode{Name: "(other)", Value: other})
	}
	for _, c := range n.Children {
		normalizeFlame(c)
	}
}

// captureStacks snapshots every goroutine's frames right now (root-first,
// depth-capped) — one flame sample.
func captureStacks() [][]string {
	var buf bytes.Buffer
	if pprof.Lookup("goroutine") == nil {
		return nil
	}
	_ = pprof.Lookup("goroutine").WriteTo(&buf, 2)
	return goroutineFrames(&buf)
}

func goroutineFlame() *model.FlameNode {
	return buildFlame(captureStacks())
}

// windowedFlame aggregates stack samples over a time window: a frame's
// value is the number of goroutine-samples whose stack passes through it,
// so widths read as time-share over the window. Returns the tree, the
// sample count, and seconds actually covered (0 when no samples).
func windowedFlame(windowSec int) (*model.FlameNode, int, int) {
	samples := globalMonitor.stacksIn(windowSec)
	if len(samples) == 0 {
		return nil, 0, 0
	}
	root := &model.FlameNode{Name: "goroutines"}
	rootB := &flameBuilder{node: root, children: map[string]*flameBuilder{}}
	for _, samp := range samples {
		for _, st := range samp.Stacks {
			root.Value++
			b := rootB
			for _, frame := range st {
				child, ok := b.children[frame]
				if !ok {
					child = &flameBuilder{
						node:     &model.FlameNode{Name: frame},
						children: map[string]*flameBuilder{},
					}
					b.children[frame] = child
					b.node.Children = append(b.node.Children, child.node)
				}
				child.node.Value++
				b = child
			}
		}
	}
	normalizeFlame(root)
	covered := 0
	if len(samples) > 0 {
		covered = int(time.Now().Unix() - samples[0].T)
	}
	return root, len(samples), covered
}

// uiMonitor serves GET /ui-api/monitor (auth via uiAuth group).
func (s *Server) uiMonitor(c *gin.Context) {
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	g := s.processGauges()
	samp, _ := s.sampleProcess()
	counts, _ := s.cp.Health()
	s.mu.Lock()
	nrx, nedge := len(s.rxConns), len(s.edgeConns)
	s.mu.Unlock()

	startedAt := int64(g["process_start_time_seconds"])
	if startedAt == 0 {
		startedAt = s.start.Unix()
	}
	var lastGCAgo float64
	if ms.LastGC > 0 {
		lastGCAgo = time.Since(time.Unix(0, int64(ms.LastGC))).Seconds()
	}
	resp := model.MonitorResponse{
		Version:           monitorVersion,
		PID:               os.Getpid(),
		PPID:              os.Getppid(),
		StartedAt:         startedAt,
		UptimeS:           int64(time.Since(s.start).Seconds()),
		GOOS:              runtime.GOOS,
		GOARCH:            runtime.GOARCH,
		GoVersion:         runtime.Version(),
		NumCPU:            runtime.NumCPU(),
		Gomaxprocs:        runtime.GOMAXPROCS(0),
		Goroutines:        runtime.NumGoroutine(),
		Threads:           int(g["go_threads"]),
		HeapAllocMB:       round3(mb(float64(ms.HeapAlloc))),
		HeapSysMB:         round3(mb(float64(ms.HeapSys))),
		HeapIdleMB:        round3(mb(float64(ms.HeapIdle))),
		HeapInuseMB:       round3(mb(float64(ms.HeapInuse))),
		HeapReleasedMB:    round3(mb(float64(ms.HeapReleased))),
		HeapObjects:       int(ms.HeapObjects),
		StackMB:           round3(mb(float64(ms.StackInuse))),
		TotalAllocMB:      round3(mb(float64(ms.TotalAlloc))),
		NextGCMB:          round3(mb(float64(ms.NextGC))),
		LastGCAgoS:        round3(lastGCAgo),
		NumGC:             ms.NumGC,
		PauseTotalS:       round3(float64(ms.PauseTotalNs) / 1e9),
		GCCPUPercent:      round3(ms.GCCPUFraction * 100),
		CPUPercent:        samp.CPUPercent,
		ProcessCPUSeconds: g["process_cpu_seconds_total"],
		ResidentMB:        samp.ResidentMB,
		VirtualMB:         round3(mb(g["process_virtual_memory_bytes"])),
		OpenFDs:           g["process_open_fds"],
		MaxFDs:            g["process_max_fds"],
		Workloads:         counts,
		Streams:           model.StreamCounts{Rx: nrx, Edge: nedge},
		Series:            globalMonitor.snapshot(),
	}
	// ?flame=1: instantaneous stacks. ?flame=<seconds>=60..900: aggregate
	// the 5s stack samples over that window (default dashboard: 300).
	if n, err := strconv.Atoi(c.Query("flame")); err == nil && n == 1 {
		resp.Flame = goroutineFlame()
	} else if err == nil && n >= 60 {
		if n > monitorFlameMaxWin {
			n = monitorFlameMaxWin
		}
		if tree, samples, covered := windowedFlame(n); tree != nil {
			resp.Flame = tree
			resp.FlameSamples = samples
			resp.FlameWindowS = covered
		} else {
			// No samples yet (fresh process): fall back to instantaneous.
			resp.Flame = goroutineFlame()
		}
	}
	c.JSON(http.StatusOK, resp)
}
