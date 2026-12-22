#!/bin/zsh
# Corre guiones en la sesión de Javier (donde están las ventanas), con las funciones de ventana.ps1 adelante.
#   sesion.sh <guion.ps1> [VAR=valor…]     uno suelto (unos 8 s)
#   sesion.sh --escuchar                   deja una sesión escuchando (5 min como máximo) y vuelve
#   sesion.sh --orden <guion.ps1>          le pasa un guion a esa sesión y muestra lo que escribe (alrededor de 1 s)
#   sesion.sh --fin                        la cierra
#   sesion.sh --traer <archivo> <destino>  copia una foto de %TEMP% de la laptop
aqui=${0:A:h}; H=javie@192.168.0.170; T=AppData/Local/Temp
K=(-i ~/.ssh/id_ed25519_windows_pruebas -o IdentitiesOnly=yes -o BatchMode=yes -o ConnectTimeout=8 -o LogLevel=ERROR
   -o ControlMaster=auto -o ControlPath=~/.ssh/tb-prueba -o ControlPersist=60)
armar() { # <guion> <salida> [VAR=valor…]
  python3 - "$aqui" "$@" <<'PY'
import base64, sys
aqui, f, t, *vs = sys.argv[1:]
s = open(aqui + '/ventana.ps1').read() + '\n' + open(f).read()
for v in vs:
    k, x = v.split('=', 1); s = s.replace('__' + k + '__', x)
open(t, 'w').write(open(aqui + '/en-sesion.ps1').read().replace('__B64__', base64.b64encode(s.encode()).decode()))
PY
}
case $1 in
  --traer) exec scp -q "${K[@]}" "$H:$T/$2" "$3" ;;
  --escuchar) t=$(mktemp); armar "$aqui/escucha.ps1" "$t"
    # en-sesion espera a que el guion termine: queda en segundo plano hasta «fin».
    { "$aqui/correr.sh" "$t" >/dev/null 2>&1; rm -f "$t"; } &!
    for i in {1..60}; do sleep 0.3; ssh "${K[@]}" $H 'if exist %TEMP%\tb-escucha-lista.txt (exit 0) else (exit 1)' && break; done ;;
  --orden) print -rn -- $'\ufeff' | cat - "$2" > "$2.bom"
    scp -q "${K[@]}" "$2.bom" "$H:$T/tb-orden.tmp"; rm -f "$2.bom"; r=$(mktemp)
    ssh "${K[@]}" $H 'move /y %TEMP%\tb-orden.tmp %TEMP%\tb-orden.ps1 >nul'
    for i in {1..150}; do ssh "${K[@]}" $H 'if exist %TEMP%\tb-respuesta.txt (type %TEMP%\tb-respuesta.txt & del %TEMP%\tb-respuesta.txt) else (exit 1)' > "$r" && break; sleep 0.1; done
    cat "$r"; rm -f "$r" ;;
  --fin) t=$(mktemp); echo fin > "$t"; scp -q "${K[@]}" "$t" "$H:$T/tb-orden.ps1"; rm -f "$t"; ssh "${K[@]}" -O exit $H 2>/dev/null ;;
  *) f=$1; shift; t=$(mktemp); armar "$f" "$t" "$@"; "$aqui/correr.sh" "$t"; rm -f "$t" ;;
esac
