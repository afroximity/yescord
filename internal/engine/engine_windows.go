// Package engine runs GoodbyeDPI as a child of the service and cleans up the
// WinDivert kernel driver when it stops, so that turning Yescord off never
// needs a reboot.
package engine

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

// Exe is the engine binary inside Dir (official GoodbyeDPI build).
const Exe = "goodbyedpi.exe"

// Proc implements core.Engine.
type Proc struct {
	Dir      string // contains goodbyedpi.exe, WinDivert.dll, WinDivert64.sys
	LogPath  string
	Binary   string
	NoDriver bool // DNS child must never unload the DPI driver

	mu   sync.Mutex
	cmd  *exec.Cmd
	done chan struct{}
	job  windows.Handle
}

func (p *Proc) alive() bool {
	if p.cmd == nil {
		return false
	}
	select {
	case <-p.done:
		return false
	default:
		return true
	}
}

func (p *Proc) Running() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.alive()
}

// Start launches GoodbyeDPI and waits briefly to catch an immediate exit
// (bad arguments, driver blocked by antivirus, ...).
func (p *Proc) Start(args []string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.alive() {
		return errors.New("engine already running")
	}
	binary := p.Binary
	if binary == "" {
		binary = Exe
	}
	cmd := exec.Command(filepath.Join(p.Dir, binary), args...)
	cmd.Dir = p.Dir
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	if p.LogPath != "" {
		if f, err := os.OpenFile(p.LogPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644); err == nil {
			cmd.Stdout, cmd.Stderr = f, f
			defer f.Close()
		}
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	p.assignJob(cmd.Process.Pid)
	done := make(chan struct{})
	go func() { _ = cmd.Wait(); close(done) }()
	p.cmd, p.done = cmd, done
	select {
	case <-done:
		return fmt.Errorf("%s exited right away: %v", binary, cmd.ProcessState)
	case <-time.After(1200 * time.Millisecond):
		return nil
	}
}

// Stop kills the engine and unloads the driver.
func (p *Proc) Stop() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	was := p.cmd != nil
	if p.alive() {
		_ = p.cmd.Process.Kill()
		select {
		case <-p.done:
		case <-time.After(5 * time.Second):
			return errors.New("engine did not exit")
		}
	}
	p.cmd = nil
	if was && !p.NoDriver {
		StopDriver()
	}
	return nil
}

// assignJob ties the engine's lifetime to the service: if the service dies
// for any reason, Windows kills GoodbyeDPI with it instead of leaving an
// orphan mangling packets.
func (p *Proc) assignJob(pid int) {
	if p.job == 0 {
		job, err := windows.CreateJobObject(nil, nil)
		if err != nil {
			return
		}
		info := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{
			BasicLimitInformation: windows.JOBOBJECT_BASIC_LIMIT_INFORMATION{LimitFlags: windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE},
		}
		if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil {
			windows.CloseHandle(job)
			return
		}
		p.job = job
	}
	h, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(pid))
	if err != nil {
		return
	}
	defer windows.CloseHandle(h)
	_ = windows.AssignProcessToJobObject(p.job, h)
}

// StopDriver stops and removes the WinDivert driver services. WinDivert
// normally unloads itself once its last handle closes; this makes sure of it.
// Errors are ignored: the service not existing is the normal case.
func StopDriver() {
	m, err := mgr.Connect()
	if err != nil {
		return
	}
	defer m.Disconnect()
	for _, name := range []string{"WinDivert", "WinDivert14"} {
		StopAndDelete(m, name, 5*time.Second)
	}
}

// StopAndDelete stops a service, waits for it and deletes it. It reports
// whether the service existed.
func StopAndDelete(m *mgr.Mgr, name string, wait time.Duration) bool {
	s, err := m.OpenService(name)
	if err != nil {
		return false
	}
	defer s.Close()
	WaitStopped(s, wait)
	_ = s.Delete()
	return true
}

// WaitStopped asks a service to stop and waits until it has.
func WaitStopped(s *mgr.Service, wait time.Duration) bool {
	st, err := s.Query()
	if err == nil && st.State != svc.Stopped {
		_, _ = s.Control(svc.Stop)
	}
	deadline := time.Now().Add(wait)
	for {
		st, err = s.Query()
		if err != nil || st.State == svc.Stopped {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(200 * time.Millisecond)
	}
}
