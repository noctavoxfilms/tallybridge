# Exige a la app: la Osee simulada corta cada 40 ms, .NET limpia la memoria muy seguido y se leen los controles de
# la ventana todo el tiempo. Avisa si la ventana deja de contestar. Así se vio (en 32 s) que con .NET 8 la app se
# congelaba; correrla al cambiar de versión de .NET o del Windows App SDK.
#   correr.sh estres.ps1 CARPETA=app20 SEG=180
# LEER=0: sin leer los controles (la lectura también gasta memoria en la app).
# GC=normal: con la limpieza de memoria de siempre, para medir cuánto ocupa.
# Necesita simular.exe en Downloads\TallyBridge-pruebas (GOOS=windows go build ./cmd/simular). Usa una configuración
# aparte (casa-prueba): no toca la de Javier ni su sala. Cierra la app al terminar.
$ProgressPreference = 'SilentlyContinue'
$script = @'
$base = "$env:USERPROFILE\Downloads\TallyBridge-pruebas"; $o = "$env:TEMP\tb-estres.txt"; $seg = __SEG__
Set-Content $o "inicio $(Get-Date -Format HH:mm:ss)" -Encoding UTF8
Add-Type -AssemblyName UIAutomationClient, UIAutomationTypes
Add-Type @"
using System; using System.Runtime.InteropServices;
public static class Q { [DllImport("user32.dll")] public static extern IntPtr SendMessageTimeout(IntPtr h, uint m, IntPtr w, IntPtr l, uint f, uint t, out IntPtr r); }
"@
function Cerrar { Get-Process TallyBridge, tallybridge-motor, simular -ErrorAction SilentlyContinue | Where-Object { $_.Path -like "$base*" } | Stop-Process -Force }
Cerrar; Start-Sleep -Milliseconds 800
$casa = "$base\casa-prueba"; New-Item -ItemType Directory "$casa\.tallybridge" -Force | Out-Null
[IO.File]::WriteAllText("$casa\.tallybridge\tallybridge-config.json", '{"config":{"switcher":"osee","oseeHost":"127.0.0.1","tallyUrl":"http://127.0.0.1:4788","tallyRoom":"PRUEBA","tallyApiKey":"tk_prueba"},"mapping":{},"history":{"osee":["127.0.0.1"]}}')
Start-Process "$base\simular.exe" -ArgumentList '-cada', '40ms' -WindowStyle Hidden -RedirectStandardError "$base\simular.log"
$env:APPDATA = $casa; if ('__GC__' -ne 'normal') { $env:DOTNET_GCgen0size = '40000' }
$p = Start-Process "$base\__CARPETA__\TallyBridge.exe" -WorkingDirectory "$base\__CARPETA__" -PassThru
Start-Sleep 5; $p.Refresh(); $h = $p.MainWindowHandle
$todo = [System.Windows.Automation.Condition]::TrueCondition
$v = [System.Windows.Automation.AutomationElement]::FromHandle($h)
foreach ($e in $v.FindAll('Descendants', $todo)) {
  if ($e.Current.Name -in 'Reconectar', 'Reconnect' -and $e.Current.ControlType.ProgrammaticName -match 'Button') { $e.GetCurrentPattern([System.Windows.Automation.InvokePattern]::Pattern).Invoke(); break }
}
$t = [Diagnostics.Stopwatch]::StartNew(); $n = 0; $mal = 0; $r = 'PASÓ'; $mem = @(); $sig = 0
while ($t.Elapsed.TotalSeconds -lt $seg) {
  $x = [IntPtr]::Zero
  if ([Q]::SendMessageTimeout($h, 0, [IntPtr]::Zero, [IntPtr]::Zero, 0, 3000, [ref]$x) -eq [IntPtr]::Zero) {
    if ($p.HasExited) { $r = 'SE CERRÓ'; break }
    $mal++; if ($mal -ge 3) { $r = 'SE CONGELÓ'; break }
    continue
  }
  $mal = 0
  # La memoria en siete momentos: si sube sin parar, algo no se suelta.
  if ($t.Elapsed.TotalSeconds -ge $sig) { $p.Refresh(); $mem += [int]($p.PrivateMemorySize64 / 1MB); $sig += $seg / 6 }
  if ('__LEER__' -ne '0' -and $n % 4 -eq 0) { try { $c = $v.FindAll('Descendants', $todo).Count } catch {} }
  $n++; Start-Sleep -Milliseconds 100
}
$p.Refresh()
Add-Content $o ('{0} a los {1:N0} s ({2} lecturas, {3} controles, memoria {4} MB, {5:N0} s de procesador, {6:N0} cortes)' -f $r, $t.Elapsed.TotalSeconds, $n, $c, ($mem -join ' '), $p.TotalProcessorTime.TotalSeconds, (Select-String -Path "$base\simular.log" -Pattern 'Osee: PGM' | Measure-Object).Count) -Encoding UTF8
Cerrar
Add-Content $o 'fin' -Encoding UTF8
'@
$f = "$env:TEMP\tb-estres.ps1"; $o = "$env:TEMP\tb-estres.txt"
Set-Content $f $script -Encoding UTF8; Remove-Item $o -ErrorAction SilentlyContinue
$t = New-ScheduledTaskAction -Execute 'powershell.exe' -Argument "-NoProfile -WindowStyle Hidden -ExecutionPolicy Bypass -File `"$f`""
$q = New-ScheduledTaskPrincipal -UserId ([Security.Principal.WindowsIdentity]::GetCurrent().Name) -LogonType Interactive
Register-ScheduledTask -TaskName 'TallyBridge-pruebas-estres' -Action $t -Principal $q -Force | Out-Null
Start-ScheduledTask -TaskName 'TallyBridge-pruebas-estres'
for ($i = 0; $i -lt (__SEG__ + 40); $i++) { Start-Sleep 1; if ((Get-Content $o -ErrorAction SilentlyContinue) -contains 'fin') { break } }
Unregister-ScheduledTask -TaskName 'TallyBridge-pruebas-estres' -Confirm:$false
Remove-Item $f -ErrorAction SilentlyContinue
Get-Content $o -Encoding UTF8
