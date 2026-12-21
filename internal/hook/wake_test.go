package hook

import (
	"testing"

	"brabble/internal/config"
)

func TestGateWakeText(t *testing.T) {
	cfg, err := config.Default()
	if err != nil {
		t.Fatal(err)
	}
	aliases := append(cfg.Wake.Aliases, "  ", "  Cloud ")
	for _, tc := range []struct {
		text, want      string
		enabled, reject bool
	}{
		{"clawd make it so", "make it so", true, false},
		{"hey ClAwD computer", "hey computer", true, false},
		{"clawd, launch torpedo", "launch torpedo", true, false},
		{"we said clawd twice clawd", "we said twice clawd", true, false},
		{"Claude, clawd engage", "clawd engage", true, false},
		{"Cloud engage", "engage", true, false},
		{"cloudy weather", "cloudy weather", true, false},
		{"no wake here", "", true, true},
		{"no wake here", "no wake here", false, false},
		{"Claude engage", "Claude engage", false, false},
	} {
		got, err := GateWakeText(tc.text, cfg.Wake.Word, aliases, tc.enabled)
		if (err != nil) != tc.reject || got != tc.want {
			t.Errorf("GateWakeText(%q, enabled=%t) = %q, %v", tc.text, tc.enabled, got, err)
		}
	}
}
