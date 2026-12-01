package core

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/afroximity/yescord/internal/config"
	"github.com/afroximity/yescord/internal/ipc"
	"github.com/afroximity/yescord/internal/probe"
	"github.com/afroximity/yescord/internal/update"
	"path/filepath"
)

type fakeEngine struct {
	mu      sync.Mutex
	running bool
	args    []string
	starts  int
	stops   int
}

func (f *fakeEngine) Start(a []string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.running {
		return errors.New("double start: engine was not stopped first")
	}
	f.running, f.args = true, a
	f.starts++
	return nil
}
func (f *fakeEngine) Stop() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.running = false
	f.stops++
	return nil
}
func (f *fakeEngine) Running() bool { f.mu.Lock(); defer f.mu.Unlock(); return f.running }
func (f *fakeEngine) cmdline() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return strings.Join(f.args, " ")
}
func (f *fakeEngine) crash() { f.mu.Lock(); f.running = false; f.mu.Unlock() }

func newCore(t *testing.T, o Options) (*Core, *fakeEngine) {
	f := &fakeEngine{}
	o.Engine, o.DataDir, o.InstallDir = f, t.TempDir(), "INST"
	o.Logf = t.Logf
	if o.Watch == 0 {
		o.Watch = time.Hour
	}
	c := New(o)
	c.apply()
	return c, f
}

func do(t *testing.T, c *Core, cmd, val string) ipc.Status {
	t.Helper()
	r := c.Handle(ipc.Request{Cmd: cmd, Value: val})
	if !r.OK {
		t.Fatalf("%s %s: %s", cmd, val, r.Error)
	}
	return r.Status
}

func TestLifecycle(t *testing.T) {
	c, f := newCore(t, Options{})
	st := do(t, c, ipc.CmdStatus, "")
	if !st.Running || !st.Enabled || st.Preset != "tt" || st.Method != "ttl5" {
		t.Fatalf("fresh install should run the default: %+v", st)
	}
	if got, want := f.cmdline(), "-5 --set-ttl 5 --dns-addr 77.88.8.8 --dns-port 1253 --dnsv6-addr 2a02:6b8::feed:0ff --dnsv6-port 1253"; got != want {
		t.Fatalf("args %q", got)
	}

	// Exit: stopped now, still enabled for the next boot.
	if st = do(t, c, ipc.CmdSuspend, ""); st.Running || !st.Enabled {
		t.Fatalf("suspend: %+v", st)
	}
	if cfg := config.Load(filepath.Join(c.o.DataDir, "config.json")); !cfg.Enabled {
		t.Fatal("suspend must not be persisted as disabled")
	}
	if st = do(t, c, ipc.CmdResume, ""); !st.Running {
		t.Fatalf("resume: %+v", st)
	}
	n := f.starts
	if do(t, c, ipc.CmdResume, ""); f.starts != n {
		t.Fatal("resume while running must not restart the engine")
	}

	if st = do(t, c, ipc.CmdDisable, ""); st.Running || st.Enabled {
		t.Fatalf("disable: %+v", st)
	}
	if st = do(t, c, ipc.CmdResume, ""); st.Running {
		t.Fatal("resume must not override a persistent disable")
	}
	if st = do(t, c, ipc.CmdEnable, ""); !st.Running {
		t.Fatalf("enable: %+v", st)
	}

	st = do(t, c, ipc.CmdSetPreset, "superonline")
	do(t, c, ipc.CmdSetDNS, "off")
	do(t, c, ipc.CmdSetScope, "list")
	if got := f.cmdline(); st.Method != "mode5" || got != "-5 --blacklist "+filepath.Join("INST", "lists", "yescord-list.txt")+" --blacklist "+filepath.Join(c.o.DataDir, "userlist.txt") {
		t.Fatalf("method=%s args=%q", st.Method, got)
	}
	n = f.starts
	if do(t, c, ipc.CmdRestart, ""); f.starts != n+1 || !f.Running() {
		t.Fatal("restart did not restart")
	}

	for _, bad := range [][2]string{{ipc.CmdSetPreset, "nope"}, {ipc.CmdSetPreset, "custom"}, {ipc.CmdSetDNS, "8.8.8.8"}, {ipc.CmdSetScope, "x"}, {"rm -rf", ""}} {
		if r := c.Handle(ipc.Request{Cmd: bad[0], Value: bad[1]}); r.OK {
			t.Errorf("%v accepted", bad)
		}
	}

	// Settings survive a service restart.
	c.Shutdown()
	if f.Running() {
		t.Fatal("engine left running after shutdown")
	}
	c2 := New(Options{Engine: f, DataDir: c.o.DataDir, InstallDir: "INST", Watch: time.Hour})
	if st := c2.status(); st.Preset != "superonline" || st.DNS != "off" || st.Scope != "list" {
		t.Fatalf("not persisted: %+v", st)
	}
}

