#!/bin/zsh
# correr.sh <script.ps1> [VAR=valor…]: corre un script de PowerShell en la laptop por SSH (reemplaza __VAR__).
f=$1; shift; t=$(mktemp); cp "$f" "$t"
for kv in "$@"; do k=${kv%%=*}; v=${kv#*=}; sed -i '' "s|__${k}__|${v}|g" "$t"; done
B64=$(iconv -f UTF-8 -t UTF-16LE "$t" | base64); rm -f "$t"
ssh -i ~/.ssh/id_ed25519_windows_pruebas -o IdentitiesOnly=yes -o BatchMode=yes -o ConnectTimeout=8 javie@192.168.0.170 "powershell -NoProfile -NonInteractive -EncodedCommand $B64"
