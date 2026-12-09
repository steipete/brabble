package run

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/signal"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"brabble/internal/asr"
	"brabble/internal/config"
	"brabble/internal/control"
	"brabble/internal/hook"
	"brabble/internal/logging"
)

// Server manages audio capture, hook dispatch, metrics, and control endpoints.
type Server struct {
	cfg       *config.Config
	logger    *logging.Logger
	hook      *hook.Runner
	startedAt time.Time
	lastHeard atomic.Int64

	transcriptsMu sync.Mutex
	transcripts   []control.Transcript

	metrics metrics
	hookCh  chan hook.Job

	wg sync.WaitGroup
}

// Serve runs the daemon until interrupted.
func Serve(cfg *config.Config, logger *logging.Logger) error {
	if err := config.MustStatePaths(cfg); err != nil {
		return err
	}
	// Write pid file.
	if err := os.WriteFile(cfg.Paths.PidPath, []byte(fmt.Sprintf("%d", os.Getpid())), 0o600); err != nil {
		return err
	}
	defer func() {
		if err := os.Remove(cfg.Paths.PidPath); err != nil && !errors.Is(err, os.ErrNotExist) {
			logger.Warnf("remove pid file: %v", err)
		}
	}()
	// Ensure socket removed
	if err := os.Remove(cfg.Paths.SocketPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		logger.Debugf("remove stale socket: %v", err)
	}

	srv := &Server{
		cfg:         cfg,
		logger:      logger,
		hook:        hook.NewRunner(cfg, logger),
		startedAt:   time.Now(),
		transcripts: make([]control.Transcript, 0, cfg.UI.StatusTail),
		hookCh:      make(chan hook.Job, max(1, hookQueueSize(cfg))),
	}
	srv.metrics.reset()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Control socket
	srv.goWorker(func() { srv.controlLoop(ctx) })

	// Hook worker
	srv.goWorker(func() { srv.hookWorker(ctx) })

	// Metrics server
	if cfg.Metrics.Enabled {
		srv.goWorker(func() { srv.metricsServe(ctx.Done(), cfg.Metrics.Addr, logger) })
	}

	// Watchdog
	srv.goWorker(func() { srv.watchdog(ctx.Done()) })

	// Audio/ASR loop
	srv.goWorker(func() { srv.asrLoop(ctx) })

	// Handle signals
	sigCh := make(chan os.Signal, 2)
	signal.Notify(sigCh, syscall.SIGTERM, syscall.SIGINT)
	defer signal.Stop(sigCh)
	select {
	case s := <-sigCh:
		logger.Infof("received signal %s, shutting down", s)
		cancel()
	case <-ctx.Done():
	}
	// Wait for workers to release sockets, audio, and model resources.
	srv.wg.Wait()
	return nil
}

func (s *Server) goWorker(worker func()) {
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		worker()
	}()
}

func (s *Server) asrLoop(ctx context.Context) {
	rec, err := asr.NewRecognizer(s.cfg, s.logger)
	if err != nil {
		s.logger.Errorf("asr init: %v", err)
		return
	}
	segCh := make(chan asr.Segment, 8)
	runDone := make(chan error, 1)
	go func() {
		runDone <- rec.Run(ctx, segCh)
	}()

	for {
		select {
		case <-ctx.Done():
			if err := <-runDone; err != nil && !errors.Is(err, context.Canceled) {
				s.logger.Errorf("asr run: %v", err)
			}
			return
		case err := <-runDone:
			if err != nil && !errors.Is(err, context.Canceled) {
				s.logger.Errorf("asr run: %v", err)
			}
			return
		case seg := <-segCh:
			s.handleSegment(ctx, seg)
		}
	}
}

func (s *Server) handleSegment(ctx context.Context, seg asr.Segment) {
	text := strings.TrimSpace(seg.Text)
	if text == "" {
		return
	}
	original := text
	s.lastHeard.Store(time.Now().UnixNano())
	s.metrics.incHeard()
	s.logger.Infof("heard: %q", text)
	if !seg.Partial {
		s.recordTranscript(text)
	}
	if s.cfg.Wake.Enabled {
		if !wakeMatches(text, s.cfg.Wake.Word, s.cfg.Wake.Aliases) {
			return
		}
		s.logger.Infof("wake word matched: %q", s.cfg.Wake.Word)
		text = removeWakeWord(text, s.cfg.Wake.Word, s.cfg.Wake.Aliases)
	}
	// Select hook based on wake tokens (first match wins).
	hk, idx := hook.SelectHookConfig(s.cfg, original)
	if hk == nil {
		s.logger.Warn("no matching hook configured; skipping")
		return
	}
	s.hook.SelectHook(hk)
	s.logger.Infof("hook selected: #%d cmd=%q", idx, hk.Command)

	if seg.Partial {
		return
	}
	if hk.MinChars > 0 && len(text) < hk.MinChars {
		return
	}

	if !s.hook.ShouldRun() {
		s.logger.Debug("hook skipped (cooldown)")
		s.metrics.incSkipped()
		return
	}
	s.logger.Infof("dispatching hook payload: %q", text)
	job := hook.Job{
		Text:      text,
		Timestamp: time.Now(),
		Hook:      hk,
	}
	select {
	case s.hookCh <- job:
	default:
		s.metrics.incDropped()
		s.logger.Warn("hook queue full, dropping job")
	}
}

