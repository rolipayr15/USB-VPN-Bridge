#!/usr/bin/env bash
set -euo pipefail
target=$1
os=${target%%-*}
arch=${target#*-}
export GOARCH=${arch%-softfloat}
case "$arch" in
 armv*) export GOARCH=arm GOARM=${arch#armv};;
 mips64*-softfloat) export GOMIPS64=softfloat;;
 mips*-softfloat) export GOMIPS=softfloat;;
esac
export CGO_ENABLED=0
dir=$(mktemp -d)
trap 'rm -rf "$dir"' EXIT
base="sing-box-1.14.10-$target"
suffix=tar.gz
if [[ $os == windows ]]; then suffix=zip; fi
file="$base.$suffix"
mkdir -p dist "$dir/pkg"
grep -F "  $file" release/engines.sha256 > "$dir/check"
curl --fail --retry 4 -LsS "https://github.com/SagerNet/sing-box/releases/download/v1.14.10/$file" -o "$dir/$file"
(cd "$dir" && sha256sum -c check)
pkg="$dir/pkg"
cp /usr/share/common-licenses/GPL-3 "$pkg/GPL-3.txt"
cp "$(go env GOROOT)/LICENSE" "$pkg/Go-LICENSE.txt"
cp "${PACKAGE_NOTES:-release/notes.md}" "$pkg/README.txt"
output="$PWD/dist/USB-Bridge-$target"
if [[ $os == windows ]]; then
 unzip -qj "$dir/$file" -d "$pkg"
 (
  cd windows
  rsrc -arch "$arch" -manifest app.manifest -o "gui_$arch.syso"
  GOOS=windows go build -trimpath -ldflags="-H windowsgui -s -w" -o "$pkg/USB-Bridge.exe" .
  for dep in $(go list -m -f '{{if not .Main}}{{.Dir}}{{end}}' all); do cat "$dep/LICENSE"; done > "$pkg/Notices.txt"
 )
 file "$pkg/USB-Bridge.exe"
 (cd "$pkg" && zip -q -1 "$output.zip" ./* && unzip -tq "$output.zip")
else
 tar xzf "$dir/$file" -C "$pkg" --strip-components=1
 GOOS="$os" go -C desktop build -trimpath -ldflags="-s -w" -o "$pkg/usb-bridge" .
 chmod +x "$pkg/usb-bridge" "$pkg/sing-box"
 file "$pkg/usb-bridge" "$pkg/sing-box"
 cp desktop/gui.py "$pkg/"
 tar czf "$output.tar.gz" -C "$pkg" .
 gzip -t "$output.tar.gz"
fi
