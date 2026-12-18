#!/bin/bash
# Publica TallyBridge 2.x para Mac (como publicar-actualizacion.sh del Media Router):
#   1. comprueba que dist.noindex/publicar/ tenga la versión de version.env armada y notarizada
#      (mac/distribuir.sh) y que esa versión no esté publicada;
#   2. arma el feed de Sparkle (appcast.xml) con generate_appcast, que firma el .dmg con la clave
#      EdDSA del Llavero (cuenta «tallybridge»); el .dmg se baja de GitHub;
#   3. crea el release v<versión> en GitHub (rama v2-nativa) con el .dmg y las notas. No queda
#      como «latest»: /releases/latest sigue siendo la 1.5.x de Mac y Windows, porque la 1.5.15 y
#      anteriores avisan de esa sin mirar el sistema (la 1.5.16 ya elige por sistema, y
#      tallycomm.com/bridge también);
#   4. sube el feed a tallycomm.com/updates/tallybridge/appcast.xml (nombre temporal y mv);
#   5. comprueba por HTTPS que el feed anuncia el build y que el .dmg de GitHub es el mismo.
#
# Uso:  mac/publicar.sh <notas>
#       <notas>: archivo de texto con lo que cambia; una línea por punto («- …»), las demás son
#       párrafos. Va en el release de GitHub y en el aviso de Sparkle. Se guarda en mac/notas/.
#
# Después: commit de mac/actualizaciones/appcast.xml y de las notas.
set -euo pipefail
NOTAS="${1:-}"
[ -f "$NOTAS" ] || { echo "uso: mac/publicar.sh <archivo de notas>" >&2; exit 1; }
NOTAS="$(cd "$(dirname "$NOTAS")" && pwd)/$(basename "$NOTAS")"
cd "$(dirname "$0")"

REPO="noctavoxfilms/tallybridge"
RAMA="v2-nativa"
CUENTA="tallybridge"
SERVIDOR="root@204.168.160.188"
REMOTO="/var/www/tallycomm/public/updates/tallybridge"
FEED="https://tallycomm.com/updates/tallybridge/appcast.xml"
BIN=".build/artifacts/sparkle/Sparkle/bin"
[ -x "$BIN/generate_appcast" ] || { echo "Falta $BIN/generate_appcast (swift build lo baja)." >&2; exit 1; }
"$BIN/generate_keys" --account "$CUENTA" -p >/dev/null 2>&1 || {
  echo "No está la clave de Sparkle «$CUENTA» en el Llavero (está en el disco cifrado de llaves)." >&2; exit 1; }

# 1. lo armado
source ./version.env
APP="dist.noindex/publicar/TallyBridge.app"
DMG="dist.noindex/publicar/TallyBridge-$VERSION.dmg"
[ -f "$DMG" ] || { echo "No está $DMG: correr mac/distribuir.sh." >&2; exit 1; }
HECHO=$(/usr/libexec/PlistBuddy -c "Print CFBundleVersion" "$APP/Contents/Info.plist")
[ "$HECHO" = "$BUILD" ] || { echo "La app armada tiene el build $HECHO y version.env dice $BUILD." >&2; exit 1; }
xcrun stapler validate -q "$DMG" || { echo "$DMG no está notarizado." >&2; exit 1; }
FEED_PUB=$(/usr/libexec/PlistBuddy -c "Print SUFeedURL" "$APP/Contents/Info.plist")
[ "$FEED_PUB" = "$FEED" ] || { echo "La app busca actualizaciones en $FEED_PUB, no en $FEED." >&2; exit 1; }
TAG="v$VERSION"
if gh release view "$TAG" --repo "$REPO" >/dev/null 2>&1; then
  echo "Ya hay un release $TAG en GitHub: subí la versión en version.env." >&2; exit 1
fi
if curl -fsS "$FEED" 2>/dev/null | grep -q "<sparkle:version>$BUILD</sparkle:version>"; then
  echo "El feed ya tiene el build $BUILD: subí BUILD en version.env." >&2; exit 1
fi
git fetch -q origin "$RAMA"
[ "$(git rev-parse HEAD)" = "$(git rev-parse "origin/$RAMA")" ] || {
  echo "El commit local no es el de origin/$RAMA: subí los cambios antes de publicar." >&2; exit 1; }
echo "· TallyBridge $VERSION (build $BUILD), commit $(git rev-parse --short HEAD)"

# 2. feed: una carpeta por versión, con solo ese .dmg (Sparkle solo necesita la última)
STAGE="dist.noindex/actualizaciones/$TAG"
rm -rf "$STAGE"; mkdir -p "$STAGE" notas actualizaciones
BASE="TallyBridge-$VERSION"
cp "$DMG" "$STAGE/$BASE.dmg"
cp "$NOTAS" "notas/$VERSION.md" 2>/dev/null || true
python3 -I - "$NOTAS" "$STAGE/$BASE.html" <<'PY'
import html, sys
lines = [l.rstrip() for l in open(sys.argv[1], encoding="utf-8")]
out, items = [], []
def flush():
    if items:
        out.append("<ul>" + "".join("<li>%s</li>" % html.escape(i) for i in items) + "</ul>")
        items.clear()
for l in lines:
    if l.startswith("- "):
        items.append(l[2:])
    else:
        flush()
        if l.strip():
            out.append("<p>%s</p>" % html.escape(l))
flush()
open(sys.argv[2], "w", encoding="utf-8").write("\n".join(out) + "\n")
PY
"$BIN/generate_appcast" --account "$CUENTA" \
  --download-url-prefix "https://github.com/$REPO/releases/download/$TAG/" \
  --embed-release-notes --maximum-deltas 0 -o "$STAGE/appcast.xml" "$STAGE"
grep -q "<sparkle:version>$BUILD</sparkle:version>" "$STAGE/appcast.xml" || { echo "El feed no tiene el build $BUILD." >&2; exit 1; }
grep -q 'sparkle:edSignature=' "$STAGE/appcast.xml" || { echo "El feed no tiene la firma EdDSA." >&2; exit 1; }

# 3. GitHub
echo "· release $TAG en GitHub"
gh release create "$TAG" "$STAGE/$BASE.dmg" --repo "$REPO" --target "$RAMA" \
  --title "TallyBridge $VERSION (Mac)" --notes-file "$NOTAS" --latest=false

# 4. feed en tallycomm.com
echo "· feed en $FEED"
ssh -n "$SERVIDOR" "mkdir -p $REMOTO"
scp -q "$STAGE/appcast.xml" "$SERVIDOR:$REMOTO/.appcast.subiendo"
ssh -n "$SERVIDOR" "cd $REMOTO && chmod 644 .appcast.subiendo && mv .appcast.subiendo appcast.xml"
cp "$STAGE/appcast.xml" actualizaciones/appcast.xml

# 5. comprobar desde afuera
L=$(md5 -q "$STAGE/$BASE.dmg")
R=$(curl -fsSL "https://github.com/$REPO/releases/download/$TAG/$BASE.dmg" | md5 -q)
[ "$R" = "$L" ] || { echo "El .dmg de GitHub no coincide con el local." >&2; exit 1; }
curl -fsS "$FEED" | grep -q "<sparkle:version>$BUILD</sparkle:version>" || { echo "El feed publicado no tiene el build $BUILD." >&2; exit 1; }
echo
echo "publicada: TallyBridge $VERSION (build $BUILD) para Mac"
echo "  release:  https://github.com/$REPO/releases/tag/$TAG"
echo "  feed:     $FEED"
echo "  md5:      $L"
echo "Falta: commit de mac/actualizaciones/appcast.xml y mac/notas/$VERSION.md."
