package core

import (
	"errors"
	"github.com/afroximity/yescord/internal/config"
	"github.com/afroximity/yescord/internal/ipc"
	"path/filepath"
	"testing"
)

func TestStartupSwitchPersistsOnlyAfterOSUpdate(t *testing.T) {
	calls := 0
	fail := false
	c, f := newCore(t, Options{SetStartup: func(on bool) error {
		calls++
		if fail {
			return errors.New("OS refused startup setting")
		}
		return nil
	}})
	defer c.Shutdown()
	if !c.status().StartAtLogin {
		t.Fatal("startup should default on")
	}
	st := do(t, c, "set_startup", "0")
	if st.StartAtLogin || calls != 1 || !f.Running() {
		t.Fatalf("startup off changed current DPI or failed: %+v calls=%d", st, calls)
	}
	if config.Load(filepath.Join(c.o.DataDir, "config.json")).StartAtLogin {
		t.Fatal("startup not persisted")
	}
	fail = true
	if r := c.Handle(ipc.Request{Cmd: "set_startup", Value: "1"}); r.OK || r.Status.StartAtLogin {
		t.Fatal("failed OS update must not change saved startup switch")
	}
	if config.Load(filepath.Join(c.o.DataDir, "config.json")).StartAtLogin {
		t.Fatal("failed startup update persisted")
	}
}
