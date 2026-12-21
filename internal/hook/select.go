package hook

import (
	"strings"

	"brabble/internal/config"
)

func containsToken(lowerText string, tokens []string) bool {
	for _, token := range tokens {
		token = strings.ToLower(strings.TrimSpace(token))
		if token != "" && strings.Contains(lowerText, token) {
			return true
		}
	}
	return false
}

// SelectHookConfig returns the first hook whose wake/alias tokens appear in
// the provided text. If none match, it falls back to the first configured hook.
// The returned index is the position in the effective hooks (or 0 on fallback);
// -1 when no hook is configured.
func SelectHookConfig(cfg *config.Config, text string) (*config.HookConfig, int) {
	hooks := cfg.EffectiveHooks()
	if len(hooks) == 0 {
		return nil, -1
	}
	lower := strings.ToLower(text)
	for i := range hooks {
		hk := &hooks[i]
		if containsToken(lower, hk.Wake) || containsToken(lower, hk.Aliases) {
			return hk, i
		}
	}
	return &hooks[0], 0
}
