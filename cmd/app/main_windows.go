// The exe is the whole program: tray icon, service and setup helper.
//
//	<exe>                       tray icon (default)
//	<exe> service         run as the Windows service (started by the SCM)
//	<exe> install         create/update and start the service   (admin)
//	<exe> stop            stop the service, engine and driver   (admin)
//	<exe> migrate         remove Yescord 1.x/2.x                (admin)
//	<exe> uninstall [--purge]                                   (admin)
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/afroximity/yescord/internal/brand"
	"github.com/afroximity/yescord/internal/tray"
	"github.com/afroximity/yescord/internal/version"
	"github.com/afroximity/yescord/internal/winsvc"
)

func main() {
	cmd := "tray"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	has := func(flag string) bool {
		if len(os.Args) < 3 {
			return false
		}
		for _, a := range os.Args[2:] {
			if a == flag {
				return true
			}
		}
		return false
	}
	var err error
	switch cmd {
	case "tray":
		tray.Run(has("--respawned"))
	case "service":
		err = winsvc.Run()
	case "install":
		err = winsvc.Install()
	case "stop":
		err = winsvc.Stop()
	case "migrate":
		winsvc.Migrate()
	case "uninstall":
		err = winsvc.Uninstall(has("--purge"))
	default:
		err = fmt.Errorf("unknown command %q", cmd)
	}
	if err != nil {
		// Built as a GUI program, so there is no console: leave a trace for
		// the installer and exit non-zero.
		if f, e := os.OpenFile(filepath.Join(os.TempDir(), brand.Slug()+"-setup.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644); e == nil {
			fmt.Fprintf(f, "%s %s %s: %v\n", time.Now().Format(time.RFC3339), version.Version, cmd, err)
			f.Close()
		}
		os.Exit(1)
	}
}
