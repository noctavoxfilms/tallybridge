# Lee o toca la ventana de TallyBridge con UI Automation, en la sesión de Javier (como un lector de pantalla).
#   lista                    los controles con nombre (tipo | nombre | id)
#   clic:<nombre>            aprieta el botón con ese nombre (el que se ve o el de accesibilidad)
#   elegir:<nombre>=<opción> elige una opción de un menú desplegable
#   tamano:<ancho>x<alto>    cambia el tamaño de la ventana (en píxeles de pantalla)
#   menu                     abre el menú del ícono de la bandeja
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
    if ($c.Name -eq $nombre -and (-not $tipo -or $c.ControlType.ProgrammaticName -match $tipo)) { return $e }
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
    $n = $Matches[1]; $e = Buscar $n 'Button|MenuItem|ListItem|Hyperlink'
    if (-not $e) { $out += 'no está: ' + $n }
    else { $e.GetCurrentPattern([System.Windows.Automation.InvokePattern]::Pattern).Invoke(); $out += 'clic: ' + $n }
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
