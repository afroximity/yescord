// Package core is the service's brain: it owns the configuration, decides
// whether the engine should run and with which arguments, and executes the
// tray's commands. It has no Windows dependencies so it can be tested anywhere.
package core

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/afroximity/yescord/internal/autotune"
	"github.com/afroximity/yescord/internal/config"
	"github.com/afroximity/yescord/internal/ipc"
	"github.com/afroximity/yescord/internal/presets"
	"github.com/afroximity/yescord/internal/probe"
	"github.com/afroximity/yescord/internal/update"
	"github.com/afroximity/yescord/internal/version"
)

// Engine runs GoodbyeDPI. Stop must also unload the WinDivert driver.
type Engine interface {
	Start(args []string) error
	Stop() error
	Running() bool
}

type DNSManager interface {
	Set(id string) error
	Stop() error
	Running() bool
}

// Updater finds and installs updates.
type Updater interface {
	Check(ctx context.Context, current string) (*update.Manifest, error)
	Install(ctx context.Context, m update.Manifest) error
}

type Options struct {
	InstallDir string
	DataDir    string
	Engine     Engine
	DNS        DNSManager
	SetStartup func(bool) error
	Updater    Updater
	Prober     autotune.Prober // nil: real network probe
	Lookup     func(ctx context.Context, host, server string) ([]string, error)
	Settle     time.Duration // wait after engine start before probing
	Watch      time.Duration // watchdog interval
	Logf       func(string, ...any)
}

const maxEngineFailures = 5

type Core struct {
	o Options

	mu          sync.Mutex // guards everything below
	cfg         config.Config
	suspended   bool
	closed      bool
	tuning      bool
	tuneCancel  context.CancelFunc
	tuneSeq     int
	tuneResult  string
	failures    int
	updVersion  string
	updM        *update.Manifest
	updating    bool
	updErr      string
	dnsErr      string
	appliedArgs string

	op   sync.Mutex // serializes engine start/stop sequences
	stop chan struct{}
	wg   sync.WaitGroup
}

func New(o Options) *Core {
	if o.Logf == nil {
		o.Logf = func(string, ...any) {}
	}
	if o.Prober == nil {
		o.Lookup = probe.Lookup
		o.Prober = func(ctx context.Context) []probe.Result { return probe.Run(ctx, probe.Targets, 2) }
	}
	if o.Settle == 0 {
		o.Settle = 1500 * time.Millisecond
	}
	if o.Watch == 0 {
		o.Watch = 5 * time.Second
	}
	return &Core{o: o, cfg: config.Load(filepath.Join(o.DataDir, "config.json")), stop: make(chan struct{})}
}

// Start applies the saved state and starts the background loops.
func (c *Core) Start() {
	c.wg.Add(2)
	go func() { defer c.wg.Done(); c.apply(); c.watchdog() }()
	go func() { defer c.wg.Done(); c.updateLoop() }()
}

// Shutdown stops the loops and the engine. Called on service stop.
func (c *Core) Shutdown() {
	close(c.stop)
	c.mu.Lock()
	c.closed = true
	if c.tuneCancel != nil {
		c.tuneCancel()
	}
	c.mu.Unlock()
	c.op.Lock()
	if err := c.o.Engine.Stop(); err != nil {
		c.o.Logf("engine stop: %v", err)
	}
	if c.o.DNS != nil {
		if err := c.o.DNS.Stop(); err != nil {
			c.o.Logf("DNS restore: %v", err)
		}
	}
	c.op.Unlock()
	c.wg.Wait()
}

func (c *Core) save() {
	if err := config.Save(filepath.Join(c.o.DataDir, "config.json"), c.cfg); err != nil {
		c.o.Logf("config save: %v", err)
	}
}

func (c *Core) lists() []string {
	return []string{filepath.Join(c.o.InstallDir, "lists", "hosts.txt"), filepath.Join(c.o.DataDir, "userlist.txt")}
}

// methodArgs returns the arguments of the selected preset. Caller holds mu.
func (c *Core) methodArgs() (id string, args []string) {
	if c.cfg.Preset == presets.PresetCustom {
		if a, err := presets.ParseCustom(c.cfg.CustomArgs); err == nil {
			return presets.PresetCustom, a
		}
	}
	id = presets.Resolve(c.cfg.Preset, c.cfg.AutoMethod)
	m, _ := presets.FindMethod(id)
	return id, m.Args
}

