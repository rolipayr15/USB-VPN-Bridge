#!/bin/bash
set -eu
: "${ANDROID_JAR:?Set ANDROID_JAR to API 35 android.jar}"
out=$(mktemp -d)
trap 'rm -rf "$out"' EXIT
mkdir -p dist "$out/classes"
javac -source 8 -target 8 -bootclasspath "$ANDROID_JAR" -d "$out/classes" android-usb/Modern.java
javac -source 8 -target 8 -encoding UTF-8 -bootclasspath "${API23_JAR:?Set API23_JAR}:$(dirname "$(command -v d8)")/core-lambda-stubs.jar" -cp "$out/classes" -d "$out/classes" android/Journal.java android-usb/{Bridge,Main,Relay,UsbDns}.java
d8 --min-api 23 --lib "$ANDROID_JAR" --output "$out" "$out"/classes/usb/bridge/*.class
aapt2 link -I "$ANDROID_JAR" --manifest android-usb/AndroidManifest.xml -o "$out/app.apk"
(cd "$out" && zip -q app.apk classes.dex)
zipalign -f 4 "$out/app.apk" "$out/aligned.apk"
key=${KEYSTORE:-"$out/debug.jks"}
if [ ! -f "$key" ]; then
  keytool -genkeypair -alias bridge -keystore "$key" -storepass android -keypass android -keyalg RSA -keysize 3072 -validity 3650 -dname CN=USBBridge
fi
apksigner sign --ks "$key" --ks-pass pass:android --out dist/USB-Bridge-Lite-Android6.apk "$out/aligned.apk"
apksigner verify --min-sdk-version 23 --verbose --print-certs dist/USB-Bridge-Lite-Android6.apk
