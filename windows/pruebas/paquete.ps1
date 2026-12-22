# Instala la copia de prueba del paquete de la Store y la revisa. Es la misma app, sin firma y con otra identidad
# (Noctavox.TallyBridge.Prueba): Windows 11 la instala con -AllowUnsigned desde una sesión de administrador (la de SSH lo
# es), sin certificados, sin modo de desarrollador y sin tocar la que después se instale desde la Store.
#   correr.sh paquete.ps1 HACER=instalar   Downloads\TallyBridge-pruebas\paquete\*.msix, y lo que creó en Windows
#   correr.sh paquete.ps1 HACER=actualizar lo mismo, encima de la instalada (versión mayor), como hace la Store
#   correr.sh paquete.ps1 HACER=abrir      la abre en la sesión de Javier, como desde el menú Inicio
#   correr.sh paquete.ps1 HACER=ver        procesos, dónde quedaron la configuración y el registro, permiso del micrófono
#   correr.sh paquete.ps1 HACER=quitar     la desinstala
$ProgressPreference = 'SilentlyContinue'
[Console]::OutputEncoding = [Text.Encoding]::UTF8
$base = "$env:USERPROFILE\Downloads\TallyBridge-pruebas\paquete"
$nombre = 'Noctavox.TallyBridge.Prueba'
function Paquete { Get-AppxPackage $nombre }
function Ver {
  $p = Paquete
  if (-not $p) { 'no está instalada'; return }
  "paquete: $($p.PackageFullName)  ($($p.Status))"
  '--- procesos ---'
  Get-Process TallyBridge, tallybridge-motor, tallybridge-ifb -ErrorAction SilentlyContinue | ForEach-Object { '{0} (pid {1}) {2:N0} MB  {3}' -f $_.ProcessName, $_.Id, ($_.WorkingSet64 / 1MB), $_.Path }
  '--- carpeta propia del paquete ---'
  $c = "$env:LOCALAPPDATA\Packages\$($p.PackageFamilyName)\LocalCache"
  Get-ChildItem $c -Recurse -File -Force -ErrorAction SilentlyContinue | ForEach-Object { '{0}  {1:N0} bytes  {2:HH:mm:ss}' -f $_.FullName.Substring($c.Length), $_.Length, $_.LastWriteTime }
  '--- la configuración que comparte con la 1.5 ---'
  Get-ChildItem "$env:APPDATA\.tallybridge" -Force -ErrorAction SilentlyContinue | ForEach-Object { '{0}  {1:N0} bytes  {2:dd HH:mm:ss}' -f $_.FullName, $_.Length, $_.LastWriteTime }
  '--- permiso del micrófono ---'
  $k = "HKCU:\SOFTWARE\Microsoft\Windows\CurrentVersion\CapabilityAccessManager\ConsentStore\microphone\$($p.PackageFamilyName)"
  if (Test-Path $k) { (Get-ItemProperty $k).Value } else { 'Windows todavía no lo preguntó' }
  '--- registro de la app ---'
  foreach ($r in "$c\Local\TallyBridge\prueba-windows.txt", "$env:LOCALAPPDATA\TallyBridge\prueba-windows.txt") { if (Test-Path $r) { $r; Get-Content $r -Encoding UTF8 -Tail 14; break } }
}
switch ('__HACER__') {
  # «actualizar» lo pone encima del instalado (tiene que ser de una versión mayor), como hace la Store.
  { $_ -in 'instalar', 'actualizar' } {
    # Windows no instala paquetes desde una sesión de red (0x80070005, «Failed to initialize PLM»): se hace en la de Javier.
    $f = "$env:TEMP\tb-instalar.ps1"; $s = "$env:TEMP\tb-instalar.txt"
    Remove-Item $s -ErrorAction SilentlyContinue
    Set-Content $f -Encoding UTF8 @"
`$ProgressPreference = 'SilentlyContinue'
`$r = try { if ('__HACER__' -eq 'instalar') { Get-AppxPackage $nombre | Remove-AppxPackage }; Add-AppxPackage '$base\TallyBridge-prueba-x64.msix' -AllowUnsigned -ErrorAction Stop; 'bien' } catch { `$_.Exception.Message }
Set-Content '$s' `$r -Encoding UTF8
"@
    $a = New-ScheduledTaskAction -Execute 'powershell.exe' -Argument "-NoProfile -WindowStyle Hidden -ExecutionPolicy Bypass -File `"$f`""
    $q = New-ScheduledTaskPrincipal -UserId ([Security.Principal.WindowsIdentity]::GetCurrent().Name) -LogonType Interactive -RunLevel Highest
    Register-ScheduledTask -TaskName 'TallyBridge-pruebas-instalar' -Action $a -Principal $q -Force | Out-Null
    Start-ScheduledTask -TaskName 'TallyBridge-pruebas-instalar'
    for ($i = 0; $i -lt 160 -and -not (Test-Path $s); $i++) { Start-Sleep -Milliseconds 250 }
    Unregister-ScheduledTask -TaskName 'TallyBridge-pruebas-instalar' -Confirm:$false
    Get-Content $s -Encoding UTF8 -ErrorAction SilentlyContinue
    Remove-Item $f, $s -ErrorAction SilentlyContinue
    $p = Paquete
    "instalada: $($p.PackageFullName)"
    'reglas del Firewall:'
    (New-Object -ComObject HNetCfg.FwPolicy2).Rules | Where-Object { $_.ApplicationName -like "*WindowsApps*$nombre*" } |
      ForEach-Object { '  {0} | {1} | {2} | puertos {3}' -f ($_.ApplicationName -replace '.*WindowsApps.', ''), $(if ($_.Action) { 'permite' } else { 'BLOQUEA' }), $(if ($_.Protocol -eq 17) { 'UDP' } else { 'TCP' }), $_.LocalPorts }
  }
  'abrir' {
    $a = New-ScheduledTaskAction -Execute 'explorer.exe' -Argument "shell:AppsFolder\$((Paquete).PackageFamilyName)!App"
    $q = New-ScheduledTaskPrincipal -UserId ([Security.Principal.WindowsIdentity]::GetCurrent().Name) -LogonType Interactive
    Register-ScheduledTask -TaskName 'TallyBridge-pruebas-paquete' -Action $a -Principal $q -Force | Out-Null
    Start-ScheduledTask -TaskName 'TallyBridge-pruebas-paquete'
    for ($i = 0; $i -lt 60 -and -not (Get-Process tallybridge-motor -ErrorAction SilentlyContinue); $i++) { Start-Sleep -Milliseconds 250 }
    Start-Sleep 3
    Unregister-ScheduledTask -TaskName 'TallyBridge-pruebas-paquete' -Confirm:$false
    Ver
  }
  'ver' { Ver }
  'quitar' { Paquete | Remove-AppxPackage; "quedó: $((Paquete).PackageFullName)"; Test-Path "$env:LOCALAPPDATA\Packages\$nombre*" }
}
