package config

import "testing"

func TestRequestedDefaults(t *testing.T) {
	c := Default()
	if !c.Enabled || c.Preset != "mode9" || c.DNS != "cloudflare" {
		t.Fatalf("want DPI -9 and Cloudflare DoH on: %+v", c)
	}
}
