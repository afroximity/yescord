package winsvc

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc/mgr"

	"github.com/afroximity/yescord/internal/brand"
	"github.com/afroximity/yescord/internal/config"
	"github.com/afroximity/yescord/internal/dnsproxy"
	"github.com/afroximity/yescord/internal/engine"
)

// svcSDDL is the default service ACL plus one right: interactive users may
// start the service (RP). Changing or stopping it still needs an admin.
const svcSDDL = "D:(A;;CCLCSWRPWPDTLOCRRC;;;SY)(A;;CCDCLCSWRPWPDTLOCRSDRCWDWO;;;BA)(A;;CCLCSWRPLOCRRC;;;IU)(A;;CCLCSWLOCRRC;;;SU)"

// dataSDDL: SYSTEM and Administrators own the data directory, users read.
// The service runs installers and GoodbyeDPI arguments from here, so users
// must not be able to plant or edit files.
const dataSDDL = "D:PAI(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)(A;OICI;0x1200a9;;;BU)"

// listSDDL: the user host list is the one file users may edit.
const listSDDL = "D:PAI(A;;FA;;;SY)(A;;FA;;;BA)(A;;0x1301bf;;;BU)"

const userListHeader = "# Kendi alan adlarınız / your own domains (one per line)\r\n# Kapsam > Yalnızca liste seçiliyken kullanılır. Used when Scope > List only is selected.\r\n"

// Install creates or updates the service and starts it. Idempotent.
func Install() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if err := prepareData(); err != nil {
		return fmt.Errorf("data dir: %w", err)
	}
	m, err := mgr.Connect()
	if err != nil {
		return fmt.Errorf("service manager (run as administrator): %w", err)
	}
	defer m.Disconnect()

	saved := config.Load(filepath.Join(DataDir(), "config.json"))
	startType := uint32(mgr.StartManual)
	if saved.StartAtLogin {
		startType = mgr.StartAutomatic
	}
	cfg := mgr.Config{
		ServiceType:  windows.SERVICE_WIN32_OWN_PROCESS,
		StartType:    startType,
		ErrorControl: mgr.ErrorNormal,
		DisplayName:  brand.Name,
		Description:  Description,
	}
	s, err := m.OpenService(brand.Service())
	if err == nil {
		engine.WaitStopped(s, 20*time.Second)
		cur, cerr := s.Config()
		if cerr != nil {
			s.Close()
			return cerr
		}
		cur.BinaryPathName = syscall.EscapeArg(exe) + " service"
		cur.StartType, cur.DisplayName, cur.Description = cfg.StartType, cfg.DisplayName, cfg.Description
		if err := s.UpdateConfig(cur); err != nil {
			s.Close()
			return err
		}
	} else {
		s, err = m.CreateService(brand.Service(), exe, cfg, "service")
		if err != nil {
			return fmt.Errorf("create service: %w", err)
		}
	}
	defer s.Close()
	// Restart on crash: after 5 s, 5 s, then 60 s; counter resets daily.
	_ = s.SetRecoveryActions([]mgr.RecoveryAction{
		{Type: mgr.ServiceRestart, Delay: 5 * time.Second},
		{Type: mgr.ServiceRestart, Delay: 5 * time.Second},
		{Type: mgr.ServiceRestart, Delay: 60 * time.Second},
	}, 86400)
	if err := setServiceACL(s); err != nil {
		return fmt.Errorf("service acl: %w", err)
	}
	if err := SetStartup(saved.StartAtLogin); err != nil {
		return fmt.Errorf("startup setting: %w", err)
	}
	if err := s.Start(); err != nil && !errors.Is(err, windows.ERROR_SERVICE_ALREADY_RUNNING) {
		return fmt.Errorf("start service: %w", err)
	}
	return nil
}

func setServiceACL(s *mgr.Service) error {
	sd, err := windows.SecurityDescriptorFromString(svcSDDL)
	if err != nil {
		return err
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		return err
	}
	return windows.SetSecurityInfo(s.Handle, windows.SE_SERVICE, windows.DACL_SECURITY_INFORMATION, nil, nil, dacl, nil)
}

func setFileACL(path, sddl string) error {
	sd, err := windows.SecurityDescriptorFromString(sddl)
	if err != nil {
		return err
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		return err
	}
	return windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, dacl, nil)
}

func prepareData() error {
	dir := DataDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := setFileACL(dir, dataSDDL); err != nil {
		return err
	}
	list := filepath.Join(dir, "userlist.txt")
	if _, err := os.Stat(list); err != nil {
		if err := os.WriteFile(list, []byte(userListHeader), 0o644); err != nil {
			return err
		}
	}
	return setFileACL(list, listSDDL)
}

