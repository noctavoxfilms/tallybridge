#!/bin/bash
# Arma TallyBridge 2.0 para instalar en otras Mac (como distribucion/mac.sh del Media Router):
#   1. la compila con build.sh en dist.noindex/publicar/ (no toca dist.noindex/TallyBridge.app);
#   2. la firma con «Developer ID Application» y el hardened runtime, de adentro hacia afuera;
#   3. la manda a notarizar y le pega el resultado (staple): abre sin avisos ni internet;
#   4. arma TallyBridge-<versión>.dmg (la app + un acceso a Applications), lo firma y lo notariza.
#
# Uso:  mac/distribuir.sh [--sin-notarizar]
#       --sin-notarizar: solo compila y firma (para probar sin mandar nada a Apple)
#
# La notarización usa las credenciales del Llavero «noctavox» (las mismas del Media Router; una sola
# vez: xcrun notarytool store-credentials noctavox --apple-id <correo> --team-id 8922S5NL5T, con una
# contraseña de app de account.apple.com).
# Para publicarla (GitHub y el feed de Sparkle): mac/publicar.sh.
set -euo pipefail
cd "$(dirname "$0")"
PERFIL=noctavox
NOTARIZAR=1
[ "${1:-}" = "--sin-notarizar" ] && NOTARIZAR=0

ID=$(security find-identity -v -p codesigning | awk -F'"' '/Developer ID Application/ {print $2; exit}')
[ -n "$ID" ] || { echo "No está el certificado «Developer ID Application» en el Llavero." >&2; exit 1; }
if [ $NOTARIZAR = 1 ] && ! xcrun notarytool history --keychain-profile "$PERFIL" >/dev/null 2>&1; then
  echo "Faltan las credenciales de notarización «$PERFIL» en el Llavero." >&2
  echo "Para armarla sin notarizar: mac/distribuir.sh --sin-notarizar" >&2
  exit 2
fi

OUT="dist.noindex/publicar"
APP="$OUT/TallyBridge.app"
mkdir -p "$OUT"
rm -rf "$APP"
echo "· compilar"
TB_APP="$APP" ./build.sh >/dev/null
VERSION=$(/usr/libexec/PlistBuddy -c "Print CFBundleShortVersionString" "$APP/Contents/Info.plist")
BUILD=$(/usr/libexec/PlistBuddy -c "Print CFBundleVersion" "$APP/Contents/Info.plist")

echo "· firmar con $ID"
firmar() { codesign --force --timestamp --options runtime --sign "$ID" "$@"; }
SP="$APP/Contents/Frameworks/Sparkle.framework"
firmar "$SP/Versions/B/Autoupdate"
firmar "$SP/Versions/B/Updater.app"
for FW in "$APP"/Contents/Frameworks/*.framework; do firmar "$FW"; done
# audio-input: sin él, con el hardened runtime, la entrada del IFB queda muda sin aviso.
firmar --entitlements TallyBridge.entitlements "$APP"
codesign --verify --strict --deep "$APP"
codesign -d --entitlements - "$APP" 2>/dev/null | grep -q "com.apple.security.device.audio-input" \
  || { echo "La app quedó sin el permiso de entrada de audio." >&2; exit 1; }

notarizar() {   # $1 = archivo .zip o .dmg
  local r id st
  # Hasta 3 intentos si falla la conexión con Apple. Un rechazo no se reintenta: lo decide el estado.
  for intento in 1 2 3; do
    if r=$(xcrun notarytool submit "$1" --keychain-profile "$PERFIL" --wait --output-format json); then break; fi
    printf '%s' "$r" | grep -q '"status"' && break
    [ $intento = 3 ] && { echo "No se pudo hablar con Apple (3 intentos)." >&2; exit 1; }
    echo "  sin conexión con Apple; otro intento en 30 s" >&2; sleep 30
  done
  id=$(printf '%s' "$r" | /usr/bin/python3 -I -c 'import json,sys; print(json.load(sys.stdin).get("id",""))')
  st=$(printf '%s' "$r" | /usr/bin/python3 -I -c 'import json,sys; print(json.load(sys.stdin).get("status",""))')
  if [ "$st" != "Accepted" ]; then
    echo "Apple no la aceptó ($st). Detalle:" >&2
    [ -n "$id" ] && xcrun notarytool log "$id" --keychain-profile "$PERFIL" >&2
    exit 1
  fi
  echo "  notarizada ($id)"
}

if [ $NOTARIZAR = 1 ]; then
  echo "· notarizar la app"
  ZIP="$OUT/TallyBridge.zip"; rm -f "$ZIP"
  ditto -c -k --keepParent "$APP" "$ZIP"
  notarizar "$ZIP"; rm -f "$ZIP"
  xcrun stapler staple -q "$APP"
fi

echo "· armar el .dmg"
DMG="$OUT/TallyBridge-$VERSION.dmg"
ST="$(mktemp -d)"; trap 'rm -rf "$ST"' EXIT
ditto "$APP" "$ST/TallyBridge.app"
ln -s /Applications "$ST/Applications"
rm -f "$DMG"
hdiutil create -quiet -volname "TallyBridge $VERSION" -srcfolder "$ST" -ov -format UDZO "$DMG"
codesign --force --timestamp --sign "$ID" "$DMG"
if [ $NOTARIZAR = 1 ]; then
  echo "· notarizar el .dmg"
  notarizar "$DMG"
  xcrun stapler staple -q "$DMG"
fi

echo
spctl -a -t exec -vv "$APP" 2>&1 | sed 's/^/  /' || true
[ $NOTARIZAR = 1 ] && { spctl -a -t open --context context:primary-signature -vv "$DMG" 2>&1 | sed 's/^/  /' || true; }
echo "listo: $DMG ($(du -h "$DMG" | cut -f1)), versión $VERSION (build $BUILD), md5 $(md5 -q "$DMG")"
