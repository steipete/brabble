package hook

import (
	"context"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"brabble/internal/config"
	"brabble/internal/logging"
)

// Job represents a hook invocation request.
type Job struct {
	Text string
	// Hook is the command chosen for this utterance.
	Hook *config.HookConfig
}

// Runner executes hooks with cooldown and prefix handling.
type Runner struct {
	logger   *logging.Logger
	lastRun  time.Time
	mu       sync.Mutex
	hostname string
}

// NewRunner constructs a hook runner with hostname cached.
func NewRunner(logger *logging.Logger) *Runner {
	host, _ := os.Hostname()
	return &Runner{
		logger:   logger,
		hostname: host,
	}
}

// ShouldRun returns whether cooldown allows a new hook.
func (r *Runner) ShouldRun(hk *config.HookConfig) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return hk.CooldownSec <= 0 || time.Since(r.lastRun).Seconds() >= hk.CooldownSec
}

// Run executes the configured command with text payload.
func (r *Runner) Run(ctx context.Context, job Job) error {
	hk := job.Hook
	if hk == nil {
		return fmt.Errorf("no hook selected")
	}
	cmdStr := hk.Command
	if cmdStr == "" {
		return fmt.Errorf("hook command not configured")
	}
	args := append([]string{}, hk.Args...)

	prefix := strings.ReplaceAll(hk.Prefix, "${hostname}", r.hostname)
	text := job.Text
	if hk.RedactPII {
		text = redactPII(text)
	}
	payload := strings.TrimSpace(prefix + text)
	args = append(args, payload)

	runCtx := ctx
	var cancel context.CancelFunc
	if hk.TimeoutSec > 0 {
		runCtx, cancel = context.WithTimeout(ctx, time.Duration(float64(time.Second)*hk.TimeoutSec))
		defer cancel()
	}
	cmd := exec.CommandContext(runCtx, cmdStr, args...)
	cmd.Env = os.Environ()
	for k, v := range hk.Env {
		cmd.Env = append(cmd.Env, fmt.Sprintf("%s=%s", k, v))
	}
	cmd.Env = append(cmd.Env, fmt.Sprintf("BRABBLE_TEXT=%s", text))
	cmd.Env = append(cmd.Env, fmt.Sprintf("BRABBLE_PREFIX=%s", prefix))

	r.logger.Info("hook exec",
		"cmd", cmdStr,
		"args", args,
		"timeout_sec", hk.TimeoutSec,
		"env_keys", slices.Sorted(maps.Keys(hk.Env)),
		"redact_pii", hk.RedactPII,
	)

	out, err := cmd.CombinedOutput()
	if len(out) > 0 {
		r.logger.Infof("hook output: %s", strings.TrimSpace(string(out)))
	}
	if err != nil {
		return fmt.Errorf("hook failed: %w", err)
	}

	r.mu.Lock()
	r.lastRun = time.Now()
	r.mu.Unlock()
	return nil
}

var (
	emailRE = regexp.MustCompile(`[\w.+-]+@[\w.-]+\.[A-Za-z]{2,}`)
	phoneRE = regexp.MustCompile(`\+?\d[\d\s\-\(\)]{6,}\d`)
)

func redactPII(s string) string {
	s = emailRE.ReplaceAllString(s, "[redacted-email]")
	s = phoneRE.ReplaceAllString(s, "[redacted-phone]")
	return s
}
