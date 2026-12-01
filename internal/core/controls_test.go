package core

import (
	"github.com/afroximity/yescord/internal/ipc"
	"testing"
)

func TestDNSToggleRemembersProvider(t *testing.T) {
	d := &fakeDNS{}
	c, f := newCore(t, Options{DNS: d})
	defer c.Shutdown()
	do(t, c, ipc.CmdSetDNS, "quad9")
	st := do(t, c, "set_dns_enabled", "0")
	if d.Running() || !f.Running() || st.DNS != "off" {
		t.Fatalf("DNS off touched DPI or did not stop: %+v", st)
	}
	st = do(t, c, "set_dns_enabled", "1")
	if !d.Running() || d.id != "quad9" || !f.Running() {
		t.Fatalf("provider not remembered: %+v", st)
	}
	do(t, c, "set_dns_enabled", "0")
	c2 := New(Options{DataDir: c.o.DataDir, Engine: &fakeEngine{}, DNS: &fakeDNS{}})
	defer c2.Shutdown()
	st = do(t, c2, "set_dns_enabled", "1")
	if st.DNS != "quad9" {
		t.Fatalf("provider lost across restart: %+v", st)
	}
}