func removeWakeWord(text, word string, aliases []string) string {
	variants := wakeVariants(word, aliases)
	fields := strings.Fields(text)
	out := make([]string, 0, len(fields))
	skipped := false
	for _, f := range fields {
		if !skipped && matchesAny(stripPunct(f), variants) {
			skipped = true
			continue
		}
		out = append(out, f)
	}
	return strings.Join(out, " ")
}

func stripPunct(s string) string {
	return strings.Trim(s, " ,.!?;:\"'")
}

func wakeMatches(text, word string, aliases []string) bool {
	lower := strings.ToLower(text)
	for _, v := range wakeVariants(word, aliases) {
		if strings.Contains(lower, v) {
			return true
		}
	}
	return false
}

func wakeVariants(word string, aliases []string) []string {
	v := []string{strings.ToLower(word)}
	for _, a := range aliases {
		a = strings.ToLower(strings.TrimSpace(a))
		if a == "" {
			continue
		}
		v = append(v, a)
	}
	return v
}

func matchesAny(token string, variants []string) bool {
	for _, v := range variants {
		if strings.EqualFold(token, v) {
			return true
		}
	}
	return false
}

func hookQueueSize(cfg *config.Config) int {
	maxQ := 16
	hooks := cfg.EffectiveHooks()
	for i := range hooks {
		if hooks[i].QueueSize > maxQ {
			maxQ = hooks[i].QueueSize
		}
	}
	return maxQ
}

func (s *Server) recordTranscript(text string) {
	if !s.cfg.Transcripts.Enabled {
		return
	}
	entry := control.Transcript{
		Text:      text,
		Timestamp: time.Now(),
	}
	s.transcriptsMu.Lock()
	defer s.transcriptsMu.Unlock()
	s.transcripts = append(s.transcripts, entry)
	if len(s.transcripts) > s.cfg.UI.StatusTail {
		s.transcripts = s.transcripts[len(s.transcripts)-s.cfg.UI.StatusTail:]
	}
	// append to file (under transcriptsMu, so concurrent writes are serialized)
	f, err := os.OpenFile(s.cfg.Paths.TranscriptPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		s.logger.Warnf("open transcript: %v", err)
		return
	}
	// Tighten files created by older releases before appending voice data.
	if err := f.Chmod(0o600); err != nil {
		_ = f.Close()
		s.logger.Warnf("secure transcript: %v", err)
		return
	}
	if _, err := fmt.Fprintf(f, "%s\t%s\n", entry.Timestamp.Format(time.RFC3339), entry.Text); err != nil {
		s.logger.Warnf("write transcript: %v", err)
	}
	if err := f.Close(); err != nil {
		s.logger.Warnf("close transcript: %v", err)
	}
}

func (s *Server) controlLoop(ctx context.Context) {
	ln, err := net.Listen("unix", s.cfg.Paths.SocketPath)
	if err != nil {
		s.logger.Errorf("control listen: %v", err)
		return
	}
	if err := os.Chmod(s.cfg.Paths.SocketPath, 0o600); err != nil {
		_ = ln.Close()
		_ = os.Remove(s.cfg.Paths.SocketPath)
		s.logger.Errorf("secure control socket: %v", err)
		return
	}
	go func() {
		<-ctx.Done()
		if err := ln.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
			s.logger.Warnf("control listener close: %v", err)
		}
	}()
	defer func() {
		if err := ln.Close(); err != nil && ctx.Err() == nil {
			s.logger.Warnf("control listener close: %v", err)
		}
		if err := os.Remove(s.cfg.Paths.SocketPath); err != nil && !errors.Is(err, os.ErrNotExist) {
			s.logger.Warnf("remove control socket: %v", err)
		}
	}()
	var connWG sync.WaitGroup
	defer connWG.Wait()
	for {
		conn, err := ln.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			s.logger.Errorf("control accept: %v", err)
			continue
		}
		connWG.Add(1)
		go func() {
			defer connWG.Done()
			s.handleConn(ctx, conn)
		}()
	}
}

func (s *Server) handleConn(ctx context.Context, conn net.Conn) {
	stopClose := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stopClose()
	defer func() {
		if err := conn.Close(); err != nil && ctx.Err() == nil {
			s.logger.Warnf("control connection close: %v", err)
		}
	}()
	sc := bufio.NewScanner(conn)
	if !sc.Scan() {
		if err := sc.Err(); err != nil {
			s.logger.Warnf("control read: %v", err)
		}
		return
	}
	var req control.Request
	if err := json.Unmarshal(sc.Bytes(), &req); err != nil {
		s.logger.Warnf("control unmarshal: %v", err)
		return
	}
	switch req.Op {
	case "status":
		resp := control.Status{
			Running:     true,
			UptimeSec:   time.Since(s.startedAt).Seconds(),
			Transcripts: s.copyTranscripts(),
		}
		if err := json.NewEncoder(conn).Encode(resp); err != nil {
			s.logger.Warnf("control write status: %v", err)
		}
	case "health":
		if err := json.NewEncoder(conn).Encode(control.SimpleResponse{OK: true, Message: "ok"}); err != nil {
			s.logger.Warnf("control write health: %v", err)
		}
	default:
		// ignore unknown
	}
}
func (s *Server) copyTranscripts() []control.Transcript {
	s.transcriptsMu.Lock()
	defer s.transcriptsMu.Unlock()
	out := make([]control.Transcript, len(s.transcripts))
	copy(out, s.transcripts)
	return out
}
