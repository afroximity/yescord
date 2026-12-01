package tray

import (
	"github.com/afroximity/yescord/internal/ipc"
	"testing"
)

func TestMenuGroupsFollowIndependentCheckboxes(t *testing.T) {
	for _, tc := range []struct {
		name             string
		have, dpi        bool
		dns              string
		wantDPI, wantDNS bool
	}{
		{"both off", true, false, "off", false, false},
		{"DPI only", true, true, "off", true, false},
		{"DNS only", true, false, "cloudflare", false, true},
		{"both on", true, true, "cloudflare", true, true},
		{"unavailable", false, true, "cloudflare", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Checked configuration must stay usable even before the children start.
			got := enabledControls(ipc.Status{Enabled: tc.dpi, DNS: tc.dns}, tc.have)
			if got.DPI != tc.wantDPI || got.DNS != tc.wantDNS {
				t.Fatalf("groups: %+v", got)
			}
		})
	}
}
