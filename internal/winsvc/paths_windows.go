// Package winsvc is everything that touches the Windows service manager:
// the service entry point and install / uninstall / migration.
package winsvc

import (
	"os"
	"path/filepath"

	"github.com/afroximity/yescord/internal/brand"
)

const Description = "DPI bypass (GoodbyeDPI) managed from the tray icon."

// InstallDir is the directory of the running executable.
func InstallDir() string {
	exe, err := os.Executable()
	if err != nil {
		return "."
	}
	return filepath.Dir(exe)
}

// DataDir is %ProgramData%\<ID>.
func DataDir() string {
	pd := os.Getenv("ProgramData")
	if pd == "" {
		pd = `C:\ProgramData`
	}
	return filepath.Join(pd, brand.ID)
}
