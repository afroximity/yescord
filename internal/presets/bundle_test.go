package presets

import (
	"strings"
	"testing"
)

func TestBundleSeparatesDNS(t *testing.T) {
	for _, d := range DNSServers {
		got := strings.Join(Args([]string{"-1"}, d.ID, ScopeAll, nil), " ")
		if got != "-1" {
			t.Fatalf("DNS choice changes DPI arguments: %s", got)
		}
	}
	if len(ISPs) != 3 {
		t.Fatalf("want 3 starting profiles, got %d", len(ISPs))
	}
	if Resolve("superonline", "") != "mode1" {
		t.Fatal("Superonline should use the field-tested browser candidate -1")
	}
	for _, s := range []string{"-1 --dns-addr 1.1.1.1", "-1 --dnsv6-port 53"} {
		if _, err := ParseCustom(s); err == nil {
			t.Fatalf("custom DNS bypassed independent control: %s", s)
		}
	}
}
