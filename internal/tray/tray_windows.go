// Package tray is the notification-area icon: the only UI the program has.
// It runs as the logged-in user and drives the service over the pipe.
package tray

import (
	_ "embed"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"fyne.io/systray"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"github.com/afroximity/yescord/internal/brand"
	"github.com/afroximity/yescord/internal/ipc"
	"github.com/afroximity/yescord/internal/presets"
	"github.com/afroximity/yescord/internal/version"
	"github.com/afroximity/yescord/internal/winsvc"
)

//go:embed icon_on.ico
var iconOn []byte

//go:embed icon_off.ico
var iconOff []byte

type app struct {
	mu        sync.Mutex
	lang      string
	st        ipc.Status
	have      bool // st holds a real answer
	tuneSeq   int
	seenTune  bool
	iconState int // 0 unset, 1 on, 2 off
	respawned bool
	isReady   atomic.Bool
	logged    bool
	drawn     string // what the menu currently shows
	mutex     windows.Handle

	enabled, restart         *systray.MenuItem
	preset, auto, methods    *systray.MenuItem
	custom                   *systray.MenuItem
	isps, meths              map[string]*systray.MenuItem
	dns, dnsEnabled          *systray.MenuItem
	startup                  *systray.MenuItem
	dnsItems                 map[string]*systray.MenuItem
	scope, scopeAll          *systray.MenuItem
	scopeList, editList      *systray.MenuItem
	update, autoUpdate       *systray.MenuItem
	language, langTR, langEN *systray.MenuItem
	about, exit              *systray.MenuItem
}

