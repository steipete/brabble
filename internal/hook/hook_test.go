package hook

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"brabble/internal/config"
	"brabble/internal/logging"
)

func TestShouldRunCooldown(t *testing.T) {
	cmd, args := commandThatSucceeds(t)
	cfg, _ := config.Default()
	cfg.Hooks = []config.HookConfig{{
		Command:     cmd,
		Args:        args,
		CooldownSec: 0.5,
	}}
	r := NewRunner(cfg, logging.NewTestLogger())
	r.SelectHook(&cfg.Hooks[0])

	if !r.ShouldRun() {
		t.Fatalf("first call should run")
	}
	if err := r.Run(context.Background(), Job{Text: "test", Timestamp: time.Now()}); err != nil {
		t.Fatalf("run: %v", err)
	}
	if r.ShouldRun() {
		t.Fatalf("cooldown should block immediate subsequent run")
	}
	time.Sleep(time.Duration(cfg.Hook.CooldownSec*float64(time.Second)) + 20*time.Millisecond)
	if !r.ShouldRun() {
		t.Fatalf("should run after cooldown")
	}
}

func TestRunUsesPrefixAndEnv(t *testing.T) {
	cmd, args := commandThatSucceeds(t)
	cfg, _ := config.Default()
	cfg.Hooks = []config.HookConfig{{
		Command: cmd,
		Args:    args,
		Prefix:  "pref:",
	}}

	r := NewRunner(cfg, logging.NewTestLogger())
	r.SelectHook(&cfg.Hooks[0])
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := r.Run(ctx, Job{Text: "hello", Timestamp: time.Now()}); err != nil {
		t.Fatalf("run echo: %v", err)
	}
}

func TestRunDoesNotLogEnvironmentValues(t *testing.T) {
	var logs bytes.Buffer
	cmd, args := commandThatSucceeds(t)
	cfg, _ := config.Default()
	cfg.Hooks = []config.HookConfig{{
		Command: cmd,
		Args:    args,
		Env:     map[string]string{"BRABBLE_TEST_SECRET": "do-not-log-this"},
	}}
	r := NewRunner(cfg, &logging.Logger{Logger: slog.New(slog.NewTextHandler(&logs, nil))})
	r.SelectHook(&cfg.Hooks[0])

	if err := r.Run(context.Background(), Job{Text: "test", Timestamp: time.Now()}); err != nil {
		t.Fatalf("run: %v", err)
	}
	if bytes.Contains(logs.Bytes(), []byte("do-not-log-this")) {
		t.Fatalf("secret environment value was logged: %s", logs.String())
	}
	if !bytes.Contains(logs.Bytes(), []byte("BRABBLE_TEST_SECRET")) {
		t.Fatalf("environment key missing from log: %s", logs.String())
	}
}

func TestRunUsesHookSelectedForJob(t *testing.T) {
	dir := t.TempDir()
	slowMarker := filepath.Join(dir, "slow.txt")
	fastMarker := filepath.Join(dir, "fast.txt")
	slowCmd, slowArgs := writeHookScript(t, dir, "slow", slowMarker, true)
	fastCmd, fastArgs := writeHookScript(t, dir, "fast", fastMarker, false)

	cfg, err := config.Default()
	if err != nil {
		t.Fatal(err)
	}
	cfg.Hooks = []config.HookConfig{
		{Command: slowCmd, Args: slowArgs, TimeoutSec: 15},
		{Command: fastCmd, Args: fastArgs, TimeoutSec: 15},
	}
	r := NewRunner(cfg, logging.NewTestLogger())
	r.SelectHook(&cfg.Hooks[1])

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	errCh := make(chan error, 1)
	go func() {
		errCh <- r.Run(ctx, Job{
			Text:      "first utterance",
			Timestamp: time.Now(),
			Hook:      &cfg.Hooks[0],
		})
	}()

	deadline := time.Now().Add(8 * time.Second)
	for {
		if _, statErr := os.Stat(slowMarker); statErr == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for the first command")
		}
		time.Sleep(15 * time.Millisecond)
	}
	select {
	case err := <-errCh:
		t.Fatalf("first job finished before its slow command overlapped a later hook: %v", err)
	default:
	}

	r.SelectHook(&cfg.Hooks[1])
	if err := r.Run(ctx, Job{
		Text:      "second utterance",
		Timestamp: time.Now(),
		Hook:      &cfg.Hooks[1],
	}); err != nil {
		t.Fatalf("second job: %v", err)
	}
	fastBody, err := os.ReadFile(fastMarker)
	if err != nil || !bytes.Contains(fastBody, []byte("fast")) {
		t.Fatalf("second command output = %q, err = %v", fastBody, err)
	}
	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("first job: %v", err)
		}
	case <-ctx.Done():
		t.Fatal("first job did not finish")
	}
	slowBody, err := os.ReadFile(slowMarker)
	if err != nil || !bytes.Contains(slowBody, []byte("slow")) {
		t.Fatalf("first command output = %q, err = %v", slowBody, err)
	}
}

func writeHookScript(t *testing.T, dir, name, marker string, slow bool) (string, []string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		script := filepath.Join(dir, name+".cmd")
		var body strings.Builder
		body.WriteString("@echo off\r\n")
		fmt.Fprintf(&body, "echo %s>\"%s\"\r\n", name, marker)
		if slow {
			body.WriteString("powershell.exe -NoProfile -Command \"Start-Sleep -Milliseconds 800\"\r\n")
		}
		if err := os.WriteFile(script, []byte(body.String()), 0o644); err != nil {
			t.Fatal(err)
		}
		return "cmd.exe", []string{"/d", "/c", script}
	}
	script := filepath.Join(dir, name+".sh")
	var body strings.Builder
	body.WriteString("#!/bin/sh\n")
	fmt.Fprintf(&body, "printf '%%s\\n' %s > %s\n", shQuote(name), shQuote(marker))
	if slow {
		body.WriteString("sleep 0.8\n")
	}
	if err := os.WriteFile(script, []byte(body.String()), 0o755); err != nil {
		t.Fatal(err)
	}
	return "/bin/sh", []string{script}
}

func shQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'"
}

func commandThatSucceeds(t *testing.T) (string, []string) {
	t.Helper()
	dir := t.TempDir()
	return writeHookScript(t, dir, "ok", filepath.Join(dir, "ok.txt"), false)
}

func TestSelectHookConfigFallsBackToSingleHook(t *testing.T) {
	cfg, _ := config.Default()
	cfg.Hook.Command = "/bin/echo"

	hk, index := SelectHookConfig(cfg, "make it so")
	if hk == nil || hk.Command != cfg.Hook.Command || index != 0 {
		t.Fatalf("single hook fallback failed: hook=%+v index=%d", hk, index)
	}
}
