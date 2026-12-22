#!/bin/zsh
# Lo que hace la app de la laptop en cada momento del evento (estudio.mjs --app ./app-laptop.sh). Escribe los textos de la
# columna del IFB; con FOTOS=<carpeta>, guarda además la foto de la ventana. La app se instala antes en Downloads\\TallyBridge-pruebas\\app20.
cd ${0:A:h}/../../windows/pruebas
m=$1; t=$(mktemp); foto="tb-estudio-$m.png"
case $m in
  abrir) ./correr.sh ifb/abrir-app.ps1 SIM=2 URL=$URL SALA=$SALA CLAVE=$CLAVE >/dev/null; ./sesion.sh --escuchar; print -r -- "Toca 'Iniciar IFB'; Start-Sleep 2" > $t ;;
  aire) print -r -- "Toca 'Escuchar'; Start-Sleep 1" > $t ;;
  cue) print -r -- "for (\$i = 0; \$i -lt 20; \$i++) { if ((Ifb) -match 'bajado') { break } }" > $t ;;
  sin-entrada) cat > $t <<'PS'
$e = "$env:TEMP\tb-entradas.txt"; $x = [IO.File]::ReadAllText($e); [IO.File]::WriteAllText("$env:TEMP\tb-entradas-todas.txt", $x)
[IO.File]::WriteAllText($e, (($x -split "`n" | Where-Object { $_ -notlike 'usb-1*' }) -join "`n")); Start-Sleep -Milliseconds 2500
PS
  ;;
  sin-permiso) print -r -- '[IO.File]::WriteAllText("$env:TEMP\tb-entradas.txt", "usb-1|Consola USB (Focusrite 4i4)|4|usb|0|denied"); Start-Sleep -Milliseconds 4000' > $t ;;
  de-nuevo) print -r -- "Toca 'Iniciar IFB'; Start-Sleep 1" > $t ;;
  salir) print -r -- "Toca 'Ajustes'; Start-Sleep -Milliseconds 700; Toca 'Salir de TallyBridge'; for (\$i = 0; \$i -lt 60 -and (App); \$i++) { Start-Sleep -Milliseconds 50 }; if (App) { 'sigue abierta' } else { 'cerrada' }" > $t; ./sesion.sh --orden $t; rm -f $t; exit 0 ;;
  con-entrada) print -r -- 'Copy-Item "$env:TEMP\tb-entradas-todas.txt" "$env:TEMP\tb-entradas.txt" -Force; Start-Sleep -Milliseconds 1500' > $t ;;
  se-cae-el-audio) print -r -- 'Get-Process tallybridge-ifb | Where-Object { $_.Path -like "$base*" } | Stop-Process -Force; Start-Sleep -Milliseconds 400' > $t ;;
  bandeja) ./correr.sh ui.ps1 "ACCION=bandeja:TallyBridge"; [[ -n $FOTOS ]] && ./sesion.sh --traer tb-menu.png $FOTOS/app-bandeja.png; exit 0 ;;
  cerrar) print -r -- 'Get-Process TallyBridge, tallybridge-motor, tallybridge-ifb -ErrorAction SilentlyContinue | Where-Object { $_.Path -like "$base*" } | Stop-Process -Force; Remove-Item "$base\casa-estudio" -Recurse -Force -ErrorAction SilentlyContinue' > $t; ./sesion.sh --orden $t; ./sesion.sh --fin; rm -f $t; exit 0 ;;
esac
print -r -- "Foto '$foto'; Ifb" >> $t
./sesion.sh --orden $t; rm -f $t
[[ -n $FOTOS ]] && ./sesion.sh --traer $foto $FOTOS/app-$m.png
exit 0