// apply brings the engine in line with the configuration: stopped, or
// (re)started with the current arguments. It is a no-op during Auto, which
// applies when it finishes.
func (c *Core) apply() {
	c.mu.Lock()
	busy := c.tuning
	c.mu.Unlock()
	if busy {
		return // never make a tray command wait minutes for the engine lock
	}
	c.op.Lock()
	defer c.op.Unlock()
	c.applyLocked()
}

func (c *Core) applyLocked() {
	c.mu.Lock()
	if c.tuning {
		c.mu.Unlock()
		return
	}
	want := c.cfg.Enabled && !c.suspended && !c.closed
	dnsWant := !c.suspended && !c.closed && c.cfg.DNS != presets.DNSOff
	dnsID := c.cfg.DNS
	_, margs := c.methodArgs()
	args := presets.Args(margs, c.cfg.DNS, c.cfg.Scope, c.lists())
	c.mu.Unlock()

	if c.o.DNS != nil {
		var err error
		if dnsWant {
			err = c.o.DNS.Set(dnsID)
		} else {
			err = c.o.DNS.Stop()
		}
		c.mu.Lock()
		c.dnsErr = ""
		if err != nil {
			c.dnsErr = err.Error()
			c.o.Logf("DNS: %v", err)
		}
		c.mu.Unlock()
	}
	key := strings.Join(args, "\x00")
	if want && c.o.Engine.Running() && c.appliedArgs == key {
		return
	}
	if err := c.o.Engine.Stop(); err != nil {
		c.o.Logf("engine stop: %v", err)
	}
	c.appliedArgs = ""
	if !want {
		return
	}
	if err := c.o.Engine.Start(args); err != nil {
		c.o.Logf("engine start %v: %v", args, err)
		return
	}
	c.appliedArgs = key
	c.o.Logf("engine started: %v", args)
}

// watchdog restarts a crashed engine, giving up after repeated failures until
// the next command.
func (c *Core) watchdog() {
	lastDNSCheck := time.Now()
	t := time.NewTicker(c.o.Watch)
	defer t.Stop()
	for {
		select {
		case <-c.stop:
			return
		case <-t.C:
		}
		c.mu.Lock()

		dnsWant := c.cfg.DNS != presets.DNSOff && !c.suspended && !c.tuning
		want := c.cfg.Enabled && !c.suspended && !c.tuning
		tries := c.failures
		c.mu.Unlock()
		if dnsWant && c.o.DNS != nil && (!c.o.DNS.Running() || time.Since(lastDNSCheck) > 30*time.Second) && c.op.TryLock() {
			lastDNSCheck = time.Now()
			c.applyLocked()
			c.op.Unlock()
		}
		if !want || c.o.Engine.Running() {
			if want && tries != 0 {
				c.mu.Lock()
				c.failures = 0
				c.mu.Unlock()
			}
			continue
		}
		if tries >= maxEngineFailures {
			continue
		}
		c.mu.Lock()
		c.failures++
		c.mu.Unlock()
		c.o.Logf("watchdog: engine is not running, restart %d/%d", tries+1, maxEngineFailures)
		if c.op.TryLock() {
			c.applyLocked()
			c.op.Unlock()
		}
	}
}

func (c *Core) status() ipc.Status {
	c.mu.Lock()
	defer c.mu.Unlock()
	id, _ := c.methodArgs()
	_, cerr := presets.ParseCustom(c.cfg.CustomArgs)
	return ipc.Status{
		Version:       version.Version,
		Enabled:       c.cfg.Enabled,
		Running:       c.o.Engine.Running(),
		Preset:        c.cfg.Preset,
		Method:        id,
		DNS:           c.cfg.DNS,
		DNSRunning:    c.o.DNS != nil && c.o.DNS.Running(),
		DNSError:      c.dnsErr,
		Scope:         c.cfg.Scope,
		HasCustom:     cerr == nil,
		AutoUpdate:    c.cfg.AutoUpdate,
		StartAtLogin:  c.cfg.StartAtLogin,
		Tuning:        c.tuning,
		TuneSeq:       c.tuneSeq,
		TuneResult:    c.tuneResult,
		UpdateVersion: c.updVersion,
		Updating:      c.updating,
		UpdateError:   c.updErr,
	}
}

// Handle executes one tray command.
func (c *Core) Handle(req ipc.Request) ipc.Response {
	err := c.handle(req)
	if (req.Cmd == ipc.CmdSetDNS || req.Cmd == ipc.CmdSetDNSEnabled) && err == "" {
		c.mu.Lock()
		err = c.dnsErr
		c.mu.Unlock()
	}
	resp := ipc.Response{OK: err == "", Error: err, Status: c.status()}
	return resp
}

