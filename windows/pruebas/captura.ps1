# Captura SOLO la ventana de TallyBridge (PrintWindow), en la sesión de Javier, y la deja en %TEMP%\tb-ventana.png.
$ProgressPreference = 'SilentlyContinue'
$script = @'
Add-Type @"
using System; using System.Runtime.InteropServices;
public static class W {
  [DllImport("user32.dll")] public static extern bool SetProcessDPIAware();
  [DllImport("user32.dll")] public static extern bool GetWindowRect(IntPtr h, out RECT r);
  [DllImport("user32.dll")] public static extern bool PrintWindow(IntPtr h, IntPtr hdc, uint f);
  [StructLayout(LayoutKind.Sequential)] public struct RECT { public int L, T, R, B; }
}
"@
[W]::SetProcessDPIAware() | Out-Null
Add-Type -AssemblyName System.Drawing
$p = Get-Process TallyBridge -ErrorAction SilentlyContinue | Where-Object MainWindowHandle -ne 0 | Select-Object -First 1
if (-not $p) { Set-Content "$env:TEMP\tb-ventana.txt" 'sin ventana'; exit }
$r = New-Object W+RECT
[W]::GetWindowRect($p.MainWindowHandle, [ref]$r) | Out-Null
$bmp = New-Object Drawing.Bitmap ($r.R - $r.L), ($r.B - $r.T)
$g = [Drawing.Graphics]::FromImage($bmp); $hdc = $g.GetHdc()
$ok = [W]::PrintWindow($p.MainWindowHandle, $hdc, 2)
$g.ReleaseHdc($hdc); $g.Dispose()
$bmp.Save("$env:TEMP\tb-ventana.png", [Drawing.Imaging.ImageFormat]::Png)
Set-Content "$env:TEMP\tb-ventana.txt" ('{0}x{1} PrintWindow:{2}' -f $bmp.Width, $bmp.Height, $ok)
'@
Set-Content "$env:TEMP\tb-captura.ps1" $script -Encoding UTF8
Remove-Item "$env:TEMP\tb-ventana.png", "$env:TEMP\tb-ventana.txt" -ErrorAction SilentlyContinue
$accion = New-ScheduledTaskAction -Execute 'powershell.exe' -Argument "-NoProfile -WindowStyle Hidden -ExecutionPolicy Bypass -File `"$env:TEMP\tb-captura.ps1`""
$quien = New-ScheduledTaskPrincipal -UserId ([Security.Principal.WindowsIdentity]::GetCurrent().Name) -LogonType Interactive
Register-ScheduledTask -TaskName 'TallyBridge-pruebas-captura' -Action $accion -Principal $quien -Force | Out-Null
Start-ScheduledTask -TaskName 'TallyBridge-pruebas-captura'
for ($i = 0; $i -lt 20 -and -not (Test-Path "$env:TEMP\tb-ventana.txt"); $i++) { Start-Sleep -Milliseconds 500 }
Unregister-ScheduledTask -TaskName 'TallyBridge-pruebas-captura' -Confirm:$false
Remove-Item "$env:TEMP\tb-captura.ps1" -ErrorAction SilentlyContinue
Get-Content "$env:TEMP\tb-ventana.txt" -ErrorAction SilentlyContinue
