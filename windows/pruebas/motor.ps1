$ProgressPreference = 'SilentlyContinue'
$d = "$env:USERPROFILE\Downloads\TallyBridge-pruebas\app20"
$antes = Get-Date
$tmp = Join-Path $env:TEMP 'tb-motor-prueba.json'
$r = '{"id":1,"method":"status"}' | & "$d\tallybridge-motor.exe" -config $tmp -version prueba 2>&1
'salida del motor: ' + (($r | Out-String).Trim() -replace '"tallyApiKey":"[^"]*"', '"tallyApiKey":"…"').Substring(0, [Math]::Min(160, ($r | Out-String).Length))
Remove-Item $tmp -ErrorAction SilentlyContinue
'bloqueos: ' + @(Get-WinEvent -FilterHashtable @{LogName='Microsoft-Windows-CodeIntegrity/Operational';StartTime=$antes;Id=3077} -ErrorAction SilentlyContinue).Count
'Control inteligente de aplicaciones (0 apagado, 1 activado, 2 evaluación): ' + (Get-ItemProperty 'HKLM:\SYSTEM\CurrentControlSet\Control\CI\Policy' -ErrorAction SilentlyContinue).VerifiedAndReputablePolicyState
