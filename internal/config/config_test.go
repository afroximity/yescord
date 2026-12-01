package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRoundTripAndSanitize(t *testing.T) {
	p := filepath.Join(t.TempDir(), "sub", "config.json")
	if got := Load(p); got != Default() {
		t.Fatalf("missing file should give defaults, got %+v", got)
	}
	c := Default()
	c.Preset, c.DNS, c.Enabled, c.AutoMethod = "auto", "off", false, "mode9"
	if err := Save(p, c); err != nil {
		t.Fatal(err)
	}
	if got := Load(p); got != c {
		t.Fatalf("round trip: %+v != %+v", got, c)
	}
	os.WriteFile(p, []byte(`{"enabled":true,"preset":"custom","custom_args":"-5 & calc","dns":"evil","scope":"x","auto_method":"zz"}`), 0o644)
	got := Load(p)
	d := Default()
	if got.Preset != d.Preset || got.DNS != d.DNS || got.Scope != d.Scope || got.AutoMethod != "" {
		t.Fatalf("not sanitized: %+v", got)
	}
	os.WriteFile(p, []byte(`{broken`), 0o644)
	if got := Load(p); got != Default() {
		t.Fatalf("broken file should give defaults, got %+v", got)
	}
}
