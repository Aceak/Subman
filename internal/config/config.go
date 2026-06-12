package config

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"gopkg.in/yaml.v3"
)

// Defaults holds global default values for subscriptions.
type Defaults struct {
	UserAgent  string `yaml:"user_agent"`
	AutoUpdate *bool  `yaml:"auto_update"`
	Interval   string `yaml:"interval"`
	OutputDir  string `yaml:"output_dir"`
	Timeout    int    `yaml:"timeout"`
}

// Subscription represents a single remote subscription.
type Subscription struct {
	Name       string            `yaml:"name"`
	URL        string            `yaml:"url"`
	UserAgent  string            `yaml:"user_agent"`
	AutoUpdate *bool             `yaml:"auto_update"`
	Interval   string            `yaml:"interval"`
	Headers    map[string]string `yaml:"headers"`
	Proxy      string            `yaml:"proxy"`
	Output     string            `yaml:"output"` // custom output path, empty = default

	// Runtime state (managed by daemon, not user-editable)
	LastUpdate string `yaml:"last_update"`
	LastStatus string `yaml:"last_status"`
	LastError  string `yaml:"last_error"`
	LastSize   int64  `yaml:"last_size"`
	NextUpdate string `yaml:"next_update"`
	CreatedAt  string `yaml:"created_at"`
	ETag       string `yaml:"etag"`
}

// Config is the top-level configuration file.
type Config struct {
	Version       int            `yaml:"version"`
	Defaults      Defaults       `yaml:"defaults"`
	Subscriptions []Subscription `yaml:"subscriptions"`

	path string
	mu   sync.RWMutex
}

// New creates a Config with sensible defaults.
func New() *Config {
	autoUpdate := false
	return &Config{
		Version: 1,
		Defaults: Defaults{
			UserAgent:  "clash",
			AutoUpdate: &autoUpdate,
			Interval:   "0",
			Timeout:    30,
		},
		Subscriptions: []Subscription{},
	}
}

// Load reads and parses the config file.
func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("config file not found: %s (run 'subman init' first)", path)
		}
		return nil, fmt.Errorf("read config: %w", err)
	}

	cfg := &Config{}
	if err := yaml.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}
	cfg.path = path

	// Apply defaults to subscriptions that don't override
	cfg.applyDefaults()

	return cfg, nil
}

// Save writes the config back to disk.
func (c *Config) Save() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.path == "" {
		return fmt.Errorf("config path not set")
	}

	c.applyDefaults()

	data, err := yaml.Marshal(c)
	if err != nil {
		return fmt.Errorf("marshal config: %w", err)
	}

	// Atomic write: temp file then rename
	dir := filepath.Dir(c.path)
	tmp, err := os.CreateTemp(dir, ".config-*.yaml")
	if err != nil {
		return fmt.Errorf("create temp: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)

	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return fmt.Errorf("write temp: %w", err)
	}
	tmp.Close()

	if err := os.Rename(tmpName, c.path); err != nil {
		return fmt.Errorf("rename: %w", err)
	}

	return nil
}

// SetPath sets the config file path (used after Load or before Save).
func (c *Config) SetPath(path string) {
	c.mu.Lock()
	c.path = path
	c.mu.Unlock()
}

// Path returns the config file path.
func (c *Config) Path() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.path
}

// FindSubscription returns a subscription by name, or nil if not found.
// The returned pointer is valid only until the next config mutation.
func (c *Config) FindSubscription(name string) *Subscription {
	c.mu.Lock()
	defer c.mu.Unlock()
	for i := range c.Subscriptions {
		if c.Subscriptions[i].Name == name {
			return &c.Subscriptions[i]
		}
	}
	return nil
}

// AddSubscription appends a new subscription.
func (c *Config) AddSubscription(s Subscription) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if s.Name == "" {
		return fmt.Errorf("subscription name is required")
	}
	if s.URL == "" {
		return fmt.Errorf("subscription url is required")
	}
	for i := range c.Subscriptions {
		if c.Subscriptions[i].Name == s.Name {
			return fmt.Errorf("subscription %q already exists", s.Name)
		}
	}

	s.CreatedAt = time.Now().Format(time.RFC3339)
	c.Subscriptions = append(c.Subscriptions, s)
	return nil
}

// RemoveSubscription removes a subscription by name. Returns error if not found.
func (c *Config) RemoveSubscription(name string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	for i := range c.Subscriptions {
		if c.Subscriptions[i].Name == name {
			c.Subscriptions = append(c.Subscriptions[:i], c.Subscriptions[i+1:]...)
			return nil
		}
	}
	return fmt.Errorf("subscription %q not found", name)
}

// UpdateSubscription replaces an existing subscription by name.
func (c *Config) UpdateSubscription(name string, s Subscription) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	for i := range c.Subscriptions {
		if c.Subscriptions[i].Name == name {
			// Preserve runtime state
			s.LastUpdate = c.Subscriptions[i].LastUpdate
			s.LastStatus = c.Subscriptions[i].LastStatus
			s.LastError = c.Subscriptions[i].LastError
			s.LastSize = c.Subscriptions[i].LastSize
			s.NextUpdate = c.Subscriptions[i].NextUpdate
			s.CreatedAt = c.Subscriptions[i].CreatedAt
			s.ETag = c.Subscriptions[i].ETag
			c.Subscriptions[i] = s
			return nil
		}
	}
	return fmt.Errorf("subscription %q not found", name)
}

// OutputPath returns the output file path for a subscription.
// Defaults to profiles/<name>.yaml, can be overridden per subscription.
func (c *Config) OutputPath(s *Subscription) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if s.Output != "" {
		return s.Output
	}
	return filepath.Join(filepath.Dir(c.path), "profiles", s.Name+".yaml")
}

// ResolveAgent returns the user-agent for a subscription, falling back to defaults.
func (c *Config) ResolveAgent(s *Subscription) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if s.UserAgent != "" {
		return s.UserAgent
	}
	return c.Defaults.UserAgent
}

// ResolveInterval returns the update interval for a subscription, falling back to defaults.
func (c *Config) ResolveInterval(s *Subscription) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if s.Interval != "" {
		return s.Interval
	}
	return c.Defaults.Interval
}

// ResolveTimeout returns the HTTP timeout in seconds for a subscription.
func (c *Config) ResolveTimeout(s *Subscription) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.Defaults.Timeout > 0 {
		return c.Defaults.Timeout
	}
	return 30
}

func (c *Config) applyDefaults() {
	for i := range c.Subscriptions {
		s := &c.Subscriptions[i]
		if s.UserAgent == "" && c.Defaults.UserAgent != "" {
			s.UserAgent = c.Defaults.UserAgent
		}
		if s.AutoUpdate == nil && c.Defaults.AutoUpdate != nil {
			s.AutoUpdate = c.Defaults.AutoUpdate
		}
		if s.Interval == "" && c.Defaults.Interval != "" {
			s.Interval = c.Defaults.Interval
		}
	}
}
