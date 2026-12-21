package hook

import (
	"fmt"
	"slices"
	"strings"
)

// GateWakeText accepts substring matches but strips only the first whole token.
func GateWakeText(text, word string, aliases []string, enabled bool) (string, error) {
	if !enabled {
		return text, nil
	}
	variants := wakeWordVariants(word, aliases)
	lower := strings.ToLower(text)
	if !slices.ContainsFunc(variants, func(v string) bool { return strings.Contains(lower, v) }) {
		return "", fmt.Errorf("wake word %q not found; use --no-wake to override", word)
	}
	fields := strings.Fields(text)
	for i, field := range fields {
		if fieldIsWake(field, variants) {
			fields = slices.Delete(fields, i, i+1)
			break
		}
	}
	return strings.Join(fields, " "), nil
}

func wakeWordVariants(word string, aliases []string) []string {
	variants := []string{strings.ToLower(word)}
	for _, alias := range aliases {
		alias = strings.ToLower(strings.TrimSpace(alias))
		if alias == "" {
			continue
		}
		variants = append(variants, alias)
	}
	return variants
}

func fieldIsWake(field string, variants []string) bool {
	trimmed := strings.Trim(field, " ,.!?;:\"'")
	for _, variant := range variants {
		if strings.EqualFold(trimmed, variant) {
			return true
		}
	}
	return false
}
