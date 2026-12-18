# Captura SOLO la ventana de TallyBridge (PrintWindow), en la sesión de Javier, y la deja en %TEMP%\tb-ventana.png.
# CUAL=menu captura el menú de la bandeja en su lugar.
$ProgressPreference = 'SilentlyContinue'
$script = @'
Add-Type @"
using System; using System.Runtime.InteropServices;
public static class W {
  public delegate bool Cada(IntPtr h, IntPtr l);
  [DllImport("user32.dll")] public static extern bool EnumWindows(Cada c, IntPtr l);
  [DllImport("user32.dll")] public static extern bool IsWindowVisible(IntPtr h);
  [DllImport("user32.dll")] public static extern uint GetWindowThreadProcessId(IntPtr h, out uint pid);
  // Las ventanas visibles de un proceso (la principal y, si está abierto, el menú de la bandeja).
  public static System.Collections.Generic.List<IntPtr> De(uint pid) {
    var l = new System.Collections.Generic.List<IntPtr>();
    EnumWindows((h, x) => { uint p; GetWindowThreadProcessId(h, out p); if (p == pid && IsWindowVisible(h)) l.Add(h); return true; }, IntPtr.Zero);
    return l;
  }
  [DllImport("user32.dll")] public static extern bool SetProcessDPIAware();
  [DllImport("user32.dll")] public static extern bool GetWindowRect(IntPtr h, out RECT r);
  [DllImport("user32.dll")] public static extern bool PrintWindow(IntPtr h, IntPtr hdc, uint f);
  [StructLayout(LayoutKind.Sequential)] public struct RECT { public int L, T, R, B; }
}
"@
[W]::SetProcessDPIAware() | Out-Null
Add-Type -AssemblyName System.Drawing
$p = Get-Process TallyBridge -ErrorAction SilentlyContinue | Select-Object -First 1
if (-not $p) { Set-Content "$env:TEMP\tb-ventana.txt" 'sin ventana'; exit }
# CUAL=menu: la ventana visible más chica (el menú de la bandeja), copiada de la pantalla porque su fondo es
# el vidrio de Windows; si no, la principal con PrintWindow.
$cual = '__CUAL__'
$vs = [W]::De([uint32]$p.Id) | ForEach-Object { $r0 = New-Object W+RECT; [W]::GetWindowRect($_, [ref]$r0) | Out-Null; [pscustomobject]@{ H = $_; R = $r0; A = ($r0.R - $r0.L) * ($r0.B - $r0.T) } } | Sort-Object A
if (-not $vs) { Set-Content "$env:TEMP\tb-ventana.txt" 'sin ventana visible'; exit }
if ($cual -eq 'menu') { $v = $vs | Select-Object -First 1 } else { $v = $vs | Select-Object -Last 1 }
$r = $v.R
$bmp = New-Object Drawing.Bitmap ($r.R - $r.L), ($r.B - $r.T)
$g = [Drawing.Graphics]::FromImage($bmp)
if ($cual -eq 'menu') { $g.CopyFromScreen($r.L, $r.T, 0, 0, $bmp.Size); $ok = 'pantalla' }
else { $hdc = $g.GetHdc(); $ok = [W]::PrintWindow($v.H, $hdc, 2); $g.ReleaseHdc($hdc) }
$g.Dispose()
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
