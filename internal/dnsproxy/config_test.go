package dnsproxy

import (
	"strings"
	"testing"
)

func TestConfigPinsEncryptedUpstreams(t *testing.T) {
	for _, id := range []string{"cloudflare", "quad9", "google", "quad9-dnscrypt"} {
		s, err := Config(id)
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{"127.0.0.1:53", "[::1]:53", "ignore_system_dns = true", "bootstrap_resolvers = []", "sdns://"} {
			if !strings.Contains(s, want) {
				t.Fatalf("%s lacks %s", id, want)
			}
		}
		if strings.Contains(s, "[sources") {
			t.Fatal("bootstrap requires untrusted system DNS")
		}
	}
	if _, err := Config("bad"); err == nil {
		t.Fatal("unknown provider accepted")
	}
}
