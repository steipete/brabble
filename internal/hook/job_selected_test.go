package hook

import (
	"brabble/internal/config"
	"brabble/internal/logging"
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestQueuedJobUsesOriginalHook(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "hook")
	first := config.HookConfig{Command: "/bin/sh", Args: []string{"-c", `printf first > "$1"`, "hook", marker}}
	second := config.HookConfig{Command: "/bin/sh", Args: []string{"-c", `printf second > "$1"`, "hook", marker}}
	runner := NewRunner(logging.NewTestLogger())
	job := Job{Hook: &first, Text: "hello"}
	if err := runner.Run(t.Context(), Job{Hook: &second}); err != nil {
		t.Fatal(err)
	}
	if err := runner.Run(context.Background(), job); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(marker)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "first" {
		t.Fatalf("queued hook = %q, want first", got)
	}
}