func (c *Core) handle(req ipc.Request) string {
	// change mutates the config under the lock, saves, then re-applies.
	change := func(f func() string) string {
		c.mu.Lock()
		if e := f(); e != "" {
			c.mu.Unlock()
			return e
		}
		c.failures = 0
		c.save()
		c.mu.Unlock()
		c.apply()
		return ""
	}
	switch req.Cmd {
	case ipc.CmdStatus:
		return ""
	case ipc.CmdEnable:
		return change(func() string { c.cfg.Enabled, c.suspended = true, false; return "" })
	case ipc.CmdDisable:
		c.cancelTune()
		return change(func() string { c.cfg.Enabled = false; return "" })
	case ipc.CmdRestart:
		c.op.Lock()
		c.appliedArgs = ""
		c.op.Unlock()
		return change(func() string { return "" })
	case ipc.CmdSuspend:
		c.cancelTune()
		c.mu.Lock()
		c.suspended = true
		c.mu.Unlock()
		c.apply()
		return ""
	case ipc.CmdResume:
		c.mu.Lock()
		was := c.suspended
		c.suspended = false
		c.failures = 0
		c.mu.Unlock()
		if was {
			c.apply()
		}
		return ""
	case ipc.CmdSetPreset:
		if req.Value == presets.PresetAuto {
			return c.startTune()
		}
		return change(func() string {
			if !presets.ValidPreset(req.Value) {
				return "unknown preset"
			}
			if req.Value == presets.PresetCustom {
				if _, err := presets.ParseCustom(c.cfg.CustomArgs); err != nil {
					return "custom_args is not set in config.json"
				}
			}
			c.cfg.Preset = req.Value
			return ""
		})
	case ipc.CmdAutotune:
		return c.startTune()
	case ipc.CmdSetDNSEnabled:
		if req.Value != "0" && req.Value != "1" {
			return "invalid DNS switch"
		}
		return change(func() string {
			if req.Value == "0" {
				if c.cfg.DNS != presets.DNSOff {
					c.cfg.LastDNS = c.cfg.DNS
				}
				c.cfg.DNS = presets.DNSOff
			} else {
				c.cfg.DNS = c.cfg.LastDNS
			}
			return ""
		})
	case ipc.CmdSetDNS:
		return change(func() string {
			if _, ok := presets.FindDNS(req.Value); !ok && req.Value != presets.DNSOff {
				return "unknown dns"
			}
			if req.Value == presets.DNSOff {
				if c.cfg.DNS != presets.DNSOff {
					c.cfg.LastDNS = c.cfg.DNS
				}
			} else {
				c.cfg.LastDNS = req.Value
			}
			c.cfg.DNS = req.Value
			return ""
		})
	case ipc.CmdSetScope:
		return change(func() string {
			if req.Value != presets.ScopeAll && req.Value != presets.ScopeList {
				return "unknown scope"
			}
			c.cfg.Scope = req.Value
			return ""
		})
	case ipc.CmdSetStartup:
		if req.Value != "0" && req.Value != "1" {
			return "invalid startup switch"
		}
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.o.SetStartup == nil {
			return "startup setting unavailable"
		}
		on := req.Value == "1"
		if err := c.o.SetStartup(on); err != nil {
			return err.Error()
		}
		c.cfg.StartAtLogin = on
		c.save()
		return ""
	case ipc.CmdSetAutoUpdate:
		c.mu.Lock()
		c.cfg.AutoUpdate = req.Value == "1"
		c.save()
		c.mu.Unlock()
		return ""
	case ipc.CmdUpdateCheck:
		if err := c.checkUpdate(context.Background()); err != nil {
			return err.Error()
		}
		return ""
	case ipc.CmdUpdateInstall:
		return c.startInstall()
	}
	return "unknown command"
}

// ---- Auto ----

func (c *Core) cancelTune() {
	c.mu.Lock()
	if c.tuneCancel != nil {
		c.tuneCancel()
	}
	c.mu.Unlock()
}

type tuneEngine struct{ c *Core }

