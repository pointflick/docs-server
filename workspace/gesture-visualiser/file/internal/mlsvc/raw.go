package mlsvc

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"log"
	"math"
	"os"
	"path/filepath"
	"sync"
	"time"

	"gesture-visualiser/internal/ml/pipeline"
)

// Raw stream persistence: every ingested sample is appended to disk
// (data/raw/) so nothing is lost — reset segments, unknown motions, and
// idle periods included — for later analysis or rep re-extraction.
// File format per record (68 bytes, little-endian):
//
//	tms int64 | seq uint32 | flags uint32 (bit0 gravity, bit1 quaternion) | 13 x float32 channels
//
// Files rotate at ~16 MB. Writes are buffered and flushed at most ~1/s.
const (
	rawRotateBytes = 16 << 20
	rawFlushEvery  = time.Second
)

type rawRecorder struct {
	mu        sync.Mutex
	dir       string
	file      *os.File
	buf       *bufio.Writer
	written   int
	seq       int
	lastFlush time.Time
}

func newRawRecorder(dir string) *rawRecorder {
	return &rawRecorder{dir: dir}
}

func (r *rawRecorder) openLocked() error {
	if r.file != nil {
		return nil
	}
	if err := os.MkdirAll(r.dir, 0o755); err != nil {
		return err
	}
	name := fmt.Sprintf("raw-%s-%04d.bin", time.Now().Format("20060102-150405"), r.seq)
	r.seq++
	f, err := os.Create(filepath.Join(r.dir, name))
	if err != nil {
		return err
	}
	r.file = f
	r.buf = bufio.NewWriterSize(f, 64*1024)
	r.written = 0
	r.lastFlush = time.Now()
	return nil
}

func (r *rawRecorder) Write(s pipeline.Sample) {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.openLocked(); err != nil {
		log.Printf("ml raw: open: %v", err)
		return
	}
	rec := encodeRawRecord(s)
	if _, err := r.buf.Write(rec[:]); err != nil {
		log.Printf("ml raw: write: %v", err)
		return
	}
	r.written += len(rec)
	if r.written >= rawRotateBytes {
		r.closeLocked()
	} else if time.Since(r.lastFlush) >= rawFlushEvery {
		r.FlushLocked()
	}
}

func (r *rawRecorder) FlushLocked() {
	if r.buf != nil {
		_ = r.buf.Flush()
		r.lastFlush = time.Now()
	}
}

// encodeRawRecord encodes one sample into the 68-byte raw stream record:
// tms int64 | seq uint32 | flags uint32 (bit0 gravity, bit1 quaternion) |
// 13 x float32 channels. Shared by the full-stream recorder and eval sessions.
func encodeRawRecord(s pipeline.Sample) [68]byte {
	var flags uint32
	if s.HasGrav {
		flags |= 1
	}
	if s.HasQuat {
		flags |= 2
	}
	var rec [68]byte
	binary.LittleEndian.PutUint64(rec[0:8], s.Tms)
	binary.LittleEndian.PutUint32(rec[8:12], s.Seq)
	binary.LittleEndian.PutUint32(rec[12:16], flags)
	channels := [pipeline.WindowChannels]float32{
		s.AX, s.AY, s.AZ, s.GX, s.GY, s.GZ,
		s.GravX, s.GravY, s.GravZ,
		s.QW, s.QX, s.QY, s.QZ,
	}
	for i, v := range channels {
		binary.LittleEndian.PutUint32(rec[16+i*4:20+i*4], math.Float32bits(v))
	}
	return rec
}

// Flush forces buffered samples to disk (tests, graceful paths).
func (r *rawRecorder) Flush() {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.FlushLocked()
}

// Close flushes and closes the current raw file.
func (r *rawRecorder) Close() {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.closeLocked()
}

// Close flushes and closes the raw stream + detection history files.
func (s *Service) Close() {
	if s.raw != nil {
		s.raw.Close()
	}
	if s.eval != nil {
		s.eval.Close()
	}
	if s.detHist != nil {
		s.detHist.close()
	}
}

func (r *rawRecorder) closeLocked() {
	if r.buf != nil {
		_ = r.buf.Flush()
	}
	if r.file != nil {
		_ = r.file.Close()
	}
	r.file, r.buf = nil, nil
}
