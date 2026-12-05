package config_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/iamNanak/cutline/pkg/config"
)

func TestLoaderReadsTypedValuesWithDefaults(t *testing.T) {
	l := config.FromMap(map[string]string{
		"CUTLINE_NAME":    " studio ",
		"CUTLINE_WORKERS": "4",
		"CUTLINE_DEBUG":   "true",
		"CUTLINE_TIMEOUT": "90s",
		"CUTLINE_EMPTY":   "   ",
	})

	if got := l.String("NAME", "x"); got != "studio" {
		t.Errorf("String = %q, want trimmed %q", got, "studio")
	}
	if got := l.String("EMPTY", "fallback"); got != "fallback" {
		t.Errorf("blank value should use the default, got %q", got)
	}
	if got := l.Int("WORKERS", 1); got != 4 {
		t.Errorf("Int = %d, want 4", got)
	}
	if got := l.Int("MISSING", 7); got != 7 {
		t.Errorf("Int default = %d, want 7", got)
	}
	if got := l.Bool("DEBUG", false); !got {
		t.Error("Bool = false, want true")
	}
	if got := l.Duration("TIMEOUT", time.Second); got != 90*time.Second {
		t.Errorf("Duration = %v, want 90s", got)
	}
	if err := l.Err(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestLoaderCollectsEveryErrorWithoutValues(t *testing.T) {
	l := config.FromMap(map[string]string{
		"CUTLINE_WORKERS": "four-secret-value",
		"CUTLINE_DEBUG":   "maybe",
		"CUTLINE_TIMEOUT": "-5s",
	})
	l.Int("WORKERS", 1)
	l.Bool("DEBUG", false)
	l.Duration("TIMEOUT", time.Second)
	l.RequiredString("TOKEN")

	err := l.Err()
	if err == nil {
		t.Fatal("expected errors")
	}
	msg := err.Error()
	for _, want := range []string{"CUTLINE_WORKERS", "CUTLINE_DEBUG", "CUTLINE_TIMEOUT", "CUTLINE_TOKEN"} {
		if !strings.Contains(msg, want) {
			t.Errorf("error should name %s, got: %s", want, msg)
		}
	}
	if strings.Contains(msg, "four-secret-value") || strings.Contains(msg, "maybe") {
		t.Errorf("error must never contain values, got: %s", msg)
	}
}

func TestSecretNeverPrints(t *testing.T) {
	s := config.FromMap(map[string]string{"CUTLINE_KEY": "sk-123"}).Secret("KEY")
	if !s.IsSet() || s.Reveal() != "sk-123" {
		t.Fatal("Reveal should return the real value")
	}
	b, err := json.Marshal(struct{ Key config.Secret }{s})
	if err != nil {
		t.Fatal(err)
	}
	for _, out := range []string{fmt.Sprint(s), fmt.Sprintf("%v %+v %#v", s, s, s), string(b)} {
		if strings.Contains(out, "sk-123") {
			t.Errorf("secret leaked in %q", out)
		}
	}
	if got := (config.Secret{}).String(); got != "<unset>" {
		t.Errorf("empty secret prints %q, want <unset>", got)
	}
}
