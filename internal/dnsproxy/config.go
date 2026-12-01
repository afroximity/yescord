// Package dnsproxy owns the bundled unmodified dnscrypt-proxy resolver.
package dnsproxy

import (
	"fmt"
	"github.com/afroximity/yescord/internal/presets"
	"strings"
)

func Config(id string) (string, error) {
	d, ok := presets.FindDNS(id)
	if !ok {
		return "", fmt.Errorf("unknown encrypted DNS provider %q", id)
	}
	var s strings.Builder
	s.WriteString(`listen_addresses = ['127.0.0.1:53', '[::1]:53']
max_clients = 128
ipv4_servers = true
ipv6_servers = false
dnscrypt_servers = true
doh_servers = true
http3 = false
timeout = 4000
keepalive = 30
ignore_system_dns = true
bootstrap_resolvers = []
netprobe_timeout = 0
cache = true
cache_size = 4096
log_level = 2
`)
	var names []string
	for i := range d.Stamps {
		names = append(names, fmt.Sprintf("'upstream%d'", i))
	}
	fmt.Fprintf(&s, "server_names = [%s]\n", strings.Join(names, ", "))
	for i, stamp := range d.Stamps {
		fmt.Fprintf(&s, "\n[static.upstream%d]\nstamp = '%s'\n", i, stamp)
	}
	return s.String(), nil
}
