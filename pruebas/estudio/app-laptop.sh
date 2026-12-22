#!/bin/zsh
# Lo que hace la app de la laptop en cada momento del evento (estudio.mjs --app ./app-laptop.sh). Escribe los textos de la
# columna del IFB; con FOTOS=<carpeta>, guarda además la foto de la ventana. La app se instala antes en Downloads\\TallyBridge-pruebas\\app20.
# PAQUETE=1: con la app instalada como paquete de la Store (windows/pruebas/paquete.ps1).
cd ${0:A:h}/../../windows/pruebas
m=$1; t=$(mktemp); foto="tb-estudio-$m.png"
case $m in
  abrir) ./correr.sh ifb/abrir-app.ps1 SIM=2 URL=$URL SALA=$SALA CLAVE=$CLAVE PAQUETE=${PAQUETE:-0} >/dev/null; ./sesion.sh --escuchar; print -r -- "Toca 'Audio de programa*'; Start-Sleep -Milliseconds 900; FotoMenu 'tb-entradas.png'; Toca 'Consola USB*1-2*'; Start-Sleep -Milliseconds 600; Toca 'Iniciar IFB'; Start-Sleep 2" > $t ;;
  aire) print -r -- "Toca 'Escuchar'; Start-Sleep 1" > $t ;;
  cue) print -r -- "for (\$i = 0; \$i -lt 20; \$i++) { if ((Ifb) -match 'bajado') { break } }" > $t ;;
  sin-entrada) cat > $t <<'PS'
$e = "$env:TEMP\tb-entradas.txt"; $x = [IO.File]::ReadAllText($e); [IO.File]::WriteAllText("$env:TEMP\tb-entradas-todas.txt", $x)
[IO.File]::WriteAllText($e, (($x -split "`n" | Where-Object { $_ -notlike 'usb-1*' }) -join "`n")); Start-Sleep -Milliseconds 2500
PS
  ;;
  sin-permiso) print -r -- '[IO.File]::WriteAllText("$env:TEMP\tb-entradas.txt", "usb-1|Consola USB (Focusrite 4i4)|4|usb|0|denied"); Start-Sleep -Milliseconds 4000' > $t ;;
  de-nuevo) print -r -- "Toca 'Audio de programa*'; Start-Sleep -Milliseconds 900; Toca 'Sin audio de programa*'; Start-Sleep -Milliseconds 500; Toca 'Iniciar IFB'; Start-Sleep 3" > $t ;;
  salir) print -r -- "Toca 'Ajustes'; Start-Sleep -Milliseconds 700; Toca 'Salir de TallyBridge'; for (\$i = 0; \$i -lt 60 -and (App); \$i++) { Start-Sleep -Milliseconds 50 }; if (App) { 'sigue abierta' } else { 'cerrada' }" > $t; ./sesion.sh --orden $t; rm -f $t; exit 0 ;;
  angosta) print -r -- "Tamano 700 740; Start-Sleep -Milliseconds 900; Foto '$foto'; Textos; Tamano 1200 748; Start-Sleep -Milliseconds 500; return" > $t ;;
  oculta) cat > $t <<'PS'
$e = "$env:TEMP\tb-entradas.txt"; Toca 'Close'; Start-Sleep -Milliseconds 600
[IO.File]::WriteAllText($e, (([IO.File]::ReadAllText($e) -split "`n" | Where-Object { $_ -notlike 'usb-1*' }) -join "`n")); Aviso 'IFB TALENT' 6
Copy-Item "$env:TEMP\tb-entradas-todas.txt" $e -Force; $q = Get-AppxPackage Noctavox.TallyBridge.Prueba; if ([Environment]::GetEnvironmentVariable('TALLYBRIDGE_IFB_ENTRADAS', 'User')) { Start-Process explorer.exe "shell:AppsFolder\$($q.PackageFamilyName)!App" } else { Start-Process "$base\app20\TallyBridge.exe" }; Start-Sleep -Milliseconds 1500
PS
  ;;
  otra-vez) print -r -- "Toca 'Iniciar IFB'; Start-Sleep 3" > $t ;;
  con-entrada) print -r -- 'Copy-Item "$env:TEMP\tb-entradas-todas.txt" "$env:TEMP\tb-entradas.txt" -Force; Start-Sleep -Milliseconds 1500' > $t ;;
  se-cae-el-audio) print -r -- 'Get-Process tallybridge-ifb | Where-Object { $_.Path -like "$base*" -or $_.Path -like "*\Noctavox.TallyBridge.Prueba_*" } | Stop-Process -Force; Start-Sleep -Milliseconds 400' > $t ;;
  bandeja) ./correr.sh ui.ps1 "ACCION=bandeja:TallyBridge=Detener IFB"; [[ -n $FOTOS ]] && ./sesion.sh --traer tb-menu.png $FOTOS/app-bandeja.png; exit 0 ;;
  cerrar) print -r -- 'Get-Process TallyBridge, tallybridge-motor, tallybridge-ifb -ErrorAction SilentlyContinue | Where-Object { $_.Path -like "$base*" -or $_.Path -like "*\Noctavox.TallyBridge.Prueba_*" } | Stop-Process -Force; Remove-Item "$base\casa-estudio" -Recurse -Force -ErrorAction SilentlyContinue; $c = "$env:APPDATA\.tallybridge"; if (Test-Path "$c-apartada") { Remove-Item $c -Recurse -Force -ErrorAction SilentlyContinue; Rename-Item "$c-apartada" ".tallybridge" }; [Environment]::SetEnvironmentVariable("TALLYBRIDGE_IFB_ENTRADAS", $null, "User"); if (Test-Path "$base\ajustes-de-javier.txt") { Move-Item "$base\ajustes-de-javier.txt" "$env:LOCALAPPDATA\TallyBridge\ajustes.txt" -Force }' > $t; ./sesion.sh --orden $t; ./sesion.sh --fin; rm -f $t; exit 0 ;;
esac
print -r -- "Foto '$foto'; Ifb" >> $t
./sesion.sh --orden $t; rm -f $t
[[ -n $FOTOS ]] && ./sesion.sh --traer $foto $FOTOS/app-$m.png
[[ -n $FOTOS && $m == abrir ]] && ./sesion.sh --traer tb-entradas.png $FOTOS/app-entradas.png
exit 0
