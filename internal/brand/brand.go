// Package brand holds the product's name and the identifiers derived from it.
// Everything comes from brand.env, so a rename is a one-file change.
package brand

import (
	_ "embed"
	"strings"
)

//go:embed brand.env
var env string

var (
	Name      string // display name
	ID        string // technical identity, fixed after the first release
	Publisher string
	Repo      string // owner/name on GitHub
)

func init() {
	for _, line := range strings.Split(env, "\n") {
		k, v, ok := strings.Cut(strings.TrimSpace(line), "=")
		if !ok || strings.HasPrefix(k, "#") {
			continue
		}
		switch k {
		case "NAME":
			Name = v
		case "ID":
			ID = v
		case "PUBLISHER":
			Publisher = v
		case "REPO":
			Repo = v
		}
	}
	if Name == "" || ID == "" || Publisher == "" || Repo == "" {
		panic("brand.env: NAME, ID, PUBLISHER and REPO are all required")
	}
}

// Slug is the lower-case ID used in file names.
func Slug() string { return strings.ToLower(ID) }

// Exe is the program's file name.
func Exe() string { return Slug() + ".exe" }

// Service is the Windows service name.
func Service() string { return ID + "Svc" }

// Pipe is the service's named pipe.
func Pipe() string { return `\\.\pipe\` + ID + "Svc" }

// TrayMutex keeps the tray to one instance per session.
func TrayMutex() string { return `Local\` + ID + "Tray" }

// RegKey is the per-user settings key under HKCU.
func RegKey() string { return `Software\` + ID }
