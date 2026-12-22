#!/bin/bash
set -eu
mkdir -p dist
(
  cd windows
  rsrc -arch amd64 -manifest app.manifest -o gui_amd64.syso
  GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="-H windowsgui -s -w" -o ../dist/USB-Bridge.exe .
)
archive=${SB_ZIP:-dist/sing-box.zip}
if [ ! -f "$archive" ]; then
  curl -fLsS https://github.com/SagerNet/sing-box/releases/download/v1.14.10/sing-box-1.14.10-windows-amd64.zip -o "$archive"
fi
echo "d7511909646e200c4e37ca518755d9c111d890eb41db7314e88c92c5f8005a77  $archive" | sha256sum -c -
unzip -jo "$archive" -d dist
cp README.md dist/README.txt
cp /usr/share/common-licenses/GPL-3 dist/GPL-3.txt
(
  cd windows
  cat "$(go env GOROOT)/LICENSE"
  for dir in $(go list -m -f '{{if not .Main}}{{.Dir}}{{end}}' all); do
    cat "$dir/LICENSE"
  done
) > dist/Notices.txt
(cd dist && zip -q -1 USB-Bridge-Windows-x64.zip USB-Bridge.exe sing-box.exe libcronet.dll LICENSE GPL-3.txt README.txt Notices.txt)
