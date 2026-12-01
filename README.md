# Yescord

Tray-controlled DPI bypass for Windows (GoodbyeDPI 0.2.3rc3 + WinDivert 2.2.2).
One `yescord.exe`: tray icon (user), Windows service (SYSTEM), setup helper.

## Renaming

The product name lives in one file: `internal/brand/brand.env`. Change `NAME`
and rebuild; tray, installer, shortcut and Add/Remove Programs follow. `ID`
(service, pipe, registry, data folder, exe name) must stay the same once a
version is public, or existing installs will not upgrade in place.

## Build (macOS / Linux)

    brew install makensis
    ./build.sh          # dist/yescord-setup-<version>.exe
    ./build.sh sign     # + dist/latest.json, signed with ~/.config/yescord/release.key

## Release (this is the whole OTA pipeline)

1. Bump `Version` in `internal/version/version.go`.
2. `./build.sh sign`
3. `gh release create v<version> dist/yescord-setup-<version>.exe dist/latest.json`

Installed copies read `releases/latest/download/latest.json` from
`github.com/afroximity/yescord`, verify its Ed25519 signature against
`internal/update/pubkey.go`, check the installer's SHA-256 and run it with `/S`.
Lose the private key and existing installs can no longer be updated; leak it
and anyone who also controls the repo can push code to every user. Back it up
offline.

## Layout

- `internal/brand`    product name and derived identifiers
- `internal/core`     service logic (portable, tested)
- `internal/presets`  methods, ISP presets, DNS servers
- `internal/autotune` + `internal/probe`  the Auto preset
- `internal/update`   signed updates
- `internal/engine`, `internal/winsvc`, `internal/ipc`, `internal/tray`  Windows side
- `installer/setup.nsi`  NSIS installer
- `vendor-bin/`       unmodified upstream binaries and their licenses

## Files on the user's machine

- `C:\Program Files\Yescord`: program, engine, bundled domain list
- `C:\ProgramData\Yescord`: `config.json`, `userlist.txt`, `yescord.log`, `engine.log`
- `custom_args` in `config.json` (admin only) adds a "Custom" preset.
