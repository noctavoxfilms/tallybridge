#!/bin/zsh
# Dice con qué dirección contesta hoy la laptop de pruebas: por su nombre en la red o, si no, la de siempre. La dirección
# cambia según el Wi-Fi (29 dic 2026: estaba en otra red y los guiones, con la dirección fija, la daban por apagada).
# La recuerda 10 minutos. La llave del equipo se comprueba siempre contra la misma (HostKeyAlias en quien la usa).
f=${TMPDIR:-/tmp}/tb-laptop-donde
[[ -n $(find "$f" -mmin -10 2>/dev/null) ]] && { cat "$f"; exit 0; }
for h in javi.local 192.168.0.170; do nc -z -G 3 $h 22 2>/dev/null && { print -r -- $h | tee "$f"; exit 0; }; done
echo 'la laptop de pruebas no contesta (¿encendida, con el Wi-Fi de la casa?)' >&2; print -r -- javi.local; exit 1