// Stop stops the service (engine and driver included) and waits for it.
func Stop() error {
	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer m.Disconnect()
	s, err := m.OpenService(brand.Service())
	if err != nil {
		return nil // not installed
	}
	defer s.Close()
	if !engine.WaitStopped(s, 65*time.Second) {
		return errors.New("service did not stop")
	}
	engine.StopDriver()
	// DNS state never blocks an upgrade; the new service recovers again.
	if err := (&dnsproxy.Manager{DataDir: DataDir()}).Recover(); err != nil {
		setupLog("stop: " + err.Error())
	}
	return nil
}

// setupLog leaves a trace next to the service log for steps that must not fail.
func setupLog(msg string) {
	f, err := os.OpenFile(filepath.Join(DataDir(), brand.Slug()+".log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s setup %s\n", time.Now().Format("2006/01/02 15:04:05"), msg)
}

// Uninstall stops and deletes the service. purge also removes the data dir.
func Uninstall(purge bool) error {
	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer m.Disconnect()
	if s, e := m.OpenService(brand.Service()); e == nil {
		if !engine.WaitStopped(s, 65*time.Second) {
			setupLog("uninstall: service did not stop in time")
		}
		s.Close()
	}
	// Removal always completes. DNS is put back as far as possible first.
	if err := (&dnsproxy.Manager{DataDir: DataDir()}).Purge(); err != nil {
		setupLog("uninstall: " + err.Error())
	}
	engine.StopAndDelete(m, brand.Service(), 5*time.Second)
	engine.StopDriver()
	if purge {
		_ = os.RemoveAll(DataDir())
	}
	return nil
}

// StartUnprivileged starts the service from the tray. Works without elevation
// because Install grants interactive users the start right.
func StartUnprivileged() error {
	scm, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if err != nil {
		return err
	}
	defer windows.CloseServiceHandle(scm)
	name, _ := windows.UTF16PtrFromString(brand.Service())
	h, err := windows.OpenService(scm, name, windows.SERVICE_START|windows.SERVICE_QUERY_STATUS)
	if err != nil {
		return err
	}
	defer windows.CloseServiceHandle(h)
	if err := windows.StartService(h, 0, nil); err != nil && !errors.Is(err, windows.ERROR_SERVICE_ALREADY_RUNNING) {
		return err
	}
	return nil
}

// ---- migration from Yescord 1.x / 2.x ----

// legacyUpgradeCode is the MSI UpgradeCode of every Advanced Installer build
// of "afroximity's Yescord" (1.0 - 2.4).
const legacyUpgradeCode = "{DFC650CB-384A-4CAF-BD39-4D89FB9C1CD8}"

// Migrate removes earlier Yescord generations: the Python tray, the
// GoodbyeDPI-as-a-service entries ("Yescord", "yescord", "yescord.exe") and
// the old MSI package. Safe to run when nothing is there.
func Migrate() {
	run("taskkill.exe", "/F", "/IM", "yctray.exe")
	m, err := mgr.Connect()
	if err != nil {
		return
	}
	defer m.Disconnect()
	stopLegacy := func() {
		for _, name := range []string{"Yescord", "yescord.exe"} { // service names are case-insensitive
			if s, err := m.OpenService(name); err == nil {
				if isLegacy(s) {
					engine.WaitStopped(s, 15*time.Second)
					_ = s.Delete()
				}
				s.Close()
			}
		}
	}
	stopLegacy()
	engine.StopDriver()
	for _, code := range relatedProducts(legacyUpgradeCode) {
		run("msiexec.exe", "/x", code, "/qn", "/norestart")
	}
	stopLegacy()
}

// isLegacy guards against deleting a service that only shares the name: the
// old ones ran yescord.exe / goodbyedpi arguments directly, never "service".
func isLegacy(s *mgr.Service) bool {
	c, err := s.Config()
	if err != nil {
		return false
	}
	args, err := windows.DecomposeCommandLine(c.BinaryPathName)
	if err != nil || len(args) == 0 {
		return false
	}
	return filepath.Base(args[0]) == "yescord.exe" && (len(args) < 2 || args[1] != "service")
}

func run(name string, args ...string) {
	cmd := exec.Command(name, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	_ = cmd.Run()
}

var (
	msi                         = windows.NewLazySystemDLL("msi.dll")
	procMsiEnumRelatedProductsW = msi.NewProc("MsiEnumRelatedProductsW")
)

// relatedProducts lists installed MSI product codes for an upgrade code.
func relatedProducts(upgradeCode string) []string {
	uc, _ := windows.UTF16PtrFromString(upgradeCode)
	var out []string
	for i := uintptr(0); i < 16; i++ {
		buf := make([]uint16, 39)
		r, _, _ := procMsiEnumRelatedProductsW.Call(uintptr(unsafe.Pointer(uc)), 0, i, uintptr(unsafe.Pointer(&buf[0])))
		if r != 0 { // ERROR_NO_MORE_ITEMS or failure
			break
		}
		out = append(out, windows.UTF16ToString(buf))
	}
	return out
}
