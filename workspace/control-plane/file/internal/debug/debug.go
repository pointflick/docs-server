// Standard Go debug endpoints (admin-gated by the caller in cp/server.go):
//
//	/debug/pprof/         index (goroutine/heap/... profile links)
//	/debug/pprof/cmdline  process command line
//	/debug/pprof/profile  CPU profile (?seconds=30)
//	/debug/pprof/symbol   symbol lookup
//	/debug/pprof/trace    execution trace (?seconds=1)
//	/debug/pprof/{goroutine,heap,allocs,block,mutex,threadcreate}
//	/debug/vars           expvar (memstats, cmdline, counters)
//
// These expose runtime internals; keep them admin-gated and on the
// trusted LAN / behind the TLS terminator.
package debug

import (
	"expvar"
	"net/http"
	"net/http/pprof"
)

// Mux returns a mux with the full standard pprof + expvar suite.
func Mux() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/debug/pprof/", pprof.Index)
	mux.HandleFunc("/debug/pprof/cmdline", pprof.Cmdline)
	mux.HandleFunc("/debug/pprof/profile", pprof.Profile)
	mux.HandleFunc("/debug/pprof/symbol", pprof.Symbol)
	mux.HandleFunc("/debug/pprof/trace", pprof.Trace)
	for _, name := range []string{"goroutine", "heap", "allocs", "block", "mutex", "threadcreate"} {
		mux.Handle("/debug/pprof/"+name, pprof.Handler(name))
	}
	mux.Handle("/debug/vars", expvar.Handler())
	return mux
}
