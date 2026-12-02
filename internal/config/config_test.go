package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func write(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "sites.yml")
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLoadDefaults(t *testing.T) {
	cfg, err := Load(write(t, `
sites:
  - name: My Café & Bar
    url: https://example.com
  - name: API
    url: https://api.example.com/health
    expected_status: 204
    timeout: 3s
`))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Settings.FailureThreshold != 2 || cfg.Settings.DefaultTimeout != 10*time.Second {
		t.Errorf("defaults not applied: %+v", cfg.Settings)
	}
	a, b := cfg.Sites[0], cfg.Sites[1]
	if a.ExpectedStatus != 200 || a.Timeout != 10*time.Second || a.Slug() != "my-caf-bar" {
		t.Errorf("site defaults wrong: %+v slug=%s", a, a.Slug())
	}
	if b.ExpectedStatus != 204 || b.Timeout != 3*time.Second {
		t.Errorf("site overrides wrong: %+v", b)
	}
}

func TestLoadRejectsBadConfig(t *testing.T) {
	for name, body := range map[string]string{
		"no sites":       "sites: []",
		"missing url":    "sites:\n  - name: x",
		"bad scheme":     "sites:\n  - name: x\n    url: example.com",
		"duplicate name": "sites:\n  - name: A\n    url: https://a.com\n  - name: a\n    url: https://b.com",
	} {
		if _, err := Load(write(t, body)); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestRepoConfigIsValid(t *testing.T) {
	if _, err := Load("../../sites.yml"); err != nil {
		t.Fatalf("sites.yml in the repo is invalid: %v", err)
	}
}
