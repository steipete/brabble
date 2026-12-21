package control

import (
	"path/filepath"
	"testing"

	"brabble/internal/config"
)

func TestModelDirUsesConfiguredStateDir(t *testing.T) {
	cfg := &config.Config{}
	cfg.Paths.StateDir = filepath.Join(t.TempDir(), "state")

	got := modelDir(cfg)
	want := filepath.Join(cfg.Paths.StateDir, "models")
	if got != want {
		t.Fatalf("modelDir=%q want %q", got, want)
	}
}

func TestModelsSetDoesNotSaveWakeOverride(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	path := t.TempDir() + "/config.toml"
	if _, err := config.Load(path); err != nil {
		t.Fatal(err)
	}
	t.Setenv("BRABBLE_WAKE_ENABLED", "0")
	cmd := NewModelsCmd(&path)
	cmd.SetArgs([]string{"set", "custom.bin"})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	t.Setenv("BRABBLE_WAKE_ENABLED", "")
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Wake.Enabled || cfg.ASR.ModelPath != filepath.Join(cfg.Paths.StateDir, "models", "custom.bin") {
		t.Fatal("models set must change only the model")
	}
}
