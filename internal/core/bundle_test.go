package core

import (
	"github.com/afroximity/yescord/internal/ipc"
	"testing"
)

type fakeDNS struct {
	id          string
	sets, stops int
}

func (d *fakeDNS) Set(id string) error {
	if d.id != id {
		d.id = id
		d.sets++
	}
	return nil
}
func (d *fakeDNS) Stop() error   { d.id = ""; d.stops++; return nil }
func (d *fakeDNS) Running() bool { return d.id != "" }

func TestDNSAndDPIAreIndependent(t *testing.T) {
	d := &fakeDNS{}
	c, f := newCore(t, Options{DNS: d})
	defer c.Shutdown()
	if !d.Running() {
		t.Fatal("encrypted DNS not started")
	}
	before := d.sets
	do(t, c, ipc.CmdSetPreset, "superonline")
	if d.sets != before || f.cmdline() != "-1" {
		t.Fatal("method restarted/changed DNS or wrong Superonline candidate")
	}
	do(t, c, ipc.CmdDisable, "")
	if f.Running() || !d.Running() {
		t.Fatal("disabling DPI must keep encrypted DNS")
	}
	do(t, c, ipc.CmdSetDNS, "off")
	if d.Running() || f.Running() {
		t.Fatal("DNS off should restore DNS, not enable DPI")
	}
	do(t, c, ipc.CmdEnable, "")
	if !f.Running() || d.Running() {
		t.Fatal("DPI enable should not enable DNS")
	}
	do(t, c, ipc.CmdSetDNS, "cloudflare")
	do(t, c, ipc.CmdSuspend, "")
	if f.Running() || d.Running() {
		t.Fatal("Exit must stop both")
	}
}
