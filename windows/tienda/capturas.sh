#!/bin/zsh
# Las capturas de la Store, paso a paso (lo llama pruebas/estudio/estudio.mjs --tienda <carpeta>). La app suelta de
# Downloads\TallyBridge-pruebas\app20 en la laptop, con datos de prueba: ninguna sala, clave ni equipo de verdad.
cd ${0:A:h}/../pruebas
m=$1; id=$2; a=$3; t=$(mktemp)
if [[ $id == es ]]; then programa='Audio de programa'; interfaz='Interfaz de audio USB'; iniciar='Iniciar IFB'; reconectar=Reconectar; else programa='Program audio'; interfaz='USB Audio Interface'; iniciar='Start IFB'; reconectar=Reconnect; fi
foto() { ./sesion.sh --traer "tb-tienda-$1.png" "$a/$id-$1.png"; }
case $m in
  abrir)
    ./correr.sh ifb/abrir-app.ps1 SIM=2 TIENDA=$id OSEE=$OSEE URL=$URL SALA=$SALA CLAVE=$CLAVE >/dev/null; ./sesion.sh --escuchar
    cat > $t <<PS
FotoLimpia 'tb-tienda-3-marcas.png'; Toca '$reconectar'; Start-Sleep -Milliseconds 2500
Toca '$programa*'; Start-Sleep -Milliseconds 900; FotoLimpia 'tb-tienda-4-entradas.png'; Toca '$interfaz*1-2*'; Start-Sleep -Milliseconds 600; Toca '$iniciar'
PS
    ./sesion.sh --orden $t; foto 3-marcas; foto 4-entradas ;;
  aire) print -r -- "FotoLimpia 'tb-tienda-1-al-aire.png'" > $t; ./sesion.sh --orden $t; foto 1-al-aire ;;
  cue) print -r -- "for (\$i = 0; \$i -lt 20; \$i++) { if ((Ifb) -match '12 dB') { break } }; FotoLimpia 'tb-tienda-2-cue.png'" > $t; ./sesion.sh --orden $t; foto 2-cue ;;
  cerrar) ../../pruebas/estudio/app-laptop.sh cerrar ;;
esac
rm -f $t
