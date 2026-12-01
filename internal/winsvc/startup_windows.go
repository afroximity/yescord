package winsvc

import (
	"errors"
	"path/filepath"
	"syscall"

	"github.com/afroximity/yescord/internal/brand"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"golang.org/x/sys/windows/svc/mgr"
)

// SetStartup updates both the service boot policy and the tray login entry.
// Only the elevated installer or SYSTEM service calls this function.
func SetStartup(on bool) error {
	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer m.Disconnect()
	s, err := m.OpenService(brand.Service())
	if err != nil {
		return err
	}
	defer s.Close()
	previous, err := s.Config()
	if err != nil {
		return err
	}
	next := previous
	next.StartType = mgr.StartManual
	if on {
		next.StartType = mgr.StartAutomatic
	}
	key, _, err := registry.CreateKey(registry.LOCAL_MACHINE, `Software\Microsoft\Windows\CurrentVersion\Run`, registry.SET_VALUE|registry.WOW64_64KEY)
	if err != nil {
		return err
	}
	defer key.Close()
	if err = s.UpdateConfig(next); err != nil {
		return err
	}
	if on {
		err = key.SetStringValue(brand.ID, syscall.EscapeArg(filepath.Join(InstallDir(), brand.Exe()))+" tray")
	} else {
		err = key.DeleteValue(brand.ID)
		if errors.Is(err, windows.ERROR_FILE_NOT_FOUND) {
			err = nil
		}
	}
	if err != nil {
		return errors.Join(err, s.UpdateConfig(previous))
	}
	return nil
}
