// Package config loads the sites.yml file.
package config

import (
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Settings Settings `yaml:"settings"`
	Notify   Notify   `yaml:"notify"`
	Sites    []Site   `yaml:"sites"`
}

type Settings struct {
	FailureThreshold int           `yaml:"failure_threshold"`
	DefaultTimeout   time.Duration `yaml:"default_timeout"`
}

type Notify struct {
	Email        EmailNotify  `yaml:"email"`
	GitHubIssues GitHubNotify `yaml:"github_issues"`
}

type EmailNotify struct {
	Enabled bool     `yaml:"enabled"`
	To      []string `yaml:"to"`
}

type GitHubNotify struct {
	Enabled  bool   `yaml:"enabled"`
	Assignee string `yaml:"assignee"`
}

type Site struct {
	Name           string        `yaml:"name"`
	URL            string        `yaml:"url"`
	ExpectedStatus int           `yaml:"expected_status"`
	Keyword        string        `yaml:"keyword"`
	Timeout        time.Duration `yaml:"timeout"`
}

// Slug is a stable, file-name-safe identifier derived from the site name.
func (s Site) Slug() string { return Slugify(s.Name) }

var nonAlnum = regexp.MustCompile(`[^a-z0-9]+`)

func Slugify(name string) string {
	return strings.Trim(nonAlnum.ReplaceAllString(strings.ToLower(name), "-"), "-")
}

// Load reads, validates and applies defaults to the config at path.
func Load(path string) (*Config, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config: %w", err)
	}
	var cfg Config
	if err := yaml.Unmarshal(raw, &cfg); err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}
	if cfg.Settings.FailureThreshold <= 0 {
		cfg.Settings.FailureThreshold = 2
	}
	if cfg.Settings.DefaultTimeout <= 0 {
		cfg.Settings.DefaultTimeout = 10 * time.Second
	}
	if len(cfg.Sites) == 0 {
		return nil, fmt.Errorf("config: no sites defined")
	}
	seen := map[string]bool{}
	for i := range cfg.Sites {
		s := &cfg.Sites[i]
		if s.Name == "" || s.URL == "" {
			return nil, fmt.Errorf("config: site #%d needs both name and url", i+1)
		}
		if !strings.HasPrefix(s.URL, "http://") && !strings.HasPrefix(s.URL, "https://") {
			return nil, fmt.Errorf("config: site %q url must start with http:// or https://", s.Name)
		}
		slug := s.Slug()
		if slug == "" || seen[slug] {
			return nil, fmt.Errorf("config: site name %q is empty or not unique", s.Name)
		}
		seen[slug] = true
		if s.ExpectedStatus == 0 {
			s.ExpectedStatus = 200
		}
		if s.Timeout <= 0 {
			s.Timeout = cfg.Settings.DefaultTimeout
		}
	}
	return &cfg, nil
}
