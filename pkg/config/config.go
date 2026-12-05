// Package config loads typed settings from the environment.
//
// It is the only package allowed to read environment variables (enforced by
// tools/archcheck). A Loader collects every problem before failing, so the
// user sees all bad settings at once, and it never prints a value in an error:
// a misconfigured secret must not leak into logs.
package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// Prefix is put in front of every key, so CUTLINE_DATA_DIR is read for "DATA_DIR".
const Prefix = "CUTLINE_"

// Lookup returns the raw value of an environment key and whether it is set.
type Lookup func(key string) (string, bool)

// Loader reads typed values and remembers every problem it finds.
type Loader struct {
	lookup Lookup
	errs   []error
}

// FromEnv returns a Loader backed by the process environment.
func FromEnv() *Loader { return New(os.LookupEnv) }

// FromMap returns a Loader backed by a map; meant for tests.
func FromMap(m map[string]string) *Loader {
	return New(func(k string) (string, bool) {
		v, ok := m[k]
		return v, ok
	})
}

// New returns a Loader backed by any lookup function.
func New(lookup Lookup) *Loader { return &Loader{lookup: lookup} }

func (l *Loader) raw(key string) (string, bool) {
	v, ok := l.lookup(Prefix + key)
	if !ok {
		return "", false
	}
	v = strings.TrimSpace(v)
	return v, v != ""
}

func (l *Loader) fail(key, reason string) {
	l.errs = append(l.errs, fmt.Errorf("%s%s: %s", Prefix, key, reason))
}

// String returns the value, or def when the key is unset or empty.
func (l *Loader) String(key, def string) string {
	if v, ok := l.raw(key); ok {
		return v
	}
	return def
}

// RequiredString returns the value and records an error when it is missing.
func (l *Loader) RequiredString(key string) string {
	v, ok := l.raw(key)
	if !ok {
		l.fail(key, "is required")
	}
	return v
}

// Int returns the value as an int, or def when unset.
func (l *Loader) Int(key string, def int) int {
	v, ok := l.raw(key)
	if !ok {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		l.fail(key, "must be a whole number")
		return def
	}
	return n
}

// Bool returns the value as a bool, or def when unset.
func (l *Loader) Bool(key string, def bool) bool {
	v, ok := l.raw(key)
	if !ok {
		return def
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		l.fail(key, "must be true or false")
		return def
	}
	return b
}

// Duration returns the value as a time.Duration (e.g. "30s"), or def when unset.
func (l *Loader) Duration(key string, def time.Duration) time.Duration {
	v, ok := l.raw(key)
	if !ok {
		return def
	}
	d, err := time.ParseDuration(v)
	if err != nil || d < 0 {
		l.fail(key, "must be a duration like 30s or 5m")
		return def
	}
	return d
}

// Secret returns the value wrapped so that printing it never shows it.
func (l *Loader) Secret(key string) Secret {
	v, _ := l.raw(key)
	return Secret{value: v}
}

// Err returns every problem found so far, joined, or nil.
func (l *Loader) Err() error { return errors.Join(l.errs...) }

// Secret holds a sensitive value. Its String and GoString never reveal it.
type Secret struct{ value string }

// NewSecret wraps a value; meant for tests and adapters.
func NewSecret(v string) Secret { return Secret{value: v} }

// Reveal returns the real value. Call it only where the value is used.
func (s Secret) Reveal() string { return s.value }

// IsSet reports whether a value is present.
func (s Secret) IsSet() bool { return s.value != "" }

// String implements fmt.Stringer without revealing the value.
func (s Secret) String() string {
	if s.value == "" {
		return "<unset>"
	}
	return "<redacted>"
}

// GoString keeps %#v from revealing the value.
func (s Secret) GoString() string { return s.String() }

// MarshalText keeps JSON and other encoders from revealing the value.
func (s Secret) MarshalText() ([]byte, error) { return []byte(s.String()), nil }
