package run

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"
	"time"

	"brabble/internal/asr"
	"brabble/internal/config"
	"brabble/internal/logging"
)

func TestWatchdogClockFollowsStartThenTranscript(t *testing.T) {
	var buf bytes.Buffer
	logger := &logging.Logger{Logger: slog.New(slog.NewTextHandler(&buf, nil))}
	cfg := &config.Config{}
	cfg.Wake.Enabled = true
	cfg.Wake.Word = "clawd"
	started := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	srv := &Server{cfg: cfg, logger: logger, startedAt: started}

	srv.warnIfSilent(started.Add(time.Minute))
	if strings.Contains(buf.String(), "no speech detected") {
		t.Fatalf("warned during the first minute:\n%s", buf.String())
	}

	srv.warnIfSilent(started.Add(3 * time.Minute))
	if !strings.Contains(buf.String(), "no speech detected for 3m0s") {
		t.Fatalf("startup warning:\n%s", buf.String())
	}

	buf.Reset()
	srv.handleSegment(context.Background(), asr.Segment{Text: "hello from the proof"})
	if srv.lastHeard.Load() == 0 {
		t.Fatal("transcript did not set last heard")
	}
	srv.warnIfSilent(time.Now().Add(time.Minute))
	if strings.Contains(buf.String(), "no speech detected") {
		t.Fatalf("warned within a minute of a transcript:\n%s", buf.String())
	}
}
