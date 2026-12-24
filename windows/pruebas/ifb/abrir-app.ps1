# Abre la app de prueba (ya descomprimida por abrir.ps1) en la sesión de Javier con entradas de audio de mentira: en la
# sesión de Windows App no se ven las entradas reales. Suenan con un tono de 440 Hz; nunca se abre un micrófono.
#   correr.sh ifb/abrir-app.ps1 SIM=0    con la configuración (y el evento) de Javier
#   correr.sh ifb/abrir-app.ps1 SIM=1    con una Osee y un TallyComm simulados, y una configuración aparte: para ver el
#                                        evento sin empezar y las fallas. No hay LiveKit: el retorno nunca llega a salir.
#                                        Necesita simular.exe en Downloads\TallyBridge-pruebas.
#   correr.sh ifb/abrir-app.ps1 SIM=2 URL=<http://…> SALA=<sala> CLAVE=<clave de esa sala de prueba>
#                                        con el TallyComm del estudio automático (pruebas/estudio/estudio.mjs --app)
# Con SIM=2 TIENDA=es|en OSEE=<ip>: en ese idioma, con el tamaño y los nombres de las capturas de la Store.
# Con SIM=2 PAQUETE=1 abre la app instalada como paquete de la Store (paquete.ps1) en vez de la carpeta suelta. Al paquete
# no se le pueden pasar variables: la configuración de Javier se aparta (.tallybridge-apartada) y la variable de las
# entradas se pone en su usuario. Las dos cosas las deshace app-laptop.sh cerrar.
# Las entradas se cambian con la app abierta: %TEMP%\tb-entradas.txt, una por línea
# (id|nombre|canales|bus|micrófono 0/1|nivel en dBFS, o denied/failed). Quitar una línea = desenchufarla.
$ProgressPreference = 'SilentlyContinue'
$base = "$env:USERPROFILE\Downloads\TallyBridge-pruebas"; $d = "$base\app20"
$lista = @'
usb-1|Consola USB (Focusrite 4i4)|4|usb|0|-18
hda-1|Micrófono (Realtek(R) Audio)|2|hdaudio|1|-40
usb-2|GoStream Duet USB|2|usb|1|-14
root-1|CABLE Output (VB-Audio Virtual Cable)|2|root|1|-20
'@
$tienda = '__TIENDA__' -in 'es', 'en'; $idioma = 'es'; $ventana = '156,24,1200,748'; $osee = ''; $historia = ''
# El tamaño guardado va en píxeles reales: con la pantalla al 125 % hacen falta 1500 para que la app tenga sus 1200.
$escala = [double]((Get-ItemProperty 'HKCU:\Control Panel\Desktop\WindowMetrics' -ErrorAction SilentlyContinue).AppliedDPI) / 96
if ($escala -lt 1) { $escala = 1 }
$ventana = '156,24,{0},{1}' -f [int](1200 * $escala), [int](748 * $escala)
if ($tienda) {
  $idioma = '__TIENDA__'; $ventana = '8,2,1488,790'; $osee = '"switcher":"osee","oseeHost":"__OSEE__",'; $historia = '"osee":["__OSEE__"]'
  $n = if ($idioma -eq 'es') { 'Interfaz de audio USB', 'Micrófono' } else { 'USB Audio Interface', 'Microphone' }
  $lista = $lista.Replace('Consola USB (Focusrite 4i4)', $n[0]).Replace('Micrófono', $n[1])
}
[IO.File]::WriteAllText("$env:TEMP\tb-entradas.txt", $lista.Replace("`r", ''), (New-Object Text.UTF8Encoding $false))
Get-Process TallyBridge, tallybridge-motor, tallybridge-ifb, simular -ErrorAction SilentlyContinue | Where-Object { $_.Path -like "$base*" -or $_.Path -like '*\Noctavox.TallyBridge.Prueba_*' } | Stop-Process -Force
Start-Sleep 1
# Los ajustes de la app (idioma, tamaño, entrada elegida) son siempre los mismos: con SIM=1 o 2 se apartan los de Javier y
# se empieza con unos limpios. Vuelven a su lugar con SIM=0 o al terminar el estudio (app-laptop.sh cerrar).
$aj = "$env:LOCALAPPDATA\TallyBridge\ajustes.txt"; $apartados = "$base\ajustes-de-javier.txt"
if ('__SIM__' -eq '0') { if (Test-Path $apartados) { Move-Item $apartados $aj -Force } }
else {
  if (-not (Test-Path $apartados) -and (Test-Path $aj)) { Copy-Item $aj $apartados }
  [IO.File]::WriteAllText($aj, "idioma=$idioma`navisoBandeja=1`nventana=$ventana`n", (New-Object Text.UTF8Encoding $false))
}
$f = "$env:TEMP\tb-abrir-ifb.ps1"
$antes = ''
if ('__SIM__' -eq '1') {
  $casa = "$base\casa-ifb"; New-Item -ItemType Directory "$casa\.tallybridge" -Force | Out-Null
  [IO.File]::WriteAllText("$casa\.tallybridge\tallybridge-config.json", '{"config":{"switcher":"osee","oseeHost":"127.0.0.1","tallyUrl":"http://127.0.0.1:4788","tallyRoom":"PRUEBA","tallyApiKey":"clave-prueba"},"mapping":{},"history":{"osee":["127.0.0.1"]}}')
  $antes = "Start-Process '$base\simular.exe' -ArgumentList '-cada','4s','-ifb','clave-prueba' -WindowStyle Hidden; `$env:APPDATA = '$casa'; "
}
if ('__SIM__' -eq '2') {
  $casa = "$base\casa-estudio"; New-Item -ItemType Directory "$casa\.tallybridge" -Force | Out-Null
  [IO.File]::WriteAllText("$casa\.tallybridge\tallybridge-config.json", '{"config":{' + $osee + '"tallyUrl":"__URL__","tallyRoom":"__SALA__","tallyApiKey":"__CLAVE__"},"mapping":{},"history":{' + $historia + '}}')
  $antes = "`$env:APPDATA = '$casa'; "
}
if ('__PAQUETE__' -eq '1') {
  $c = "$env:APPDATA\.tallybridge"
  if ((Test-Path $c) -and -not (Test-Path "$c-apartada")) { Rename-Item $c '.tallybridge-apartada' }
  # Lo que la copia de prueba creó alguna vez en su carpeta propia tapa lo de AppData: se empieza sin eso.
  $propia = "$env:LOCALAPPDATA\Packages\$((Get-AppxPackage Noctavox.TallyBridge.Prueba).PackageFamilyName)\LocalCache"
  Remove-Item "$propia\Roaming\.tallybridge", "$propia\Local\TallyBridge" -Recurse -Force -ErrorAction SilentlyContinue
  Copy-Item "$casa\.tallybridge" $env:APPDATA -Recurse -Force
  [Environment]::SetEnvironmentVariable('TALLYBRIDGE_IFB_ENTRADAS', "$env:TEMP\tb-entradas.txt", 'User')
  Set-Content $f "Start-Process explorer.exe 'shell:AppsFolder\$((Get-AppxPackage Noctavox.TallyBridge.Prueba).PackageFamilyName)!App'" -Encoding UTF8
}
else { Set-Content $f ($antes + "`$env:TALLYBRIDGE_IFB_ENTRADAS = `"`$env:TEMP\tb-entradas.txt`"; Start-Process '$d\TallyBridge.exe' -WorkingDirectory '$d'") -Encoding UTF8 }
$a = New-ScheduledTaskAction -Execute 'powershell.exe' -Argument "-NoProfile -WindowStyle Hidden -ExecutionPolicy Bypass -File `"$f`""
$q = New-ScheduledTaskPrincipal -UserId ([Security.Principal.WindowsIdentity]::GetCurrent().Name) -LogonType Interactive
Register-ScheduledTask -TaskName 'TallyBridge-pruebas-ifb' -Action $a -Principal $q -Force | Out-Null
Start-ScheduledTask -TaskName 'TallyBridge-pruebas-ifb'
for ($i = 0; $i -lt 50 -and -not (Get-Process tallybridge-ifb -ErrorAction SilentlyContinue); $i++) { Start-Sleep -Milliseconds 200 }
Start-Sleep 2
Unregister-ScheduledTask -TaskName 'TallyBridge-pruebas-ifb' -Confirm:$false
Remove-Item $f -ErrorAction SilentlyContinue
Get-Process TallyBridge, tallybridge-motor, tallybridge-ifb -ErrorAction SilentlyContinue | ForEach-Object { '{0} (pid {1}) {2:N0} MB' -f $_.ProcessName, $_.Id, ($_.WorkingSet64 / 1MB) }
Get-Content "$env:LOCALAPPDATA\TallyBridge\prueba-windows.txt" -Encoding UTF8 -Tail 12 -ErrorAction SilentlyContinue
