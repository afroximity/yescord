package winsvc

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"

	"github.com/afroximity/yescord/internal/brand"
	"github.com/afroximity/yescord/internal/core"
	"github.com/afroximity/yescord/internal/dnsproxy"
	"github.com/afroximity/yescord/internal/engine"
	"github.com/afroximity/yescord/internal/ipc"
	"github.com/afroximity/yescord/internal/update"
	"github.com/afroximity/yescord/internal/version"
)

// Run is the service entry point (<exe> service), started by the SCM.
func Run() error {
	return svc.Run(brand.Service(), handler{})
}

type handler struct{}

func (handler) Execute(_ []string, r <-chan svc.ChangeRequest, s chan<- svc.Status) (bool, uint32) {
	s <- svc.Status{State: svc.StartPending}
	data := DataDir()
	_ = os.MkdirAll(data, 0o755)
	logger := openLog(filepath.Join(data, brand.Slug()+".log"))
	logger.Printf("service %s starting", version.Version)
	CleanupOldExe()

	dns := &dnsproxy.Manager{Dir: filepath.Join(InstallDir(), "dnscrypt"), DataDir: data}
	if err := dns.Recover(); err != nil {
		// Never a reason to stay down: the tray must remain usable.
		logger.Printf("DNS recovery: %v", err)
	}
	c := core.New(core.Options{
		DNS:        dns,
		SetStartup: SetStartup,
		InstallDir: InstallDir(),
		DataDir:    data,
		Engine:     &engine.Proc{Dir: filepath.Join(InstallDir(), "engine"), LogPath: filepath.Join(data, "engine.log")},
		Updater:    updater{src: update.GitHub(), dir: filepath.Join(data, "updates"), logf: logger.Printf},
		Logf:       logger.Printf,
	})
	ln, err := ipc.Listen()
	if err != nil {
		logger.Printf("pipe: %v", err)
		return true, 1
	}
	go ipc.Serve(ln, c.Handle)
	c.Start()

	s <- svc.Status{State: svc.Running, Accepts: svc.AcceptStop | svc.AcceptShutdown}
	for req := range r {
		switch req.Cmd {
		case svc.Interrogate:
			s <- req.CurrentStatus
		case svc.Stop, svc.Shutdown:
			s <- svc.Status{State: svc.StopPending, WaitHint: 60000}
			ln.Close()
			c.Shutdown()
			logger.Printf("service stopped")
			return false, 0
		}
	}
	return false, 0
}

// openLog appends to the log, starting over once it passes 1 MB.
func openLog(path string) *log.Logger {
	if fi, err := os.Stat(path); err == nil && fi.Size() > 1<<20 {
		_ = os.Remove(path + ".old")
		_ = os.Rename(path, path+".old")
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return log.New(os.Stderr, "", log.LstdFlags)
	}
	return log.New(f, "", log.LstdFlags)
}

// CleanupOldExe removes executables an update renamed out of the way.
func CleanupOldExe() {
	old, _ := filepath.Glob(filepath.Join(InstallDir(), brand.Exe()+".old*"))
	for _, f := range old {
		_ = os.Remove(f) // fails while an old tray still runs from it; retried next start
	}
}

// updater implements core.Updater.
type updater struct {
	src  update.Source
	dir  string
	logf func(string, ...any)
}

func (u updater) Check(ctx context.Context, current string) (*update.Manifest, error) {
	return u.src.Check(ctx, current)
}

// Install downloads the verified installer and runs it silently. The
// installer stops this service, replaces the files and starts it again.
func (u updater) Install(ctx context.Context, m update.Manifest) error {
	_ = os.RemoveAll(u.dir)
	path, err := u.src.Download(ctx, m, u.dir)
	if err != nil {
		return err
	}
	u.logf("update %s verified, running %s", m.Version, path)
	cmd := exec.Command(path, "/S")
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NEW_PROCESS_GROUP | windows.CREATE_NO_WINDOW}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("installer: %w", err)
	}
	return cmd.Process.Release()
}
