// Package winsvc is everything that touches the Windows service manager:
// the service entry point and install / uninstall / migration.
package winsvc

import (
	"os"
	"path/filepath"
)

const (
	Name        = "YescordSvc"
	DisplayName = "Yescord Service"
	Description = "DPI bypass (GoodbyeDPI) managed from the Yescord tray icon."
)

// InstallDir is the directory of the running executable.
func InstallDir() string {
	exe, err := os.Executable()
	if err != nil {
		return "."
	}
	return filepath.Dir(exe)
}

// DataDir is %ProgramData%\Yescord.
func DataDir() string {
	pd := os.Getenv("ProgramData")
	if pd == "" {
		pd = `C:\ProgramData`
	}
	return filepath.Join(pd, "Yescord")
}
