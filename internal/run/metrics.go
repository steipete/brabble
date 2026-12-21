package run

import (
	"fmt"
	"net/http"
	"sync/atomic"
	"time"
)

type metrics struct {
	heard    atomic.Int64
	sent     atomic.Int64
	skipped  atomic.Int64
	dropped  atomic.Int64
	lastHook atomic.Int64 // ms
}

func (s *Server) metricsServe(ctxDone <-chan struct{}, addr string) {
	mux := http.NewServeMux()
	mux.HandleFunc("/metrics", func(w http.ResponseWriter, r *http.Request) {
		write := func(format string, args ...any) {
			_, _ = fmt.Fprintf(w, format, args...)
		}
		write("brabble_heard_total %d\n", s.metrics.heard.Load())
		write("brabble_hooks_sent_total %d\n", s.metrics.sent.Load())
		write("brabble_hooks_skipped_total %d\n", s.metrics.skipped.Load())
		write("brabble_hooks_dropped_total %d\n", s.metrics.dropped.Load())
		write("brabble_hook_queue_depth %d\n", len(s.hookCh))
		write("brabble_hook_queue_capacity %d\n", cap(s.hookCh))
		write("brabble_hook_last_ms %d\n", s.metrics.lastHook.Load())
		lastHeard := s.lastHeard.Load()
		write("brabble_last_heard_unix_nano %d\n", lastHeard)
	})
	server := &http.Server{
		Addr:              addr,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() {
		<-ctxDone
		_ = server.Close()
	}()
	s.logger.Infof("metrics listening on http://%s/metrics", addr)
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		s.logger.Warnf("metrics server: %v", err)
	}
}