func TestWatchdogRestartsCrashedEngineThenGivesUp(t *testing.T) {
	c, f := newCore(t, Options{Watch: 10 * time.Millisecond})
	c.Start()
	defer c.Shutdown()
	wait := func(cond func() bool) bool {
		for i := 0; i < 200; i++ {
			if cond() {
				return true
			}
			time.Sleep(5 * time.Millisecond)
		}
		return false
	}
	wait(f.Running)
	f.crash()
	if !wait(f.Running) {
		t.Fatal("watchdog did not restart the engine")
	}
	do(t, c, ipc.CmdSuspend, "")
	time.Sleep(60 * time.Millisecond)
	if f.Running() {
		t.Fatal("watchdog restarted a suspended engine")
	}
}

func TestAutotune(t *testing.T) {
	var f *fakeEngine
	prober := func(context.Context) []probe.Result {
		line := f.cmdline()
		open := f.Running() && strings.HasPrefix(line, "-9 --dns") // only mode9 works here
		r := probe.Result{Target: probe.Target{Host: "discord.com"}, Total: 4}
		if open {
			r.Pass = 4
		}
		return []probe.Result{r, {Target: probe.Target{Host: "ctl", Control: true}, Pass: 4, Total: 4}}
	}
	c, fe := newCore(t, Options{Prober: prober, Settle: time.Millisecond})
	f = fe
	do(t, c, ipc.CmdSetScope, "list")
	st := do(t, c, ipc.CmdSetPreset, "auto")
	if !st.Tuning {
		t.Fatal("auto should start a run")
	}
	// Commands during a run must return immediately.
	done := make(chan struct{})
	go func() { do(t, c, ipc.CmdSetDNS, "quad9"); close(done) }()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("command blocked behind the tuning run")
	}
	for i := 0; i < 400 && c.status().Tuning; i++ {
		time.Sleep(5 * time.Millisecond)
	}
	st = c.status()
	if st.Tuning || st.TuneSeq != 1 || st.TuneResult != ipc.TuneOK || st.Preset != "auto" || st.Method != "mode9" || !st.Running {
		t.Fatalf("after tune: %+v", st)
	}
	if got := f.cmdline(); !strings.HasPrefix(got, "-9 --dns-addr 9.9.9.9") || !strings.Contains(got, "--blacklist") {
		t.Fatalf("winner should run with the user's dns and scope, got %q", got)
	}
}

type fakeUpdater struct {
	m         *update.Manifest
	installed chan string
}

func (u *fakeUpdater) Check(context.Context, string) (*update.Manifest, error) { return u.m, nil }
func (u *fakeUpdater) Install(_ context.Context, m update.Manifest) error {
	u.installed <- m.Version
	return errors.New("simulated")
}

func TestUpdateCommands(t *testing.T) {
	u := &fakeUpdater{installed: make(chan string, 1)}
	c, _ := newCore(t, Options{Updater: u})
	if r := c.Handle(ipc.Request{Cmd: ipc.CmdUpdateInstall}); r.OK {
		t.Fatal("install without a known update accepted")
	}
	if st := do(t, c, ipc.CmdUpdateCheck, ""); st.UpdateVersion != "" {
		t.Fatalf("%+v", st)
	}
	u.m = &update.Manifest{Version: "3.1.0"}
	if st := do(t, c, ipc.CmdUpdateCheck, ""); st.UpdateVersion != "3.1.0" {
		t.Fatalf("%+v", st)
	}
	if st := do(t, c, ipc.CmdUpdateInstall, ""); !st.Updating {
		t.Fatalf("%+v", st)
	}
	if v := <-u.installed; v != "3.1.0" {
		t.Fatal(v)
	}
	for i := 0; i < 200 && c.status().Updating; i++ {
		time.Sleep(5 * time.Millisecond)
	}
	if st := c.status(); st.Updating || st.UpdateError != "simulated" {
		t.Fatalf("failed install not reported: %+v", st)
	}
	if st := do(t, c, ipc.CmdSetAutoUpdate, "0"); st.AutoUpdate {
		t.Fatal("auto update still on")
	}
}
