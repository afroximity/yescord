package dnsproxy

import (
	"context"
	_ "embed"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"github.com/afroximity/yescord/internal/engine"
	"golang.org/x/sys/windows"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"syscall"
	"time"
	"unicode/utf16"
)

//go:embed adapters.ps1
var adapterScript string

// Manager owns an independent child and a durable adapter-DNS rollback journal.
type Manager struct {
	Dir, DataDir string
	mu           sync.Mutex
	proc         *engine.Proc
	id           string
	refreshed    time.Time
}

func powershell(script string) ([]byte, error) {
	u := utf16.Encode([]rune(script))
	b := make([]byte, len(u)*2)
	for i, v := range u {
		binary.LittleEndian.PutUint16(b[i*2:], v)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	exe := filepath.Join(os.Getenv("WINDIR"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
	c := exec.CommandContext(ctx, exe, "-NoLogo", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-EncodedCommand", base64.StdEncoding.EncodeToString(b))
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	b, err := c.CombinedOutput()
	if err != nil {
		return b, fmt.Errorf("adapter DNS: %w: %s", err, b)
	}
	return b, nil
}
func (m *Manager) adapters(action string) error {
	path := base64.StdEncoding.EncodeToString([]byte(filepath.Join(m.DataDir, "dns-backup.json")))
	_, err := powershell("$Journal=[Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('" + path + "')); $Action='" + action + "';\n" + adapterScript)
	return err
}
func (m *Manager) Recover() error { m.mu.Lock(); defer m.mu.Unlock(); return m.adapters("restore") }

// Purge is Recover for uninstall: it also clears adapters left on the local
// resolver when no journal exists.
func (m *Manager) Purge() error { m.mu.Lock(); defer m.mu.Unlock(); return m.adapters("purge") }
func (m *Manager) Running() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.id != "" && m.proc != nil && m.proc.Running()
}
func (m *Manager) Set(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.id == id && m.proc != nil && m.proc.Running() {
		if time.Since(m.refreshed) > 30*time.Second {
			if err := m.adapters("refresh"); err != nil {
				return err
			}
			m.refreshed = time.Now()
		}
		return nil
	}
	if err := m.stopLocked(); err != nil {
		return err
	}
	text, err := Config(id)
	if err != nil {
		return err
	}
	path := filepath.Join(m.DataDir, "dnscrypt-proxy.toml")
	if err = os.WriteFile(path, []byte(text), 0600); err != nil {
		return err
	}
	p := &engine.Proc{Dir: m.Dir, Binary: "dnscrypt-proxy.exe", NoDriver: true, LogPath: filepath.Join(m.DataDir, "dnscrypt.log")}
	if err = p.Start([]string{"-config", path}); err != nil {
		_ = p.Stop()
		return err
	}
	m.proc = p
	// Verify a real encrypted answer BEFORE changing adapters.
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	resolver := &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, "127.0.0.1:53")
	}}
	var last error
	for ctx.Err() == nil {
		var ips []string
		ips, last = resolver.LookupHost(ctx, "example.com")
		if last == nil && len(ips) > 0 {
			break
		}
		time.Sleep(250 * time.Millisecond)
	}
	if last != nil || ctx.Err() != nil {
		_ = p.Stop()
		m.proc = nil
		return fmt.Errorf("encrypted DNS readiness: %v", last)
	}
	if err = m.adapters("enable"); err != nil {
		restore := m.adapters("restore")
		if restore == nil {
			_ = p.Stop()
			m.proc = nil
		}
		return errors.Join(err, restore)
	}
	m.refreshed = time.Now()
	m.id = id
	return nil
}
func (m *Manager) stopLocked() error {
	// On failed restoration keep both listener and journal, never strand DNS.
	if err := m.adapters("restore"); err != nil {
		return err
	}
	if m.proc != nil {
		if err := m.proc.Stop(); err != nil {
			return err
		}
		m.proc = nil
	}
	m.id = ""
	return nil
}
func (m *Manager) Stop() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.proc == nil && m.id == "" {
		if _, err := os.Stat(filepath.Join(m.DataDir, "dns-backup.json")); os.IsNotExist(err) {
			return nil
		}
	}
	return m.stopLocked()
}
