#!/bin/sh
# Builds dist/yescord-setup-<version>.exe on macOS or Linux.
# Needs: go, makensis (brew install makensis).
#   ./build.sh            build the installer
#   ./build.sh sign       also write dist/latest.json (needs the release key)
set -eu
cd "$(dirname "$0")"
VERSION=$(sed -n 's/^var Version = "\(.*\)"$/\1/p' internal/version/version.go)
KEY=${YESCORD_KEY:-$HOME/.config/yescord/release.key}

go test ./...
go run ./tools/mkicon assets/src/discord-2-128.png internal/tray installer
mkdir -p build dist
sed "s/3\.0\.0/$VERSION/g" winres/winres.json > build/winres.json
(cd cmd/yescord && go run github.com/tc-hib/go-winres@v0.3.3 make --in ../../build/winres.json --arch amd64)
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags '-s -w -H windowsgui' -o build/yescord.exe ./cmd/yescord
makensis -V2 -DVERSION="$VERSION" installer/yescord.nsi
shasum -a 256 "dist/yescord-setup-$VERSION.exe"

if [ "${1:-}" = sign ]; then
  go run ./tools/release sign -key "$KEY" -installer "dist/yescord-setup-$VERSION.exe" -version "$VERSION"
fi
