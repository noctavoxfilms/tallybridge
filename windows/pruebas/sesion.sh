#!/bin/zsh
# Corre guiones en la sesión de Javier (donde están las ventanas), con las funciones de ventana.ps1 adelante.
#   sesion.sh <guion.ps1> [VAR=valor…]     uno suelto (unos 8 s)
#   sesion.sh --escuchar                   deja una sesión escuchando (5 min como máximo) y vuelve
#   sesion.sh --orden <guion.ps1>          le pasa un guion a esa sesión y muestra lo que escribe (alrededor de 1 s)
#   sesion.sh --fin                        la cierra
#   sesion.sh --traer <archivo> <destino>  copia una foto de %TEMP% de la laptop
aqui=${0:A:h}; H=javie@$(${0:A:h}/donde.sh); T=AppData/Local/Temp
K=(-i ~/.ssh/id_ed25519_windows_pruebas -o IdentitiesOnly=yes -o BatchMode=yes -o ConnectTimeout=8 -o LogLevel=ERROR -o HostKeyAlias=192.168.0.170
   -o ControlPath=~/.ssh/tb-prueba)
# Se escribe aparte y se renombra: la sesión nunca lee una orden a medio copiar (un «fin» perdido la dejaba abierta).
dejar() { scp -q "${K[@]}" "$1" "${H}:$T/tb-orden.tmp" && ssh "${K[@]}" $H 'move /y %TEMP%\tb-orden.tmp %TEMP%\tb-orden.ps1 >nul'; }
fin() { local t=$(mktemp); echo fin > "$t"; dejar "$t"; rm -f "$t"; }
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
  --traer) exec scp -q "${K[@]}" "${H}:$T/$2" "$3" ;;
  --escuchar) # Una sola conexión para todas las órdenes, con las salidas cerradas (si no, retiene las de quien llama).
    ssh "${K[@]}" -O check $H 2>/dev/null || ssh "${K[@]}" -fNM -o ControlPersist=300 $H </dev/null >/dev/null 2>&1
    # Si quedó otra escuchando, se cierra primero: Windows no abre una segunda y contestaría la vieja, con las funciones de antes.
    if ssh "${K[@]}" $H 'if exist %TEMP%\tb-escucha-lista.txt (exit 0) else (exit 1)'; then fin; sleep 1.5; ssh "${K[@]}" $H 'del %TEMP%\tb-escucha-lista.txt 2>nul'; fi
    t=$(mktemp); armar "$aqui/escucha.ps1" "$t"
    # en-sesion espera a que el guion termine: queda en segundo plano hasta «fin».
    { "$aqui/correr.sh" "$t"; rm -f "$t"; } </dev/null >/dev/null 2>&1 &!
    for i in {1..60}; do sleep 0.3; ssh "${K[@]}" $H 'if exist %TEMP%\tb-escucha-lista.txt (exit 0) else (exit 1)' && break; done ;;
  --orden) n=$RANDOM$RANDOM; r=$(mktemp) # la respuesta lleva el número de la orden: una vieja no se confunde con esta
    { print -rn -- $'\ufeff'; print -r -- "# $n"; cat "$2"; } > "$r"; dejar "$r"
    for i in {1..150}; do scp -q "${K[@]}" "${H}:$T/tb-respuesta-$n.txt" "$r" 2>/dev/null && { cat "$r"; ssh "${K[@]}" $H "del %TEMP%\\tb-respuesta-$n.txt"; rm -f "$r"; exit 0; }; sleep 0.1; done
    rm -f "$r"; echo 'la sesión no contestó' >&2; exit 1 ;;
  --fin) fin; ssh "${K[@]}" -O exit $H 2>/dev/null ;;
  *) f=$1; shift; t=$(mktemp); armar "$f" "$t" "$@"; "$aqui/correr.sh" "$t"; rm -f "$t" ;;
esac