// Run shows the tray icon and blocks until Exit. respawned is set when an
// updated tray replaces the previous one.
func Run(respawned bool) {
	openLog()
	log.Printf("tray %s starting (pid %d, respawned=%v)", version.Version, os.Getpid(), respawned)
	a := &app{respawned: respawned, lang: loadLang()}
	name, _ := windows.UTF16PtrFromString(brand.TrayMutex())
	for i := 0; ; i++ {
		h, err := windows.CreateMutex(nil, false, name)
		if err == nil {
			a.mutex = h
			break
		}
		if h != 0 {
			windows.CloseHandle(h)
		}
		// Already running. A respawned tray waits for its predecessor to leave.
		if !respawned || i > 50 {
			log.Printf("another tray is already running, leaving: %v", err)
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	// If the taskbar refuses the icon (it can while Explorer is still
	// starting), the library never calls ready and would sit there invisible,
	// blocking every later start. Try again from a fresh process instead.
	go func() {
		time.Sleep(15 * time.Second)
		if a.isReady.Load() {
			return
		}
		try, _ := strconv.Atoi(os.Getenv(retryEnv))
		log.Printf("tray icon did not come up (attempt %d)", try+1)
		windows.CloseHandle(a.mutex)
		if exe, err := os.Executable(); err == nil && try < 5 {
			cmd := exec.Command(exe, "tray", "--respawned")
			cmd.Env = append(os.Environ(), retryEnv+"="+strconv.Itoa(try+1))
			_ = cmd.Start()
		}
		os.Exit(1)
	}()
	systray.Run(a.ready, func() { log.Printf("tray exit") })
}

const retryEnv = "TRAY_RETRY"

// openLog sends the log, the tray library's errors and any crash trace to
// %LocalAppData%\<ID>\tray.log. The program has no console.
func openLog() {
	dir, err := os.UserCacheDir()
	if err != nil {
		return
	}
	dir = filepath.Join(dir, brand.ID)
	_ = os.MkdirAll(dir, 0o755)
	path := filepath.Join(dir, "tray.log")
	if fi, err := os.Stat(path); err == nil && fi.Size() > 256<<10 {
		_ = os.Remove(path)
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	log.SetOutput(f)
	_ = debug.SetCrashOutput(f, debug.CrashOptions{})
}

func (a *app) t() texts { return langs[a.lang] }

func (a *app) ready() {
	a.isReady.Store(true)
	log.Printf("tray icon registered")
	systray.SetIcon(iconOff)
	a.enabled = systray.AddMenuItemCheckbox("", "", false)
	a.restart = systray.AddMenuItem("", "")

	a.preset = systray.AddMenuItem("", "")
	a.auto = systray.AddMenuItemCheckbox("", "", false)
	a.isps = map[string]*systray.MenuItem{}
	for _, i := range presets.ISPs {
		a.isps[i.ID] = a.preset.AddSubMenuItemCheckbox(i.Name, "", false)
	}
	a.methods = systray.AddMenuItem("", "")
	a.meths = map[string]*systray.MenuItem{}
	for _, m := range presets.Methods {
		a.meths[m.ID] = a.methods.AddSubMenuItemCheckbox(m.Label(), "", false)
	}
	a.custom = a.methods.AddSubMenuItemCheckbox("", "", false)
	a.custom.Hide()

	a.scope = systray.AddMenuItem("", "")
	a.scopeAll = a.scope.AddSubMenuItemCheckbox("", "", false)
	a.scopeList = a.scope.AddSubMenuItemCheckbox("", "", false)
	a.editList = a.scope.AddSubMenuItem("", "")
	systray.AddSeparator()
	a.dnsEnabled = systray.AddMenuItemCheckbox("", "", false)
	a.dns = systray.AddMenuItem("", "")
	a.dnsItems = map[string]*systray.MenuItem{}
	for _, d := range presets.DNSServers {
		a.dnsItems[d.ID] = a.dns.AddSubMenuItemCheckbox(d.Name, "", false)
	}
	systray.AddSeparator()
	a.startup = systray.AddMenuItemCheckbox("", "", false)

	a.update = systray.AddMenuItem("", "")
	a.autoUpdate = systray.AddMenuItemCheckbox("", "", false)
	a.language = systray.AddMenuItem(langMenuTitle, "")
	a.langTR = a.language.AddSubMenuItemCheckbox("Türkçe", "", false)
	a.langEN = a.language.AddSubMenuItemCheckbox("English", "", false)
	a.about = systray.AddMenuItem("", "")
	systray.AddSeparator()
	a.exit = systray.AddMenuItem("", "")

	on := func(it *systray.MenuItem, f func()) {
		go func() {
			for range it.ClickedCh {
				f()
			}
		}()
	}
	cmd := func(c, v string) func() { return func() { a.send(c, v) } }

	on(a.enabled, func() {
		a.mu.Lock()
		en := a.st.Enabled && a.have
		a.mu.Unlock()
		if en {
			a.send(ipc.CmdDisable, "")
		} else {
			a.send(ipc.CmdEnable, "")
		}
	})
	on(a.restart, cmd(ipc.CmdRestart, ""))
	on(a.auto, cmd(ipc.CmdSetPreset, presets.PresetAuto))
	on(a.custom, cmd(ipc.CmdSetPreset, presets.PresetCustom))
	for id, it := range a.isps {
		on(it, cmd(ipc.CmdSetPreset, id))
	}
	for id, it := range a.meths {
		on(it, cmd(ipc.CmdSetPreset, id))
	}
	for id, it := range a.dnsItems {
		on(it, cmd(ipc.CmdSetDNS, id))
	}
	on(a.dnsEnabled, func() {
		a.mu.Lock()
		on := a.have && a.st.DNS != presets.DNSOff
		a.mu.Unlock()
		value := "1"
		if on {
			value = "0"
		}
		a.send(ipc.CmdSetDNSEnabled, value)
	})
	on(a.startup, func() {
		a.mu.Lock()
		on := a.st.StartAtLogin
		a.mu.Unlock()
		value := "1"
		if on {
			value = "0"
		}
		a.send(ipc.CmdSetStartup, value)
	})
	on(a.scopeAll, cmd(ipc.CmdSetScope, presets.ScopeAll))
	on(a.scopeList, cmd(ipc.CmdSetScope, presets.ScopeList))
	on(a.editList, func() {
		_ = exec.Command("notepad.exe", filepath.Join(winsvc.DataDir(), "userlist.txt")).Start()
	})
	on(a.update, a.clickUpdate)
	on(a.autoUpdate, func() {
		a.mu.Lock()
		v := "1"
		if a.st.AutoUpdate {
			v = "0"
		}
		a.mu.Unlock()
		a.send(ipc.CmdSetAutoUpdate, v)
	})
	on(a.langTR, func() { a.setLang("tr") })
	on(a.langEN, func() { a.setLang("en") })
	on(a.about, func() { msgBox(fmt.Sprintf(aboutText, brand.Name, version.Version)) })
	on(a.exit, func() {
		// Exit turns the bypass off cleanly (engine and driver unloaded, no
		// reboot needed). It comes back with the tray or at the next boot.
		_, _ = ipc.Call(ipc.Request{Cmd: ipc.CmdSuspend}, 20*time.Second)
		systray.Quit()
	})

	a.render()
	log.Printf("menu built")
	go a.loop()
}

func (a *app) loop() {
	a.send(ipc.CmdResume, "")
	for range time.Tick(2 * time.Second) {
		a.send(ipc.CmdStatus, "")
	}
}

// send runs one command and redraws from the answer. If the service is not
// running it is started (allowed for normal users) and the command retried.
func (a *app) send(c, v string) (ipc.Response, bool) {
	req := ipc.Request{Cmd: c, Value: v}
	resp, err := ipc.Call(req, 40*time.Second)
	if err != nil {
		if winsvc.StartUnprivileged() == nil {
			for i := 0; i < 20 && err != nil; i++ {
				time.Sleep(250 * time.Millisecond)
				resp, err = ipc.Call(req, 40*time.Second)
			}
		}
	}
	a.mu.Lock()
	if (err == nil) != a.have || !a.logged {
		a.logged = true
		if err != nil {
			log.Printf("service not reachable: %v", err)
		} else {
			log.Printf("service answered: version=%s enabled=%v running=%v preset=%s", resp.Status.Version, resp.Status.Enabled, resp.Status.Running, resp.Status.Preset)
		}
	}
	a.have = err == nil
	if err == nil {
		a.st = resp.Status
	}
	a.mu.Unlock()
	a.render()
	if err == nil && !resp.OK && c != ipc.CmdStatus {
		go msgBox(a.t().SettingFailed)
		log.Printf("command %s failed: %s", c, resp.Error)
	}
	if err == nil {
		a.afterStatus(resp.Status)
	}
	return resp, err == nil
}

func (a *app) afterStatus(st ipc.Status) {
	// An update replaced the program: hand over to the new tray.
	if st.Version != version.Version && !a.respawned {
		if exe, err := os.Executable(); err == nil {
			next := filepath.Join(filepath.Dir(exe), brand.Exe())
			a.mu.Lock()
			a.respawned = true
			a.mu.Unlock()
			if exec.Command(next, "tray", "--respawned").Start() == nil {
				windows.CloseHandle(a.mutex)
				systray.Quit()
				return
			}
		}
	}
	a.mu.Lock()
	// Only a run that finishes while this tray is watching is announced.
	changed := a.seenTune && st.TuneSeq != a.tuneSeq
	a.tuneSeq, a.seenTune = st.TuneSeq, true
	t := a.t()
	a.mu.Unlock()
	if !changed {
		return
	}
	switch st.TuneResult {
	case ipc.TuneOK:
		label := st.Method
		if m, ok := presets.FindMethod(st.Method); ok {
			label = m.Label()
		}
		go msgBox(fmt.Sprintf(t.TuneOK, label))
	case ipc.TuneNoBlock:
		go msgBox(t.TuneNoBlock)
	case ipc.TuneFailed:
		go msgBox(t.TuneFailed)
	}
}

func (a *app) clickUpdate() {
	a.mu.Lock()
	avail := a.have && a.st.UpdateVersion != ""
	t := a.t()
	a.mu.Unlock()
	if avail {
		a.send(ipc.CmdUpdateInstall, "")
		return
	}
	resp, ok := a.send(ipc.CmdUpdateCheck, "")
	switch {
	case !ok || !resp.OK:
		msgBox(t.UpdateCheckFailed)
	case resp.Status.UpdateVersion == "":
		msgBox(fmt.Sprintf(t.UpToDate, brand.Name))
	}
}

func (a *app) setLang(l string) {
	a.mu.Lock()
	a.lang = l
	a.mu.Unlock()
	if k, _, err := registry.CreateKey(registry.CURRENT_USER, brand.RegKey(), registry.SET_VALUE); err == nil {
		_ = k.SetStringValue("Language", l)
		k.Close()
	}
	a.render()
}

func loadLang() string {
	if k, err := registry.OpenKey(registry.CURRENT_USER, brand.RegKey(), registry.QUERY_VALUE); err == nil {
		defer k.Close()
		if v, _, err := k.GetStringValue("Language"); err == nil && v == "en" {
			return "en"
		}
	}
	return "tr"
}

func check(it *systray.MenuItem, on bool) {
	if on {
		it.Check()
	} else {
		it.Uncheck()
	}
}

func able(on bool, items ...*systray.MenuItem) {
	for _, it := range items {
		if on {
			it.Enable()
		} else {
			it.Disable()
		}
	}
}

// render redraws the icon and the whole menu from the last known status.
func (a *app) render() {
	a.mu.Lock()
	defer a.mu.Unlock()
	t, st, ok := a.t(), a.st, a.have
	on := ok && (st.Running || st.DNSRunning)

	// Touching an item rebuilds it, and Windows closes an open submenu when
	// that happens. Only redraw when something actually changed.
	key := fmt.Sprintf("%s|%v|%+v", a.lang, ok, st)
	if key == a.drawn {
		return
	}
	a.drawn = key

	want := 2
	if on {
		want = 1
	}
	if want != a.iconState {
		a.iconState = want
		if on {
			systray.SetIcon(iconOn)
		} else {
			systray.SetIcon(iconOff)
		}
	}
	if on {
		systray.SetTooltip(fmt.Sprintf(t.TipOn, brand.Name))
	} else {
		systray.SetTooltip(fmt.Sprintf(t.TipOff, brand.Name))
	}

	a.enabled.SetTitle(t.Enabled)
	check(a.enabled, ok && st.Enabled)
	a.restart.SetTitle(t.Restart)
	able(ok && st.Enabled && !st.Tuning, a.restart)

	a.preset.SetTitle(t.Preset)
	if p, found := presets.FindISP(st.Preset); found {
		a.preset.SetTitle(t.Preset + ": " + p.Name)
	}
	if st.Tuning {
		a.auto.SetTitle(t.AutoBusy)
	} else {
		a.auto.SetTitle(t.Auto)
	}
	check(a.auto, st.Preset == presets.PresetAuto)
	for id, it := range a.isps {
		check(it, st.Preset == id)
	}
	a.methods.SetTitle(t.Methods)
	if m, found := presets.FindMethod(st.Preset); found {
		a.methods.SetTitle(t.Methods + ": " + m.Label())
	}
	for id, it := range a.meths {
		check(it, st.Preset == id)
	}
	a.custom.SetTitle(t.Custom)
	check(a.custom, st.Preset == presets.PresetCustom)
	if st.HasCustom {
		a.custom.Show()
	} else {
		a.custom.Hide()
	}

	a.dnsEnabled.SetTitle(t.DNSEnabled)
	check(a.dnsEnabled, ok && st.DNS != presets.DNSOff)
	a.dns.SetTitle(t.DNS)
	if d, found := presets.FindDNS(st.DNS); found && st.DNSRunning {
		a.dns.SetTitle(t.DNS + ": " + d.Name)
	}
	for id, it := range a.dnsItems {
		check(it, st.DNS == id)
	}
	a.startup.SetTitle(t.Startup)
	check(a.startup, ok && st.StartAtLogin)

	a.scope.SetTitle(t.Scope)
	a.scopeAll.SetTitle(t.ScopeAll)
	check(a.scopeAll, st.Scope == presets.ScopeAll)
	a.scopeList.SetTitle(t.ScopeList)
	check(a.scopeList, st.Scope == presets.ScopeList)
	a.editList.SetTitle(t.EditList)

	switch {
	case st.Updating:
		a.update.SetTitle(t.Updating)
	case st.UpdateVersion != "":
		a.update.SetTitle(fmt.Sprintf(t.InstallUpdate, st.UpdateVersion))
	default:
		a.update.SetTitle(t.CheckUpdate)
	}
	able(ok && !st.Updating, a.update)
	a.autoUpdate.SetTitle(t.AutoUpdate)
	check(a.autoUpdate, st.AutoUpdate)

	check(a.langTR, a.lang == "tr")
	check(a.langEN, a.lang == "en")
	a.about.SetTitle(t.About)
	a.exit.SetTitle(t.Exit)

	// Settings need the service; while Auto runs they wait for it to finish.
	groups := enabledControls(st, ok)
	able(groups.DPI, a.auto, a.preset, a.methods, a.scope, a.scopeAll, a.scopeList, a.editList)
	for _, it := range a.isps {
		able(groups.DPI, it)
	}
	for _, it := range a.meths {
		able(groups.DPI, it)
	}
	able(groups.DPI, a.custom)
	able(groups.DNS, a.dns)
	for _, it := range a.dnsItems {
		able(groups.DNS, it)
	}
	able(ok && !st.Tuning, a.dnsEnabled)
	able(ok, a.enabled, a.autoUpdate, a.startup)
}

var (
	user32          = windows.NewLazySystemDLL("user32.dll")
	procMessageBoxW = user32.NewProc("MessageBoxW")
)

func msgBox(text string) {
	const mbIconInformation, mbSetForeground, mbTopmost = 0x40, 0x10000, 0x40000
	tp, _ := windows.UTF16PtrFromString(text)
	cp, _ := windows.UTF16PtrFromString(brand.Name)
	procMessageBoxW.Call(0, uintptr(unsafe.Pointer(tp)), uintptr(unsafe.Pointer(cp)), mbIconInformation|mbSetForeground|mbTopmost)
}
