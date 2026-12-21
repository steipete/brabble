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
	if err := os.WriteFile(cfg.Paths.PidPath, []byte(fmt.Sprintf("%d", os.Getpid())), 0o600); err != nil {
		return err
	}
	defer func() {
		if err := os.Remove(cfg.Paths.PidPath); err != nil && !errors.Is(err, os.ErrNotExist) {
			logger.Warnf("remove pid file: %v", err)
		}
	}()
	if err := os.Remove(cfg.Paths.SocketPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		logger.Debugf("remove stale socket: %v", err)
	}

	srv := &Server{
		cfg:         cfg,
		logger:      logger,
		hook:        hook.NewRunner(logger),
		startedAt:   time.Now(),
		transcripts: make([]control.Transcript, 0, cfg.UI.StatusTail),
		hookCh:      make(chan hook.Job, hookQueueSize(cfg)),
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	srv.wg.Go(func() { srv.controlLoop(ctx) })

	srv.wg.Go(func() { srv.hookWorker(ctx) })

	if cfg.Metrics.Enabled {
		srv.wg.Go(func() { srv.metricsServe(ctx.Done(), cfg.Metrics.Addr) })
	}

	srv.wg.Go(func() { srv.watchdog(ctx.Done()) })

	srv.wg.Go(func() { srv.asrLoop(ctx) })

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
			s.handleSegment(seg)
		}
	}
}

func (s *Server) handleSegment(seg asr.Segment) {
	text := strings.TrimSpace(seg.Text)
	if text == "" {
		return
	}
	original := text
	s.lastHeard.Store(time.Now().UnixNano())
	s.metrics.heard.Add(1)
	s.logger.Infof("heard: %q", text)
	if seg.Partial {
		return
	}
	s.recordTranscript(text)
	if s.cfg.Wake.Enabled {
		var err error
		text, err = hook.GateWakeText(text, s.cfg.Wake.Word, s.cfg.Wake.Aliases, true)
		if err != nil {
			return
		}
		s.logger.Infof("wake word matched: %q", s.cfg.Wake.Word)
	}

	hk, idx := hook.SelectHookConfig(s.cfg, original)
	if hk == nil {
		s.logger.Warn("no matching hook configured; skipping")
		return
	}
	s.logger.Infof("hook selected: #%d cmd=%q", idx, hk.Command)
	if hk.MinChars > 0 && len(text) < hk.MinChars {
		return
	}

	if !s.hook.ShouldRun(hk) {
		s.logger.Debug("hook skipped (cooldown)")
		s.metrics.skipped.Add(1)
		return
	}
	s.logger.Infof("dispatching hook payload: %q", text)
	job := hook.Job{
		Text: text,
		Hook: hk,
	}
	select {
	case s.hookCh <- job:
	default:
		s.metrics.dropped.Add(1)
		s.logger.Warn("hook queue full, dropping job")
	}
}

func hookQueueSize(cfg *config.Config) int {
	maxQ := 16
	hooks := cfg.EffectiveHooks()
	for i := range hooks {
		maxQ = max(maxQ, hooks[i].QueueSize)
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
		connWG.Go(func() { s.handleConn(ctx, conn) })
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
