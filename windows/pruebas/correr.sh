#!/bin/zsh
# correr.sh <script.ps1> [VAR=valor…]: corre un script de PowerShell en la laptop por SSH (reemplaza __VAR__).
# El script se copia a la laptop y se corre desde ahí (pasado en la línea de órdenes no entra si es largo).
f=$1; shift; t=$(mktemp); cp "$f" "$t"
for kv in "$@"; do k=${kv%%=*}; v=${kv#*=}; sed -i '' "s|__${k}__|${v}|g" "$t"; done
K=(-i ~/.ssh/id_ed25519_windows_pruebas -o IdentitiesOnly=yes -o BatchMode=yes -o ConnectTimeout=8 -o LogLevel=ERROR -o HostKeyAlias=192.168.0.170)
H=javie@$(${0:A:h}/donde.sh)
nombre="tb-correr-$$.ps1"
{ printf '\xef\xbb\xbf'; cat "$t"; } > "$t.bom"
scp -q "${K[@]}" "$t.bom" "${H}:AppData/Local/Temp/$nombre"; rm -f "$t" "$t.bom"
ssh "${K[@]}" $H "powershell -NoProfile -NonInteractive -ExecutionPolicy Bypass -File %TEMP%\\$nombre & del %TEMP%\\$nombre"
