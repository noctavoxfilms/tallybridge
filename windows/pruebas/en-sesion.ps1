# Corre un script en la sesión de Javier (donde están las ventanas) y muestra lo que escribe.
# correr.sh en-sesion.ps1 B64=<script en base64, UTF-8>. Por SSH no se ven las ventanas del escritorio.
$ProgressPreference = 'SilentlyContinue'
[Console]::OutputEncoding = [Text.Encoding]::UTF8 # los acentos llegan bien por SSH
$codigo = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('__B64__'))
$f = "$env:TEMP\tb-sesion.ps1"; $o = "$env:TEMP\tb-sesion.txt"
Set-Content $f ("`$ProgressPreference='SilentlyContinue'`r`n& {`r`n" + $codigo + "`r`n} *> '$o'") -Encoding UTF8
Remove-Item $o -ErrorAction SilentlyContinue
$t = New-ScheduledTaskAction -Execute 'powershell.exe' -Argument "-NoProfile -WindowStyle Hidden -ExecutionPolicy Bypass -File `"$f`""
$q = New-ScheduledTaskPrincipal -UserId ([Security.Principal.WindowsIdentity]::GetCurrent().Name) -LogonType Interactive
Register-ScheduledTask -TaskName 'TallyBridge-pruebas-sesion' -Action $t -Principal $q -Force | Out-Null
Start-ScheduledTask -TaskName 'TallyBridge-pruebas-sesion'
for ($i = 0; $i -lt 60; $i++) { Start-Sleep -Milliseconds 500; if ((Get-ScheduledTask -TaskName 'TallyBridge-pruebas-sesion').State -ne 'Running' -and $i -gt 1) { break } }
Unregister-ScheduledTask -TaskName 'TallyBridge-pruebas-sesion' -Confirm:$false
Remove-Item $f -ErrorAction SilentlyContinue
Get-Content $o -Encoding UTF8 -ErrorAction SilentlyContinue
