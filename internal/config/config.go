// Package config is the machine-wide service configuration
// (%ProgramData%\Yescord\config.json, writable by SYSTEM/admins only).
package config

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/afroximity/yescord/internal/presets"
)

type Config struct {
	Enabled      bool   `json:"enabled"`
	Preset       string `json:"preset"`      // auto | custom | ISP id | method id
	AutoMethod   string `json:"auto_method"` // last Auto result
	DNS          string `json:"dns"`         // DNS id | off
	LastDNS      string `json:"last_dns"`    // provider retained while DNS encryption is off
	Scope        string `json:"scope"`       // all | list
	CustomArgs   string `json:"custom_args"`
	AutoUpdate   bool   `json:"auto_update"`
	StartAtLogin bool   `json:"start_at_login"`
}

func Default() Config {
	return Config{
		Enabled:      true,
		Preset:       presets.DefaultMethod,
		DNS:          presets.DefaultDNS,
		LastDNS:      presets.DefaultDNS,
		Scope:        presets.ScopeAll,
		AutoUpdate:   true,
		StartAtLogin: true,
	}
}

// Sanitize replaces anything unknown with the default, so a hand-edited or
// older file can never put the service in an undefined state.
func (c *Config) Sanitize() {
	d := Default()
	if _, ok := presets.FindDNS(c.LastDNS); !ok {
		c.LastDNS = d.DNS
	}
	if !presets.ValidPreset(c.Preset) {
		c.Preset = d.Preset
	}
	if c.Preset == presets.PresetCustom {
		if _, err := presets.ParseCustom(c.CustomArgs); err != nil {
			c.Preset = d.Preset
		}
	}
	if _, ok := presets.FindMethod(c.AutoMethod); !ok {
		c.AutoMethod = ""
	}
	if c.DNS == "doh-cloudflare" || c.DNS == "yandex" || c.DNS == "adguard" || c.DNS == "opendns" {
		c.DNS = presets.DefaultDNS
	}
	if c.DNS == "doh-quad9" {
		c.DNS = "quad9"
	}
	if c.DNS == "doh-google" {
		c.DNS = "google"
	}
	if c.Preset == "turknet" || c.Preset == "kablonet" {
		c.Preset = "mode5"
	}
	if _, ok := presets.FindDNS(c.DNS); !ok && c.DNS != presets.DNSOff {
		c.DNS = d.DNS
	}
	if c.Scope != presets.ScopeAll && c.Scope != presets.ScopeList {
		c.Scope = d.Scope
	}
}

// Load returns defaults when the file is missing or unreadable.
func Load(path string) Config {
	c := Default()
	b, err := os.ReadFile(path)
	if err != nil {
		return c
	}
	if json.Unmarshal(b, &c) != nil {
		return Default()
	}
	c.Sanitize()
	return c
}

// Save writes atomically (temp file + rename).
func Save(path string, c Config) error {
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
