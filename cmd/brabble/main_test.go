package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCommandHelp(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	for _, tc := range []struct{ path, want string }{
		{"transcribe", "--hook"}, {"mic set", "--index"}, {"models set", "<model-name-or-path>"}, {"service install", "--env"}, {"status", "--json"}, {"serve", "--metrics-addr"},
	} {
		root := newRootCmd()
		var out bytes.Buffer
		root.SetOut(&out)
		root.SetErr(&out)
		root.SetArgs(append(strings.Fields(tc.path), "--help"))
		if err := root.Execute(); err != nil || !strings.Contains(out.String(), "brabble "+tc.path) || !strings.Contains(out.String(), tc.want) || strings.Contains(out.String(), "Key commands") {
			t.Errorf("%s: expected command usage with %s, got %v", tc.path, tc.want, err)
		}
	}
}

func TestRejectBlankSelection(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Chdir(home)
	for _, command := range []string{"models list --config", "mic set --index 0 -c", "mic set", "models set", "models download", "transcribe", "service install --env"} {
		for _, value := range [][]string{{""}, {" \t"}, nil} {
			root := newRootCmd()
			root.SetOut(io.Discard)
			root.SetErr(io.Discard)
			root.SetArgs(append(strings.Fields(command), value...))
			if err := root.Execute(); err == nil {
				t.Errorf("%s %q accepted", command, value)
			}
		}
	}
	if _, err := os.Stat(filepath.Join(home, ".config", "brabble", "config.toml")); !os.IsNotExist(err) {
		t.Error("invalid selection created a default config")
	}
}

func TestFalseNoWakeKeepsWakeEnabled(t *testing.T) {
	t.Setenv("BRABBLE_WAKE_ENABLED", "1")
	root := newRootCmd()
	root.SetOut(io.Discard)
	root.SetErr(io.Discard)
	root.SetArgs([]string{"serve", "--no-wake=false", "--config", t.TempDir()})
	if err := root.Execute(); err == nil {
		t.Fatal("expected invalid config directory")
	}
	if os.Getenv("BRABBLE_WAKE_ENABLED") != "1" {
		t.Fatal("explicit false disabled wake gating")
	}
}

func TestConfigAndMetricsValues(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Chdir(dir)
	for _, args := range [][]string{
		{"models", "list", "--config", "--help"},
		{"start", "-c", dir, "--metrics-addr", ""},
		{"serve", "-c", dir, "--metrics-addr", "  "},
	} {
		root := newRootCmd()
		root.SetOut(io.Discard)
		root.SetErr(io.Discard)
		root.SetArgs(args)
		if err := root.Execute(); err == nil || !strings.Contains(err.Error(), "requires a value") {
			t.Errorf("%q: %v", args, err)
		}
	}
	root := newRootCmd()
	root.SetArgs([]string{"models", "list", "--config=--fixture.toml"})
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat("--fixture.toml"); err != nil {
		t.Fatal(err)
	}
}
