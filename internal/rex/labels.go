package rex

import (
	"fmt"
	"maps"
	"unicode"
	"unicode/utf8"
)

// Bounds on per-session key-value labels (docs/MOD-020-orthogonal-primitives.md).
const (
	MaxLabels          = 16
	MaxLabelKeyBytes   = 64
	MaxLabelValueBytes = 256
)

// ValidateLabel checks one session label key/value pair. An empty value is
// allowed (it deletes the key on update and is omitted on creation).
func ValidateLabel(key, value string) error {
	if key == "" {
		return fmt.Errorf("rex: label key must not be empty")
	}
	if len(key) > MaxLabelKeyBytes {
		return fmt.Errorf("rex: label key exceeds %d bytes", MaxLabelKeyBytes)
	}
	if !utf8.ValidString(key) {
		return fmt.Errorf("rex: label key must be valid UTF-8")
	}
	for _, r := range key {
		if r == '=' {
			return fmt.Errorf("rex: label key %q must not contain '='", key)
		}
		if !unicode.IsPrint(r) {
			return fmt.Errorf("rex: label key %q must be printable UTF-8", key)
		}
	}
	if len(value) > MaxLabelValueBytes {
		return fmt.Errorf("rex: label value for %q exceeds %d bytes", key, MaxLabelValueBytes)
	}
	if !utf8.ValidString(value) {
		return fmt.Errorf("rex: label value for %q must be valid UTF-8", key)
	}
	for _, r := range value {
		if !unicode.IsPrint(r) {
			return fmt.Errorf("rex: label value for %q must be printable UTF-8", key)
		}
	}
	return nil
}

// ValidateLabels validates a full label map against all key, value, and count
// bounds.
func ValidateLabels(labels map[string]string) error {
	_, err := applyLabels(nil, labels)
	return err
}

// applyLabels validates updates and returns the resulting label map without
// mutating current. An empty value deletes its key; the resulting map is
// bounded to MaxLabels pairs (nil when empty).
func applyLabels(current, updates map[string]string) (map[string]string, error) {
	for k, v := range updates {
		if err := ValidateLabel(k, v); err != nil {
			return nil, err
		}
	}
	if len(current) == 0 && len(updates) == 0 {
		return nil, nil
	}
	next := make(map[string]string, len(current)+len(updates))
	maps.Copy(next, current)
	for k, v := range updates {
		if v == "" {
			delete(next, k)
		} else {
			next[k] = v
		}
	}
	if len(next) > MaxLabels {
		return nil, fmt.Errorf("rex: session may have at most %d labels", MaxLabels)
	}
	if len(next) == 0 {
		return nil, nil
	}
	return next, nil
}

// cloneLabels returns a shallow copy of labels, or nil when empty.
func cloneLabels(labels map[string]string) map[string]string {
	if len(labels) == 0 {
		return nil
	}
	return maps.Clone(labels)
}
