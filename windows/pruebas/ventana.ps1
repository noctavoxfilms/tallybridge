# Funciones para mirar y apretar la ventana de TallyBridge desde un guion que corre en la sesión de Javier (sesion.sh las
# pone adelante): App, Principal, Foto <archivo>, FotoLimpia <archivo> (sin el borde
# invisible y con el menú que esté abierto, aunque algo lo tape), FotoMenu <archivo>, Textos, Ifb, Toca '<nombre*>', Tamano <ancho> <alto>, Aviso <título> <segundos>. Nunca escriben claves.
Add-Type -AssemblyName UIAutomationClient, UIAutomationTypes, System.Drawing
Add-Type @"
using System; using System.Runtime.InteropServices;
public static class W {
  public delegate bool Cada(IntPtr h, IntPtr l);
  [DllImport("user32.dll")] public static extern bool EnumWindows(Cada c, IntPtr l);
  [DllImport("user32.dll")] public static extern bool IsWindowVisible(IntPtr h);
  [DllImport("user32.dll")] public static extern uint GetWindowThreadProcessId(IntPtr h, out uint pid);
  public static System.Collections.Generic.List<IntPtr> De(uint pid) {
    var l = new System.Collections.Generic.List<IntPtr>();
    EnumWindows((h, x) => { uint p; GetWindowThreadProcessId(h, out p); if (p == pid && IsWindowVisible(h)) l.Add(h); return true; }, IntPtr.Zero);
    return l;
  }
  [DllImport("user32.dll")] public static extern bool SetProcessDPIAware();
  [DllImport("user32.dll")] public static extern uint GetDpiForWindow(IntPtr h);
  [DllImport("user32.dll")] public static extern bool GetWindowRect(IntPtr h, out RECT r);
  [DllImport("user32.dll")] public static extern bool SetWindowPos(IntPtr h, IntPtr a, int x, int y, int w, int t, uint f);
  [DllImport("user32.dll")] public static extern bool PrintWindow(IntPtr h, IntPtr hdc, uint f);
  [StructLayout(LayoutKind.Sequential)] public struct RECT { public int L, T, R, B; }
}
"@
[W]::SetProcessDPIAware() | Out-Null
$base = "$env:USERPROFILE\Downloads\TallyBridge-pruebas"
function App { Get-Process TallyBridge -ErrorAction SilentlyContinue | Select-Object -First 1 }
function Principal {
  $p = App; $mejor = $null; $area = 0
  foreach ($h in [W]::De([uint32]$p.Id)) { $r = New-Object W+RECT; [W]::GetWindowRect($h, [ref]$r) | Out-Null; $a = ($r.R - $r.L) * ($r.B - $r.T); if ($a -gt $area) { $area = $a; $mejor = @{H = $h; R = $r} } }
  $mejor
}
function Foto($nombre) {
  $v = Principal; $r = $v.R
  $b = New-Object Drawing.Bitmap ($r.R - $r.L), ($r.B - $r.T); $g = [Drawing.Graphics]::FromImage($b)
  $dc = $g.GetHdc(); [W]::PrintWindow($v.H, $dc, 2) | Out-Null; $g.ReleaseHdc($dc); $g.Dispose()
  $b.Save("$env:TEMP\$nombre", [Drawing.Imaging.ImageFormat]::Png); $b.Dispose()
}
function De($h) {
  $r = New-Object W+RECT; [W]::GetWindowRect($h, [ref]$r) | Out-Null; $b = New-Object Drawing.Bitmap ($r.R - $r.L), ($r.B - $r.T), ([Drawing.Imaging.PixelFormat]::Format32bppArgb)
  $g = [Drawing.Graphics]::FromImage($b); $dc = $g.GetHdc(); [W]::PrintWindow($h, $dc, 2) | Out-Null; $g.ReleaseHdc($dc); $g.Dispose(); @{B = $b; R = $r}
}
function FotoLimpia($nombre) {
  $m = Principal; $v = De $m.H; $g = [Drawing.Graphics]::FromImage($v.B)
  foreach ($h in [W]::De([uint32](App).Id)) { if ($h -eq $m.H) { continue }; $x = De $h; if ($x.B.Width -gt 40 -and $x.B.Height -gt 40) { 
      # La ventana del menú trae alrededor un margen transparente (la sombra), que sale negro: se copia solo el menú, con sus esquinas.
      $w = $x.B.Width - 20; $a = $x.B.Height - 21; $l = $x.R.L - $v.R.L + 10; $t = $x.R.T - $v.R.T + 2; $q = New-Object Drawing.Drawing2D.GraphicsPath
      $q.AddArc($l, $t, 16, 16, 180, 90); $q.AddArc($l + $w - 16, $t, 16, 16, 270, 90); $q.AddArc($l + $w - 16, $t + $a - 16, 16, 16, 0, 90); $q.AddArc($l, $t + $a - 16, 16, 16, 90, 90); $q.CloseFigure()
      $g.SetClip($q); $g.DrawImage($x.B, (New-Object Drawing.Rectangle $l, $t, $w, $a), 10, 2, $w, $a, [Drawing.GraphicsUnit]::Pixel); $g.ResetClip() }; "con menú: $($x.B.Width)x$($x.B.Height)" }
  $g.Dispose(); $c = $v.B.Clone((New-Object Drawing.Rectangle 8, 1, ($v.B.Width - 16), ($v.B.Height - 9)), $v.B.PixelFormat)
  $c.Save("$env:TEMP\$nombre", [Drawing.Imaging.ImageFormat]::Png); "$nombre $($c.Width)x$($c.Height)"
}
function Todos {
  $A = [System.Windows.Automation.AutomationElement]; $p = App
  $c = New-Object System.Windows.Automation.PropertyCondition($A::ProcessIdProperty, $p.Id)
  foreach ($v in $A::RootElement.FindAll('Children', $c)) { $v; $v.FindAll('Descendants', [System.Windows.Automation.Condition]::TrueCondition) }
}
function Textos { (Todos | ForEach-Object { $_.Current.Name } | Where-Object { $_ }) -join ' / ' }
function Clic($n) {
  foreach ($e in (Todos)) { if ($e.Current.Name -eq $n -and $e.Current.ControlType.ProgrammaticName -match 'Button|MenuItem') { $e.GetCurrentPattern([System.Windows.Automation.InvokePattern]::Pattern).Invoke(); "clic: $n"; return } }
  "no está: $n"
}
function Toca($n) {
  foreach ($e in (Todos)) {
    if ($e.Current.Name -like $n -and $e.Current.ControlType.ProgrammaticName -match 'Button|MenuItem|CheckBox') {
      if (-not $e.Current.IsEnabled) { "apagado: $($e.Current.Name)"; return }
      $pt = $null
      if ($e.TryGetCurrentPattern([System.Windows.Automation.InvokePattern]::Pattern, [ref]$pt)) { $pt.Invoke() } else { $e.GetCurrentPattern([System.Windows.Automation.TogglePattern]::Pattern).Toggle() }
      "toca: $($e.Current.Name)"; return
    }
  }
  "no está: $n"
}
# La ventana emergente de la app (un menú), copiada de la pantalla: solo su rectángulo.
function FotoMenu($nombre) {
  $p = App; $m = Principal; $v = $null; $a = 0
  foreach ($h in [W]::De([uint32]$p.Id)) { if ($h -eq $m.H) { continue }; $r = New-Object W+RECT; [W]::GetWindowRect($h, [ref]$r) | Out-Null; $x = ($r.R - $r.L) * ($r.B - $r.T); if ($x -gt $a) { $a = $x; $v = $r } }
  if (-not $v) { 'sin menú'; return }
  $b = New-Object Drawing.Bitmap ($v.R - $v.L), ($v.B - $v.T); $g = [Drawing.Graphics]::FromImage($b); $g.CopyFromScreen($v.L, $v.T, 0, 0, $b.Size); $g.Dispose()
  $b.Save("$env:TEMP\$nombre", [Drawing.Imaging.ImageFormat]::Png); $b.Dispose(); "menú: $($v.R - $v.L)x$($v.B - $v.T)"
}
# La escala de la pantalla donde está la ventana (1,25 con Windows al 125 %). Los tamaños de estas funciones van en
# píxeles de la app, como los ve quien la usa: con la pantalla al 125 %, 1200 de ancho son 1500 píxeles reales. Sin
# esto, a 1200 reales la app ya no tiene lugar para las dos columnas (960) y las apila, con las franjas arriba.
function Escala { $d = [W]::GetDpiForWindow((Principal).H); if ($d -gt 0) { $d / 96.0 } else { 1.0 } }
function Tamano($ancho, $alto) { $e = Escala; [W]::SetWindowPos((Principal).H, [IntPtr]::Zero, 0, 0, [int]($ancho * $e), [int]($alto * $e), 0x16) | Out-Null }
# El aviso de Windows que lleva este título, si aparece en esos segundos. De los avisos de otras apps no se lee ni escribe nada.
function Aviso($titulo, $segundos) {
  $A = [System.Windows.Automation.AutomationElement]; $si = [System.Windows.Automation.Condition]::TrueCondition
  $c = New-Object System.Windows.Automation.PropertyCondition($A::ClassNameProperty, 'Windows.UI.Core.CoreWindow')
  $t = [Diagnostics.Stopwatch]::StartNew()
  while ($t.Elapsed.TotalSeconds -lt $segundos) {
    foreach ($v in $A::RootElement.FindAll('Children', $c)) {
      $x = @($v.FindAll('Descendants', $si) | ForEach-Object { $_.Current.Name } | Where-Object { $_ })
      if ($x | Where-Object { $_ -like $titulo }) { 'aviso: ' + ($x -join ' / '); return }
    }
    Start-Sleep -Milliseconds 200
  }
  "sin aviso: $titulo"
}
# Los textos de la columna del IFB (la ventana ancha).
function Ifb { $x = (Principal).R.L + 780 * (Escala); ((Todos | ForEach-Object { $_.Current } | Where-Object { $_.Name -and $_.BoundingRectangle.Left -gt $x } | ForEach-Object { $_.Name }) -join ' / ') }
