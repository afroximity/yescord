// Package update implements signed over-the-air updates from GitHub Releases.
//
// A release carries the installer and latest.json. latest.json names the
// installer, its SHA-256 and size, and an Ed25519 signature over those fields.
// The service only runs an installer whose manifest signature verifies against
// the public key compiled into the binary and whose bytes match the manifest.
package update

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/afroximity/yescord/internal/brand"
	"github.com/afroximity/yescord/internal/version"
)

// Source says where updates come from and who signs them.
type Source struct {
	ManifestURL string
	AssetPrefix string // the installer URL must start with this
	PublicKey   string // base64 Ed25519 public key
	Client      *http.Client
}

// GitHub is the production source.
func GitHub() Source {
	return Source{
		ManifestURL: "https://github.com/" + brand.Repo + "/releases/latest/download/latest.json",
		AssetPrefix: "https://github.com/" + brand.Repo + "/releases/download/",
		PublicKey:   PublicKey,
		Client:      &http.Client{Timeout: 10 * time.Minute},
	}
}

type Manifest struct {
	Version string            `json:"version"`
	URL     string            `json:"url"`
	SHA256  string            `json:"sha256"`
	Size    int64             `json:"size"`
	Notes   map[string]string `json:"notes,omitempty"`
	Sig     string            `json:"sig"`
}

const (
	maxManifest  = 64 << 10
	maxInstaller = 100 << 20
)

var versionRe = regexp.MustCompile(`^\d+\.\d+\.\d+$`)

// SignedBytes is the exact message the signature covers.
func (m Manifest) SignedBytes() []byte {
	return []byte("yescord-update-v1\n" + m.Version + "\n" + m.URL + "\n" + strings.ToLower(m.SHA256) + "\n" + strconv.FormatInt(m.Size, 10))
}

// Sign fills m.Sig.
func (m *Manifest) Sign(priv ed25519.PrivateKey) {
	m.Sig = base64.StdEncoding.EncodeToString(ed25519.Sign(priv, m.SignedBytes()))
}

// Verify checks shape, origin and signature.
func (s Source) Verify(m Manifest) error {
	if !versionRe.MatchString(m.Version) {
		return errors.New("manifest: bad version")
	}
	if !strings.HasPrefix(m.URL, s.AssetPrefix) || strings.ContainsAny(m.URL, " \t\r\n") {
		return errors.New("manifest: installer url outside the release repository")
	}
	if b, err := hex.DecodeString(m.SHA256); err != nil || len(b) != sha256.Size {
		return errors.New("manifest: bad sha256")
	}
	if m.Size <= 0 || m.Size > maxInstaller {
		return errors.New("manifest: bad size")
	}
	pub, err := base64.StdEncoding.DecodeString(s.PublicKey)
	if err != nil || len(pub) != ed25519.PublicKeySize {
		return errors.New("update: no valid public key in this build")
	}
	sig, err := base64.StdEncoding.DecodeString(m.Sig)
	if err != nil || len(sig) != ed25519.SignatureSize {
		return errors.New("manifest: bad signature encoding")
	}
	if !ed25519.Verify(ed25519.PublicKey(pub), m.SignedBytes(), sig) {
		return errors.New("manifest: signature does not verify")
	}
	return nil
}

// Check fetches the manifest. It returns nil when current is up to date.
// A verified manifest for an older or equal version is ignored, so a replayed
// old release can never downgrade an installation.
func (s Source) Check(ctx context.Context, current string) (*Manifest, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.ManifestURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", brand.ID+"/"+version.Version)
	resp, err := s.Client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, nil // no release published yet
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("manifest: http %d", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxManifest+1))
	if err != nil {
		return nil, err
	}
	if len(b) > maxManifest {
		return nil, errors.New("manifest: too large")
	}
	var m Manifest
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, fmt.Errorf("manifest: %w", err)
	}
	if err := s.Verify(m); err != nil {
		return nil, err
	}
	if version.Compare(m.Version, current) <= 0 {
		return nil, nil
	}
	return &m, nil
}

// Download fetches the installer into dir and returns its path once size and
// SHA-256 match the (already verified) manifest.
func (s Source) Download(ctx context.Context, m Manifest, dir string) (string, error) {
	if err := s.Verify(m); err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, m.URL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", brand.ID+"/"+version.Version)
	resp, err := s.Client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("installer: http %d", resp.StatusCode)
	}
	dst := filepath.Join(dir, brand.Slug()+"-setup-"+m.Version+".exe")
	tmp := dst + ".part"
	f, err := os.Create(tmp)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, h), io.LimitReader(resp.Body, m.Size+1))
	cerr := f.Close()
	if err == nil {
		err = cerr
	}
	if err == nil && n != m.Size {
		err = fmt.Errorf("installer: size %d, manifest says %d", n, m.Size)
	}
	if err == nil && !strings.EqualFold(hex.EncodeToString(h.Sum(nil)), m.SHA256) {
		err = errors.New("installer: sha256 mismatch")
	}
	if err != nil {
		os.Remove(tmp)
		return "", err
	}
	os.Remove(dst)
	if err := os.Rename(tmp, dst); err != nil {
		os.Remove(tmp)
		return "", err
	}
	return dst, nil
}
