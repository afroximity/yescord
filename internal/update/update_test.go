package update

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

type world struct {
	src      Source
	priv     ed25519.PrivateKey
	manifest *Manifest
	body     []byte
}

func setup(t *testing.T) *world {
	pub, priv, _ := ed25519.GenerateKey(nil)
	w := &world{priv: priv, body: []byte("MZ fake installer payload")}
	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	mux.HandleFunc("/latest.json", func(rw http.ResponseWriter, _ *http.Request) {
		if w.manifest == nil {
			http.NotFound(rw, nil)
			return
		}
		json.NewEncoder(rw).Encode(w.manifest)
	})
	mux.HandleFunc("/dl/setup.exe", func(rw http.ResponseWriter, _ *http.Request) { rw.Write(w.body) })
	w.src = Source{ManifestURL: srv.URL + "/latest.json", AssetPrefix: srv.URL + "/dl/", PublicKey: base64.StdEncoding.EncodeToString(pub), Client: srv.Client()}
	sum := sha256.Sum256(w.body)
	w.manifest = &Manifest{Version: "3.1.0", URL: srv.URL + "/dl/setup.exe", SHA256: hex.EncodeToString(sum[:]), Size: int64(len(w.body))}
	w.manifest.Sign(priv)
	return w
}

func TestHappyPath(t *testing.T) {
	w := setup(t)
	m, err := w.src.Check(context.Background(), "3.0.0")
	if err != nil || m == nil || m.Version != "3.1.0" {
		t.Fatalf("m=%v err=%v", m, err)
	}
	p, err := w.src.Download(context.Background(), *m, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(p); string(b) != string(w.body) {
		t.Fatal("content differs")
	}
}

func TestNotNewerIsIgnored(t *testing.T) {
	w := setup(t)
	for _, cur := range []string{"3.1.0", "3.2.0", "4.0.0"} {
		if m, err := w.src.Check(context.Background(), cur); m != nil || err != nil {
			t.Fatalf("cur=%s m=%v err=%v", cur, m, err)
		}
	}
	w.manifest = nil
	if m, err := w.src.Check(context.Background(), "3.0.0"); m != nil || err != nil {
		t.Fatalf("404 should be a quiet no-update, m=%v err=%v", m, err)
	}
}

func TestTamperingIsRejected(t *testing.T) {
	ctx := context.Background()
	cases := map[string]func(w *world){
		"version bumped after signing": func(w *world) { w.manifest.Version = "9.9.9" },
		"hash swapped":                 func(w *world) { w.manifest.SHA256 = hex.EncodeToString(make([]byte, 32)) },
		"size changed":                 func(w *world) { w.manifest.Size++ },
		"url swapped":                  func(w *world) { w.manifest.URL += "?x" },
		"signed by another key": func(w *world) {
			_, other, _ := ed25519.GenerateKey(nil)
			w.manifest.Sign(other)
		},
		"url outside repo, validly signed": func(w *world) {
			w.manifest.URL = "https://evil.example/setup.exe"
			w.manifest.Sign(w.priv)
		},
		"no signature": func(w *world) { w.manifest.Sig = "" },
	}
	for name, mut := range cases {
		w := setup(t)
		mut(w)
		if m, err := w.src.Check(ctx, "3.0.0"); err == nil || m != nil {
			t.Errorf("%s: accepted", name)
		}
	}
	// Valid manifest, but the server hands out different bytes.
	w := setup(t)
	m, _ := w.src.Check(ctx, "3.0.0")
	w.body = []byte("MZ evil installer payload!")
	dir := t.TempDir()
	if _, err := w.src.Download(ctx, *m, dir); err == nil {
		t.Error("modified installer accepted")
	}
	w.body = append(w.body, 'x')
	if _, err := w.src.Download(ctx, *m, dir); err == nil {
		t.Error("longer installer accepted")
	}
	if ents, _ := os.ReadDir(dir); len(ents) != 0 {
		t.Errorf("rejected download left files behind: %v", ents)
	}
	// A build without a key must refuse everything.
	w = setup(t)
	w.src.PublicKey = ""
	if _, err := w.src.Check(ctx, "3.0.0"); err == nil {
		t.Error("keyless build accepted an update")
	}
}
