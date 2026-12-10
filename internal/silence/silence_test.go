package silence

import (
	"testing"
	"time"
)

func TestReferenceUsesStartUntilSpeech(t *testing.T) {
	started := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	if got := Reference(started, 0); !got.Equal(started) {
		t.Fatalf("unheard reference = %s, want %s", got, started)
	}
	heard := started.Add(90 * time.Second).UnixNano()
	if got := Reference(started, heard); got.UnixNano() != heard {
		t.Fatalf("heard reference = %d, want %d", got.UnixNano(), heard)
	}
}
