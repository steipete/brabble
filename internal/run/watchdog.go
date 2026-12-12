package run

import (
	"time"
)

func (s *Server) warnIfSilent(now time.Time) {
	last := s.startedAt
	if heard := s.lastHeard.Load(); heard != 0 {
		last = time.Unix(0, heard)
	}
	if now.Sub(last) > 2*time.Minute {
		s.logger.Warnf("no speech detected for %s", now.Sub(last).Round(time.Second))
	}
}

func (s *Server) watchdog(ctxDone <-chan struct{}) {
	ticker := time.NewTicker(60 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctxDone:
			return
		case <-ticker.C:
			s.warnIfSilent(time.Now())
		}
	}
}
