package logging

import (
	"strings"
	"sync"
)

// Exact secret values (the Vault keys at start up, a Vault value when it is
// revealed) are registered here so that if one ever reaches a log line it is
// redacted whatever it looks like. The list is a ring: the oldest revealed
// value drops out when it is full, the two keys registered first are kept.
const (
	maxRegistered   = 256
	minSecretLength = 6 // shorter values would redact ordinary words
	pinnedSecrets   = 8 // the first entries are never evicted
)

var registry struct {
	mu     sync.RWMutex
	values []string
}

// RegisterSecret makes Scrub redact the exact text s from now on. Values
// shorter than six characters are ignored.
func RegisterSecret(s string) {
	if len(s) < minSecretLength {
		return
	}
	registry.mu.Lock()
	defer registry.mu.Unlock()
	for _, have := range registry.values {
		if have == s {
			return
		}
	}
	if len(registry.values) >= maxRegistered {
		registry.values = append(registry.values[:pinnedSecrets], registry.values[pinnedSecrets+1:]...)
	}
	registry.values = append(registry.values, s)
}

// redactRegistered replaces every registered secret in s.
func redactRegistered(s string) string {
	registry.mu.RLock()
	defer registry.mu.RUnlock()
	for _, v := range registry.values {
		if strings.Contains(s, v) {
			s = strings.ReplaceAll(s, v, "[redacted]")
		}
	}
	return s
}
