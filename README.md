# Yescord

Tray-controlled Windows bundle: GoodbyeDPI 0.2.3rc3 + WinDivert 2.2.2 + unmodified dnscrypt-proxy 2.1.21.
One `yescord.exe`: tray icon (user), Windows service (SYSTEM), setup helper.

## Controls (3.1)

- **DPI bypass** switches GoodbyeDPI only. Fresh installs start with `-9`.
- **Hazır profil / Starting profile**: Türk Telekom (`-5 --set-ttl 5`),
  Superonline (`-1`), Vodafone (`-5`). These are starting points, not ISP
  compatibility guarantees. Only the Superonline `-1` browser case has field evidence.
- **Elle yöntem / Manual method** replaces the profile, not another layer.
  There is one selected profile OR manual method; DNS is never changed by it.
- **Şifreli DNS / Encrypted DNS** controls dnscrypt-proxy independently:
  Cloudflare/Quad9/Google over DoH, or Quad9 over DNSCrypt. No DoT claim.
- **DPI Bypass** and **DNS Encryption** are independent checkboxes. Their configuration menus are disabled while unchecked. DNS off/on remembers the last provider.
- **Start with Windows** controls both service boot startup and the tray login entry; reinstall preserves it. Defaults on.
- Fresh-install defaults are DPI on (`-9`) and DNS encryption on (Cloudflare DoH). Existing selections are preserved on upgrade.
- **Exit** stops both components and restores prior adapter DNS. DPI off alone
  deliberately leaves encrypted DNS running. DNS off alone leaves DPI unchanged.

Encrypted DNS is not a VPN: it encrypts DNS requests, not all application traffic.
Programs with their own resolver can bypass Windows DNS. Discord voice/UDP is
not covered by GoodbyeDPI; opening the website is not proof the app/updater works.

The resolver is checked before adapter changes. A durable `dns-backup.json`
preserves static vs automatic DNS for IPv4 and IPv6. Stop/uninstall restores it;
service restart recovers interrupted changes. A service crash can cause a brief
DNS outage until SCM recovery; this is not zero-downtime. Newly active adapters
are reconciled roughly every 30 seconds. VPN and enterprise DNS policies need
separate compatibility testing. No plaintext fallback is configured.

Existing installations retain their DPI selection; select **Superonline** or
**Manual method > -1** for the field-test starting point.

During user testing deliver the local installer directly. Do not tag or create
a GitHub release until the owner confirms the real connection works.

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
- `internal/presets`  methods, three starting profiles, static encrypted DNS stamps
- `internal/dnsproxy` dnscrypt-proxy child, encrypted upstream check, adapter rollback
- `internal/autotune` + `internal/probe`  the Auto preset
- `internal/update`   signed updates
- `internal/engine`, `internal/winsvc`, `internal/ipc`, `internal/tray`  Windows side
- `installer/setup.nsi`  NSIS installer
- `vendor-bin/`       unmodified upstream binaries and their licenses

## Files on the user's machine

- `C:\Program Files\Yescord`: program, engine, bundled domain list
- `C:\ProgramData\Yescord`: `config.json`, `userlist.txt`, `yescord.log`, `engine.log`, `dnscrypt.log`, DNS rollback journal
- `custom_args` in `config.json` (admin only) adds a "Custom" preset.
