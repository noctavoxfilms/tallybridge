# Lee o toca la ventana de TallyBridge con UI Automation, en la sesión de Javier (como un lector de pantalla).
#   lista                    los controles con nombre (tipo | nombre | id)
#   clic:<nombre>            aprieta el botón, la casilla o el interruptor con ese nombre (el que se ve o el de
#                            accesibilidad; con «*» al final, el que empieza así)
#   elegir:<nombre>=<opción> elige una opción de un menú desplegable
#   tamano:<ancho>x<alto>    cambia el tamaño de la ventana (en píxeles de pantalla)
#   menu                     abre el menú del ícono de la bandeja (sin foco: se cierra solo; mejor bandeja:)
#   barra                    lista los botones de la barra de tareas
#   bandeja:<nombre>[=<botón>] clic con el mouse en el ícono de la bandeja que empieza así (abre los ocultos si hace
#                            falta); foto del ícono y del menú en %TEMP%; con =<botón> aprieta ese botón del menú
# Nunca se usa para escribir claves: esas las escribe Javier.
$ProgressPreference = 'SilentlyContinue'
$accion = '__ACCION__'
$script = @'
param([string]$Accion)
Add-Type -AssemblyName UIAutomationClient, UIAutomationTypes
$A = [System.Windows.Automation.AutomationElement]
$salida = "$env:TEMP\tb-ui.txt"
$p = Get-Process TallyBridge -ErrorAction SilentlyContinue | Select-Object -First 1
if (-not $p) { Set-Content $salida 'sin ventana' -Encoding UTF8; exit }
function Todos {
  $cond = New-Object System.Windows.Automation.PropertyCondition($A::ProcessIdProperty, $p.Id)
  $vent = $A::RootElement.FindAll([System.Windows.Automation.TreeScope]::Children, $cond)
  $l = @()
  foreach ($v in $vent) { $l += $v; $l += @($v.FindAll([System.Windows.Automation.TreeScope]::Descendants, [System.Windows.Automation.Condition]::TrueCondition)) }
  return $l
}
function Buscar($nombre, $tipo) {
  foreach ($e in (Todos)) {
    $c = $e.Current
    if ($c.Name -like $nombre -and (-not $tipo -or $c.ControlType.ProgrammaticName -match $tipo)) { return $e }
  }
  return $null
}
$out = @()
try {
  if ($Accion -eq 'lista') {
    foreach ($e in (Todos)) {
      $c = $e.Current
      if ($c.Name -or $c.ControlType.ProgrammaticName -match 'Button|ComboBox|Edit') {
        $out += ('{0} | {1} | {2}' -f $c.ControlType.ProgrammaticName.Replace('ControlType.', ''), $c.Name, $c.AutomationId)
      }
    }
  } elseif ($Accion -match '^clic:(.+)$') {
    $n = $Matches[1]; $e = Buscar $n 'Button|MenuItem|ListItem|Hyperlink|CheckBox'
    $pt = $null
    if (-not $e) { $out += 'no está: ' + $n }
    elseif (-not $e.Current.IsEnabled) { $out += 'apagado: ' + $e.Current.Name }
    elseif ($e.TryGetCurrentPattern([System.Windows.Automation.InvokePattern]::Pattern, [ref]$pt)) { $pt.Invoke(); $out += 'clic: ' + $e.Current.Name }
    else { $e.GetCurrentPattern([System.Windows.Automation.TogglePattern]::Pattern).Toggle(); $out += 'interruptor: ' + $e.Current.Name }
  } elseif ($Accion -match '^elegir:(.+)=(.+)$') {
    $n = $Matches[1]; $op = $Matches[2]; $e = Buscar $n 'ComboBox'
    if (-not $e) { $out += 'no está: ' + $n }
    else {
      $e.GetCurrentPattern([System.Windows.Automation.ExpandCollapsePattern]::Pattern).Expand()
      Start-Sleep -Milliseconds 700
      $i = Buscar $op 'ListItem'
      if (-not $i) { $out += 'no está la opción: ' + $op }
      else { $i.GetCurrentPattern([System.Windows.Automation.SelectionItemPattern]::Pattern).Select(); $out += 'elegido: ' + $n + ' = ' + $op }
      try { $e.GetCurrentPattern([System.Windows.Automation.ExpandCollapsePattern]::Pattern).Collapse() } catch {}
    }
  } elseif ($Accion -match '^tamano:(\d+)x(\d+)$') {
    $w = [int]$Matches[1]; $h = [int]$Matches[2]
    $v = (Todos)[0]
    $v.GetCurrentPattern([System.Windows.Automation.TransformPattern]::Pattern).Resize($w, $h)
    $out += ('tamaño: {0} x {1}' -f $w, $h)
  } elseif ($Accion -eq 'barra') {
    # Lista los botones de la barra de tareas (para encontrar el ícono de la bandeja).
    $cond = New-Object System.Windows.Automation.PropertyCondition($A::ClassNameProperty, 'Shell_TrayWnd')
    $barra = $A::RootElement.FindFirst([System.Windows.Automation.TreeScope]::Children, $cond)
    foreach ($e in $barra.FindAll([System.Windows.Automation.TreeScope]::Descendants, [System.Windows.Automation.Condition]::TrueCondition)) {
      $c = $e.Current
      if ($c.ControlType.ProgrammaticName -match 'Button' -and $c.Name) { $out += ('{0} | {1} | {2}' -f $c.Name, $c.AutomationId, $c.ClassName) }
    }
  } elseif ($Accion -match '^bandeja:(.+)$') {
    # Hace clic en un ícono de la bandeja cuyo nombre empieza así (el de TallyBridge). Con «=<botón>»,
    # además aprieta ese botón del menú que se abre.
    $n = $Matches[1]; $quiero = ''
    if ($n -match '^(.+?)=(.+)$') { $n = $Matches[1]; $quiero = $Matches[2] }
    $cond = New-Object System.Windows.Automation.PropertyCondition($A::ClassNameProperty, 'Shell_TrayWnd')
    $barra = $A::RootElement.FindFirst([System.Windows.Automation.TreeScope]::Children, $cond)
    Add-Type @"
using System; using System.Runtime.InteropServices;
public static class C {
  [DllImport("user32.dll")] public static extern bool SetProcessDPIAware();
  [DllImport("user32.dll")] public static extern bool SetCursorPos(int x, int y);
  [DllImport("user32.dll")] public static extern void mouse_event(uint f, int x, int y, uint d, IntPtr e);
}
"@
    [C]::SetProcessDPIAware() | Out-Null
    function Clic($el) {
      $r = $el.Current.BoundingRectangle
      [C]::SetCursorPos([int]($r.X + $r.Width / 2), [int]($r.Y + $r.Height / 2)) | Out-Null
      Start-Sleep -Milliseconds 150
      [C]::mouse_event(2, 0, 0, 0, [IntPtr]::Zero); [C]::mouse_event(4, 0, 0, 0, [IntPtr]::Zero)
    }
    function Boton($desde, $nombre) {
      $desde.FindAll([System.Windows.Automation.TreeScope]::Descendants, [System.Windows.Automation.Condition]::TrueCondition) |
        Where-Object { $_.Current.Name -like "$nombre*" -and $_.Current.ClassName -like 'SystemTray*' } | Select-Object -First 1
    }
    $e = Boton $barra $n
    if (-not $e) {
      # Windows 11 guarda los íconos nuevos en «Mostrar íconos ocultos».
      $ocultos = $barra.FindAll([System.Windows.Automation.TreeScope]::Descendants, [System.Windows.Automation.Condition]::TrueCondition) |
        Where-Object { $_.Current.ClassName -eq 'SystemTray.NormalButton' -and $_.Current.AutomationId -eq 'SystemTrayIcon' } | Select-Object -First 1
      $cv = New-Object System.Windows.Automation.PropertyCondition($A::ClassNameProperty, 'TopLevelWindowForOverflowXamlIsland')
      # A veces el primer clic en la flecha no abre el panel (o lo cierra): hasta tres intentos.
      for ($k = 0; $ocultos -and -not $e -and $k -lt 3; $k++) {
        Clic $ocultos; Start-Sleep -Milliseconds 1200
        $ventana = $A::RootElement.FindFirst([System.Windows.Automation.TreeScope]::Children, $cv)
        if ($ventana) { $e = Boton $ventana $n }
      }
    }
    # Una app cerrada a la fuerza deja su ícono fantasma hasta que el mouse le pasa por encima: se pasa por todos y se
    # vuelve a buscar.
    if ($e) {
      $desde = if ($ventana) { $ventana } else { $barra }
      foreach ($x in $desde.FindAll([System.Windows.Automation.TreeScope]::Descendants, [System.Windows.Automation.Condition]::TrueCondition)) {
        try { if ($x.Current.Name -like "$n*" -and $x.Current.ClassName -like 'SystemTray*') { $r = $x.Current.BoundingRectangle; [C]::SetCursorPos([int]($r.X + $r.Width / 2), [int]($r.Y + $r.Height / 2)) | Out-Null; Start-Sleep -Milliseconds 150 } } catch {}
      }
      Start-Sleep -Milliseconds 250; $e = Boton $desde $n
    }
    if (-not $e) { $out += 'no está en la barra: ' + $n }
    else {
      # Foto del ícono (para ver su color) antes del clic.
      Add-Type -AssemblyName System.Drawing
      $ri = $e.Current.BoundingRectangle
      $bi = New-Object Drawing.Bitmap ([int]$ri.Width), ([int]$ri.Height)
      $gi = [Drawing.Graphics]::FromImage($bi); $gi.CopyFromScreen([int]$ri.X, [int]$ri.Y, 0, 0, $bi.Size); $gi.Dispose()
      $bi.Save("$env:TEMP\tb-icono.png"); $bi.Dispose()
      # El nombre, antes del clic: al apretar, el panel de íconos ocultos se cierra y el ícono ya no tiene nombre.
      $nombre = "$($e.Current.Name)".Replace("`n", ' / ')
      Clic $e; $out += 'clic en la barra: ' + $nombre
      # Foto del menú desde este mismo proceso: otro script le sacaría el foco y el menú se cerraría.
      Start-Sleep -Milliseconds 1200
      # Un aviso de Windows que oscurece la pantalla (el Firewall, un reinicio pendiente) se come el clic: se pide por mensaje.
      if (-not (Get-Content "$env:LOCALAPPDATA\TallyBridge\prueba-windows.txt" -Encoding UTF8 -Tail 3 | Where-Object { $_ -match 'menú' })) {
        Add-Type @"
using System; using System.Runtime.InteropServices;
public static class M2 {
  [DllImport("user32.dll", CharSet = CharSet.Unicode)] public static extern uint RegisterWindowMessage(string s);
  [DllImport("user32.dll")] public static extern bool PostMessage(IntPtr h, uint m, IntPtr w, IntPtr l);
}
"@
        [M2]::PostMessage([IntPtr]0xffff, [M2]::RegisterWindowMessage('TallyBridge-MenuBandeja'), [IntPtr]::Zero, [IntPtr]::Zero) | Out-Null
        $out += 'EL CLIC NO LLEGÓ a la app (¿un aviso de Windows tapa la pantalla?): menú abierto por mensaje'; Start-Sleep -Milliseconds 1200
      }
      Add-Type -AssemblyName System.Drawing
      $cm = New-Object System.Windows.Automation.PropertyCondition($A::ClassNameProperty, 'WinUIDesktopWin32WindowClass')
      $menu = $A::RootElement.FindAll([System.Windows.Automation.TreeScope]::Children, $cm) |
        Where-Object { $_.Current.ProcessId -eq $p.Id } | Sort-Object { $_.Current.BoundingRectangle.Width * $_.Current.BoundingRectangle.Height } | Select-Object -First 1
      if ($menu -and $menu.Current.BoundingRectangle.Width -lt 600) {
        $r = $menu.Current.BoundingRectangle
        $bmp = New-Object Drawing.Bitmap ([int]$r.Width), ([int]$r.Height)
        $g = [Drawing.Graphics]::FromImage($bmp); $g.CopyFromScreen([int]$r.X, [int]$r.Y, 0, 0, $bmp.Size); $g.Dispose()
        $bmp.Save("$env:TEMP\tb-menu.png"); $bmp.Dispose()
        $out += ('menú abierto: {0}x{1}, foto en %TEMP%\tb-menu.png' -f [int]$r.Width, [int]$r.Height)
        foreach ($b in $menu.FindAll([System.Windows.Automation.TreeScope]::Descendants, [System.Windows.Automation.Condition]::TrueCondition)) {
          if ($b.Current.ControlType.ProgrammaticName -match 'Button') {
            $out += '  botón: ' + $b.Current.Name
            if ($quiero -and $b.Current.Name -like "$quiero*") {
              $b.GetCurrentPattern([System.Windows.Automation.InvokePattern]::Pattern).Invoke()
              $out += '  → apretado'
            }
          }
        }
      } else { $out += 'el menú no está abierto' }
    }
  } elseif ($Accion -eq 'menu') {
    # Abre el menú del ícono de la bandeja (el mensaje que la app escucha para las pruebas).
    Add-Type @"
using System; using System.Runtime.InteropServices;
public static class M {
  [DllImport("user32.dll", CharSet = CharSet.Unicode)] public static extern uint RegisterWindowMessage(string s);
  [DllImport("user32.dll")] public static extern bool PostMessage(IntPtr h, uint m, IntPtr w, IntPtr l);
}
"@
    $m = [M]::RegisterWindowMessage('TallyBridge-MenuBandeja')
    [M]::PostMessage([IntPtr]0xffff, $m, [IntPtr]::Zero, [IntPtr]::Zero) | Out-Null
    $out += 'menú pedido'
  } else { $out += 'acción desconocida: ' + $Accion }
} catch { $out += 'error: ' + $_.Exception.Message }
Set-Content $salida ($out -join "`r`n") -Encoding UTF8
'@
Set-Content "$env:TEMP\tb-ui.ps1" $script -Encoding UTF8
Remove-Item "$env:TEMP\tb-ui.txt" -ErrorAction SilentlyContinue
$arg = "-NoProfile -WindowStyle Hidden -ExecutionPolicy Bypass -File `"$env:TEMP\tb-ui.ps1`" -Accion `"$accion`""
$tarea = New-ScheduledTaskAction -Execute 'powershell.exe' -Argument $arg
$quien = New-ScheduledTaskPrincipal -UserId ([Security.Principal.WindowsIdentity]::GetCurrent().Name) -LogonType Interactive
Register-ScheduledTask -TaskName 'TallyBridge-pruebas-ui' -Action $tarea -Principal $quien -Force | Out-Null
Start-ScheduledTask -TaskName 'TallyBridge-pruebas-ui'
for ($i = 0; $i -lt 40 -and -not (Test-Path "$env:TEMP\tb-ui.txt"); $i++) { Start-Sleep -Milliseconds 500 }
Unregister-ScheduledTask -TaskName 'TallyBridge-pruebas-ui' -Confirm:$false
Remove-Item "$env:TEMP\tb-ui.ps1" -ErrorAction SilentlyContinue
Get-Content "$env:TEMP\tb-ui.txt" -Encoding UTF8 -ErrorAction SilentlyContinue
