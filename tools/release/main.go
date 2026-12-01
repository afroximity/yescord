// release is the maintainer tool for signed updates.
//
//	go run ./tools/release keygen -key ~/.config/yescord/release.key
//	go run ./tools/release sign -key ~/.config/yescord/release.key -installer dist/yescord-setup-3.0.0.exe -version 3.0.0
package main

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/afroximity/yescord/internal/update"
)

func main() {
	if len(os.Args) < 2 {
		die("usage: release keygen|sign [flags]")
	}
	switch os.Args[1] {
	case "keygen":
		keygen(os.Args[2:])
	case "sign":
		sign(os.Args[2:])
	default:
		die("unknown command " + os.Args[1])
	}
}

func keygen(args []string) {
	fs := flag.NewFlagSet("keygen", flag.ExitOnError)
	key := fs.String("key", "", "private key file to create")
	pubgo := fs.String("pubgo", "internal/update/pubkey.go", "Go file to write the public key to")
	fs.Parse(args)
	if *key == "" {
		die("-key is required")
	}
	if _, err := os.Stat(*key); err == nil {
		die(*key + " already exists; refusing to overwrite a signing key")
	}
	pub, priv, err := ed25519.GenerateKey(nil)
	check(err)
	check(os.MkdirAll(filepath.Dir(*key), 0o700))
	check(os.WriteFile(*key, []byte(base64.StdEncoding.EncodeToString(priv.Seed())+"\n"), 0o600))
	p := base64.StdEncoding.EncodeToString(pub)
	src := fmt.Sprintf(pubTemplate, update.Repo, p)
	check(os.WriteFile(*pubgo, []byte(src), 0o644))
	fmt.Println("private key:", *key)
	fmt.Println("public key: ", p, "->", *pubgo)
}

const pubTemplate = `package update

// Repo is the GitHub repository that hosts releases.
const Repo = %q

// PublicKey verifies update manifests (Ed25519, base64). The private half
// never leaves the maintainer's machine.
const PublicKey = %q
`

func sign(args []string) {
	fs := flag.NewFlagSet("sign", flag.ExitOnError)
	key := fs.String("key", "", "private key file")
	inst := fs.String("installer", "", "installer .exe")
	ver := fs.String("version", "", "version, e.g. 3.0.0")
	out := fs.String("out", "", "manifest path (default: latest.json next to the installer)")
	tr := fs.String("notes-tr", "", "release notes (Turkish)")
	en := fs.String("notes-en", "", "release notes (English)")
	fs.Parse(args)
	if *key == "" || *inst == "" || *ver == "" {
		die("-key, -installer and -version are required")
	}
	raw, err := os.ReadFile(*key)
	check(err)
	seed, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(raw)))
	if err != nil || len(seed) != ed25519.SeedSize {
		die("bad key file")
	}
	priv := ed25519.NewKeyFromSeed(seed)
	b, err := os.ReadFile(*inst)
	check(err)
	sum := sha256.Sum256(b)
	src := update.GitHub()
	m := update.Manifest{
		Version: strings.TrimPrefix(*ver, "v"),
		URL:     src.AssetPrefix + "v" + strings.TrimPrefix(*ver, "v") + "/" + filepath.Base(*inst),
		SHA256:  hex.EncodeToString(sum[:]),
		Size:    int64(len(b)),
		Notes:   map[string]string{},
	}
	if *tr != "" {
		m.Notes["tr"] = *tr
	}
	if *en != "" {
		m.Notes["en"] = *en
	}
	m.Sign(priv)
	// The key on disk must be the one this build trusts, or no client would accept the release.
	if err := src.Verify(m); err != nil {
		die("signed manifest does not verify against internal/update/pubkey.go: " + err.Error())
	}
	if *out == "" {
		*out = filepath.Join(filepath.Dir(*inst), "latest.json")
	}
	j, _ := json.MarshalIndent(m, "", "  ")
	check(os.WriteFile(*out, append(j, '\n'), 0o644))
	fmt.Println("wrote", *out)
	fmt.Println("upload to release tag v"+m.Version+":", filepath.Base(*inst), "+ latest.json")
}

func check(err error) {
	if err != nil {
		die(err.Error())
	}
}

func die(s string) {
	fmt.Fprintln(os.Stderr, s)
	os.Exit(1)
}
