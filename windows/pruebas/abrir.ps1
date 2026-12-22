# Instala la prueba de la 2.0 desde app20.zip y la abre en la sesión de Javier.
# MOTW=1: marca cada archivo como bajado de internet, igual que el Explorador al descomprimir un .zip descargado.
$ProgressPreference = 'SilentlyContinue'
$base = "$env:USERPROFILE\Downloads\TallyBridge-pruebas"
$d = "$base\app20"
Get-Process TallyBridge, tallybridge-motor, tallybridge-ifb -ErrorAction SilentlyContinue | Where-Object { $_.Path -like "$d*" } | Stop-Process -Force
Start-Sleep 1
Remove-Item $d -Recurse -Force -ErrorAction SilentlyContinue
Expand-Archive "$base\app20.zip" $d
if ('__MOTW__' -eq '1') {
  Get-ChildItem $d -Recurse -File | ForEach-Object { Set-Content -Path $_.FullName -Stream Zone.Identifier -Value "[ZoneTransfer]`r`nZoneId=3`r`nHostUrl=https://github.com/" }
  'marca de internet en ' + @(Get-ChildItem $d -Recurse -File).Count + ' archivos'
}
Remove-Item "$env:LOCALAPPDATA\TallyBridge\prueba-windows.txt" -ErrorAction SilentlyContinue
$antes = Get-Date
$accion = New-ScheduledTaskAction -Execute "$d\TallyBridge.exe" -WorkingDirectory $d
$quien = New-ScheduledTaskPrincipal -UserId ([Security.Principal.WindowsIdentity]::GetCurrent().Name) -LogonType Interactive
Register-ScheduledTask -TaskName 'TallyBridge-pruebas-abrir' -Action $accion -Principal $quien -Force | Out-Null
Start-ScheduledTask -TaskName 'TallyBridge-pruebas-abrir'
Start-Sleep -Seconds 25
Unregister-ScheduledTask -TaskName 'TallyBridge-pruebas-abrir' -Confirm:$false
'--- procesos ---'
Get-Process TallyBridge, tallybridge-motor, tallybridge-ifb -ErrorAction SilentlyContinue | ForEach-Object { '{0} (pid {1}) ventana:{2} {3:N0} MB' -f $_.ProcessName, $_.Id, ($_.MainWindowHandle -ne 0), ($_.WorkingSet64 / 1MB) }
'--- registro de la app ---'
Get-Content "$env:LOCALAPPDATA\TallyBridge\prueba-windows.txt" -Encoding UTF8 -ErrorAction SilentlyContinue
'--- Control inteligente de aplicaciones / Integridad de código ---'
Get-WinEvent -FilterHashtable @{LogName='Microsoft-Windows-CodeIntegrity/Operational';StartTime=$antes} -ErrorAction SilentlyContinue |
  Where-Object { $_.Id -in 3033,3034,3077,3076,3089 } | Select-Object -First 12 |
  ForEach-Object { '{0} {1}: {2}' -f $_.TimeCreated.ToString('HH:mm:ss'), $_.Id, (($_.Message -split "`n")[0]).Trim() }
'--- errores de .NET o de la app en el visor de eventos ---'
Get-WinEvent -FilterHashtable @{LogName='Application';StartTime=$antes;Level=1,2} -ErrorAction SilentlyContinue | Select-Object -First 5 |
  ForEach-Object { '{0} {1}: {2}' -f $_.TimeCreated.ToString('HH:mm:ss'), $_.ProviderName, (($_.Message -split "`n" | Select-Object -First 6) -join ' | ') }
