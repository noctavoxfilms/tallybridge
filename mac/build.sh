#!/bin/bash
# Arma «TallyBridge.app» (universal) en mac/dist.noindex/. La firma con el certificado «Apple
# Development» si está en el Llavero; si no, ad hoc. La firma para publicar (Developer ID y
# notarización) va aparte, como en la 1.5.
set -euo pipefail
cd "$(dirname "$0")"
source ./version.env
../core/build-lib.sh
# La cabecera del motor vive en core/capi; la app usa una copia.
cmp -s ../core/capi/tallybridge.h Sources/CTallyBridge/include/tallybridge.h ||
  cp ../core/capi/tallybridge.h Sources/CTallyBridge/include/tallybridge.h
if ! OUT=$(swift build -c release --arch arm64 --arch x86_64 2>&1); then
  echo "$OUT" | grep -E "error:" | sed -E "s/: FixIt.*//" | sort -u | head -40
  echo "La compilación falló: no se armó la app." >&2
  exit 1
fi
echo "$OUT" | grep -E "warning:" | grep -v deprecated | sed -E "s/: FixIt.*//" | sort -u | head -20 || true
BIN=$(swift build -c release --arch arm64 --arch x86_64 --show-bin-path)/TallyBridge
test -x "$BIN"
# TB_APP: armar en otra carpeta (p. ej. para no tocar una copia que está abierta).
APP="${TB_APP:-dist.noindex/TallyBridge.app}"
rm -rf "$APP"
mkdir -p "$APP/Contents/MacOS" "$APP/Contents/Resources/brand"
cp "$BIN" "$APP/Contents/MacOS/TallyBridge"
# LiveKit (IFB) trae WebRTC y su núcleo en Rust como frameworks aparte: van en Contents/Frameworks.
mkdir -p "$APP/Contents/Frameworks"
for FW in LiveKitWebRTC RustLiveKitFFI; do
  ditto "$(dirname "$BIN")/$FW.framework" "$APP/Contents/Frameworks/$FW.framework"
  rm -rf "$APP/Contents/Frameworks/$FW.framework/Headers" "$APP/Contents/Frameworks/$FW.framework/Modules" \
    "$APP/Contents/Frameworks/$FW.framework/Versions/"*/Headers "$APP/Contents/Frameworks/$FW.framework/Versions/"*/Modules
done
install_name_tool -add_rpath "@executable_path/../Frameworks" "$APP/Contents/MacOS/TallyBridge" 2>/dev/null || true
# Mismo identificador que la 1.5 (PKG-01): así hereda los permisos de Red local y micrófono.
cat > "$APP/Contents/Info.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
  <key>CFBundleName</key><string>TallyBridge</string>
  <key>CFBundleDisplayName</key><string>TallyBridge</string>
  <key>CFBundleIconFile</key><string>icon</string>
  <key>CFBundleIdentifier</key><string>com.tallycomm.tallybridge</string>
  <key>CFBundleExecutable</key><string>TallyBridge</string>
  <key>CFBundlePackageType</key><string>APPL</string>
  <key>CFBundleShortVersionString</key><string>$VERSION</string>
  <key>CFBundleVersion</key><string>$BUILD</string>
  <key>NSHumanReadableCopyright</key><string>Copyright © 2025 Noctavox</string>
  <key>LSApplicationCategoryType</key><string>public.app-category.video</string>
  <key>CFBundleDevelopmentRegion</key><string>en</string>
  <key>CFBundleLocalizations</key><array><string>en</string><string>es</string></array>
  <key>LSMinimumSystemVersion</key><string>14.0</string>
  <key>NSHighResolutionCapable</key><true/>
  <key>NSMicrophoneUsageDescription</key><string>TallyBridge uses the selected console audio input to send Program-Minus only to authorized on-camera talent.</string>
  <key>NSLocalNetworkUsageDescription</key><string>TallyBridge connects to your video switcher on the local network to read which cameras are on air, and can search the network to find it.</string>
  <key>NSBonjourServices</key><array><string>_blackmagic._tcp</string></array>
  <key>NSPrincipalClass</key><string>NSApplication</string>
</dict></plist>
PLIST
# Nuevo en la 2.0: los avisos de permisos también en español (en la 1.5 solo en inglés).
mkdir -p "$APP/Contents/Resources/es.lproj" "$APP/Contents/Resources/en.lproj"
cat > "$APP/Contents/Resources/es.lproj/InfoPlist.strings" <<'STR'
"NSMicrophoneUsageDescription" = "TallyBridge usa la entrada de audio de la consola que elijas para mandar el Program-Minus solo al Talent autorizado.";
"NSLocalNetworkUsageDescription" = "TallyBridge se conecta a tu switcher en la red local para saber qué cámaras están al aire, y puede buscarla en la red.";
STR
cat > "$APP/Contents/Resources/en.lproj/InfoPlist.strings" <<'STR'
"NSMicrophoneUsageDescription" = "TallyBridge uses the selected console audio input to send Program-Minus only to authorized on-camera talent.";
"NSLocalNetworkUsageDescription" = "TallyBridge connects to your video switcher on the local network to read which cameras are on air, and can search the network to find it.";
STR
cp ../icon.icns "$APP/Contents/Resources/icon.icns"
cp ../assets/brand/*.png "$APP/Contents/Resources/brand/"
# Letras de TallyComm (Barlow Condensed y Share Tech Mono, licencia OFL), si están en mac/fonts.
if ls fonts/*.ttf >/dev/null 2>&1; then
  mkdir -p "$APP/Contents/Resources/fonts"
  cp fonts/*.ttf fonts/OFL*.txt "$APP/Contents/Resources/fonts/" 2>/dev/null || cp fonts/*.ttf "$APP/Contents/Resources/fonts/"
fi
ID=$(security find-identity -v -p codesigning 2>/dev/null | awk '/"Apple Development/ {print $2; exit}')
# Primero los frameworks, después la app. El permiso de micrófono (audio-input) hace falta con el
# «hardened runtime» de la notarización; acá no estorba.
for FW in "$APP"/Contents/Frameworks/*.framework; do codesign --force --sign "${ID:--}" "$FW"; done
codesign --force --sign "${ID:--}" --entitlements TallyBridge.entitlements "$APP"
echo "$APP: $(lipo -archs "$APP/Contents/MacOS/TallyBridge")"