func (t tuneEngine) StartMethod(m presets.Method) error {
	t.c.mu.Lock()
	dns := t.c.cfg.DNS
	t.c.mu.Unlock()
	// Always tested on all traffic, so a method that breaks ordinary sites is caught.
	return t.c.o.Engine.Start(presets.Args(m.Args, dns, presets.ScopeAll, nil))
}
func (t tuneEngine) Stop() error { return t.c.o.Engine.Stop() }

func (c *Core) applyDNSForTune() {
	if c.o.DNS == nil {
		return
	}
	c.mu.Lock()
	id := c.cfg.DNS
	c.mu.Unlock()
	if id != presets.DNSOff {
		if err := c.o.DNS.Set(id); err != nil {
			c.o.Logf("DNS before auto: %v", err)
		}
	}
}

func (c *Core) startTune() string {
	c.mu.Lock()
	if c.tuning {
		c.mu.Unlock()
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
	c.tuning, c.tuneCancel = true, cancel
	c.mu.Unlock()

	c.wg.Add(1)
	go func() {
		defer c.wg.Done()
		defer cancel()
		c.op.Lock()
		defer c.op.Unlock()
		c.applyDNSForTune()
		c.logDNS(ctx)
		out, err := autotune.Run(ctx, tuneEngine{c}, presets.Methods, c.o.Prober, c.o.Settle, nil, c.o.Logf)
		c.mu.Lock()
		switch {
		case ctx.Err() != nil:
			c.tuneResult = ipc.TuneFailed
		case out.NoBlock:
			c.tuneResult = ipc.TuneNoBlock
		case err != nil:
			c.tuneResult = ipc.TuneFailed
		default:
			c.tuneResult = ipc.TuneOK
			c.cfg.Preset, c.cfg.AutoMethod = presets.PresetAuto, out.Method
			c.cfg.Enabled, c.suspended = true, false
			c.save()
		}
		c.o.Logf("autotune finished: %s method=%q score=%.1f baseline=%.1f err=%v", c.tuneResult, out.Method, out.Score, out.Baseline, err)
		c.tuning, c.tuneCancel = false, nil
		c.failures = 0
		c.tuneSeq++
		c.mu.Unlock()
		c.applyLocked()
	}()
	return ""
}

// ---- updates ----

// logDNS records what the system resolver and each selectable server answer
// for a blocked name with the engine stopped.
func (c *Core) logDNS(ctx context.Context) {
	if c.o.Lookup == nil {
		return
	}
	const host = "discord.com"
	_ = tuneEngine{c}.Stop()
	addrs, err := c.o.Lookup(ctx, host, "")
	c.o.Logf("dns system: %s -> %v %v", host, addrs, err)
	for _, d := range presets.DNSServers {
		_ = d // upstreams are now encrypted; never probe plaintext fallbacks here.
	}
}

func (c *Core) checkUpdate(ctx context.Context) error {
	if c.o.Updater == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	m, err := c.o.Updater.Check(ctx, version.Version)
	c.mu.Lock()
	defer c.mu.Unlock()
	if err != nil {
		c.o.Logf("update check: %v", err)
		return err
	}
	if m == nil {
		c.updVersion, c.updM = "", nil
		return nil
	}
	c.updVersion, c.updM = m.Version, m
	return nil
}

func (c *Core) startInstall() string {
	c.mu.Lock()
	m := c.updM
	if m == nil {
		c.mu.Unlock()
		return "no update available"
	}
	if c.updating {
		c.mu.Unlock()
		return ""
	}
	c.updating, c.updErr = true, ""
	c.mu.Unlock()
	c.wg.Add(1)
	go func() {
		defer c.wg.Done()
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
		defer cancel()
		// On success the installer stops this service, so normally this
		// goroutine never gets to clear the flag itself.
		err := c.o.Updater.Install(ctx, *m)
		if err == nil {
			select {
			case <-c.stop:
				return
			case <-time.After(3 * time.Minute):
				err = errors.New("installer did not finish")
			}
		}
		c.o.Logf("update install: %v", err)
		c.mu.Lock()
		c.updating, c.updErr = false, err.Error()
		c.mu.Unlock()
	}()
	return ""
}

func (c *Core) updateLoop() {
	wait := 2 * time.Minute
	for {
		select {
		case <-c.stop:
			return
		case <-time.After(wait):
		}
		wait = 12 * time.Hour
		if c.checkUpdate(context.Background()) != nil {
			wait = time.Hour
			continue
		}
		c.mu.Lock()
		auto := c.cfg.AutoUpdate && c.updM != nil
		c.mu.Unlock()
		if auto {
			c.startInstall()
		}
	}
}
