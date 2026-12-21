package hook

import (
	"bytes"
	"context"
	"log/slog"
	"testing"
	"time"

	"brabble/internal/config"
	"brabble/internal/logging"
)

func TestShouldRunCooldown(t *testing.T) {
	cfg, _ := config.Default()
	cfg.Hooks = []config.HookConfig{{
		Command:     "/bin/echo",
		CooldownSec: 60,
	}}
	r := NewRunner(logging.NewTestLogger())

	if !r.ShouldRun(&cfg.Hooks[0]) {
		t.Fatalf("first call should run")
	}
	if err := r.Run(context.Background(), Job{Hook: &cfg.Hooks[0], Text: "test"}); err != nil {
		t.Fatalf("run: %v", err)
	}
	if r.ShouldRun(&cfg.Hooks[0]) {
		t.Fatalf("cooldown should block immediate subsequent run")
	}
	r.lastRun = time.Now().Add(-time.Minute)
	if !r.ShouldRun(&cfg.Hooks[0]) {
		t.Fatalf("should run after cooldown")
	}
}

func TestRunUsesPrefixAndEnv(t *testing.T) {
	hk := config.HookConfig{
		Command: "/bin/sh",
		Args:    []string{"-c", `test "$1" = "pref:hello" && test "$BRABBLE_TEXT" = "hello" && test "$BRABBLE_PREFIX" = "pref:"`, "hook"},
		Prefix:  "pref:",
	}
	r := NewRunner(logging.NewTestLogger())
	if err := r.Run(t.Context(), Job{Hook: &hk, Text: "hello"}); err != nil {
		t.Fatal(err)
	}
}

func TestRunDoesNotLogEnvironmentValues(t *testing.T) {
	var logs bytes.Buffer
	cfg, _ := config.Default()
	cfg.Hooks = []config.HookConfig{{
		Command: "/usr/bin/true",
		Env:     map[string]string{"BRABBLE_TEST_SECRET": "do-not-log-this"},
	}}
	r := NewRunner(&logging.Logger{Logger: slog.New(slog.NewTextHandler(&logs, nil))})

	if err := r.Run(context.Background(), Job{Hook: &cfg.Hooks[0], Text: "test"}); err != nil {
		t.Fatalf("run: %v", err)
	}
	if bytes.Contains(logs.Bytes(), []byte("do-not-log-this")) {
		t.Fatalf("secret environment value was logged: %s", logs.String())
	}
	if !bytes.Contains(logs.Bytes(), []byte("BRABBLE_TEST_SECRET")) {
		t.Fatalf("environment key missing from log: %s", logs.String())
	}
}

func TestSelectHookConfigFallsBackToSingleHook(t *testing.T) {
	cfg, _ := config.Default()
	cfg.Hook.Command = "/bin/echo"

	hk, index := SelectHookConfig(cfg, "make it so")
	if hk == nil || hk.Command != cfg.Hook.Command || index != 0 {
		t.Fatalf("single hook fallback failed: hook=%+v index=%d", hk, index)
	}
}
