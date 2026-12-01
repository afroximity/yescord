#!/bin/sh
# Builds dist/<slug>-setup-<version>.exe on macOS or Linux.
# Needs: go, makensis (brew install makensis).
#   ./build.sh            build the installer
#   ./build.sh sign       also write dist/latest.json (needs the release key)
# The product name lives in internal/brand/brand.env.
set -eu
cd "$(dirname "$0")"
brand() { sed -n "s/^$1=//p" internal/brand/brand.env; }
NAME=$(brand NAME) ID=$(brand ID) PUBLISHER=$(brand PUBLISHER)
SLUG=$(printf %s "$ID" | tr '[:upper:]' '[:lower:]')
VERSION=$(sed -n 's/^var Version = "\(.*\)"$/\1/p' internal/version/version.go)
KEY=${RELEASE_KEY:-$HOME/.config/$SLUG/release.key}

go test ./...
mkdir -p build dist
go run ./tools/mkicon assets/src/discord-2-128.png internal/tray installer
sed -e "s/@VERSION@/$VERSION/g" -e "s/@NAME@/$NAME/g" -e "s/@ID@/$ID/g" -e "s/@SLUG@/$SLUG/g" -e "s/@PUBLISHER@/$PUBLISHER/g" \
  winres/winres.tmpl.json > build/winres.json
(cd cmd/app && go run github.com/tc-hib/go-winres@v0.3.3 make --in ../../build/winres.json --arch amd64)
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags '-s -w -H windowsgui' -o "build/$SLUG.exe" ./cmd/app
makensis -V2 -DVERSION="$VERSION" -DAPP="$NAME" -DID="$ID" -DSLUG="$SLUG" -DPUBLISHER="$PUBLISHER" installer/setup.nsi
if command -v shasum >/dev/null; then shasum -a 256 "dist/$SLUG-setup-$VERSION.exe"; else sha256sum "dist/$SLUG-setup-$VERSION.exe"; fi

if [ "${1:-}" = sign ]; then
  go run ./tools/release sign -key "$KEY" -installer "dist/$SLUG-setup-$VERSION.exe" -version "$VERSION"
fi
