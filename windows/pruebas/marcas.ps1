# Recorre marcas desde la ventana, como un usuario: elige la marca, escribe la dirección, conecta, mira y desconecta. Cada
# equipo es de mentira (core/cmd/marcas, en Downloads\TallyBridge-pruebas\marcas.exe) y corre en la misma laptop.
#   ./sesion.sh marcas.ps1 'MARCAS=obs=OBS Studio,atem=Blackmagic ATEM'     (la app tiene que estar abierta y sin switcher)
# Deja una foto por marca en %TEMP%\tb-marca-<marca>.png. AVMatrix escucha por UDP: la primera vez el Firewall pregunta.
function Escribe($campo, $valor) {
  $c = Todos | Where-Object { $_.Current.Name -eq $campo -and $_.Current.ControlType.ProgrammaticName -eq 'ControlType.Edit' } | Select-Object -First 1
  if (-not $c) { return "no hay campo $campo" }
  $c.GetCurrentPattern([Windows.Automation.ValuePattern]::Pattern).SetValue($valor)
}
function Hay($texto) { @(Todos | Where-Object { $_.Current.Name -like $texto }).Count -gt 0 }
function Hasta($f, $s) { $fin = (Get-Date).AddSeconds($s); while ((Get-Date) -lt $fin) { if (& $f) { return $true }; Start-Sleep -Milliseconds 150 }; $false }
foreach ($par in '__MARCAS__'.Split(',')) {
  $marca, $boton = $par.Split('=')
  $log = "$base\marcas-$marca.log"
  $p = Start-Process "$base\marcas.exe" -ArgumentList '-marca', $marca, '-cada', '1500ms' -WindowStyle Hidden -RedirectStandardError $log -PassThru
  Start-Sleep -Milliseconds 700
  $r = @()
  Toca $boton | Out-Null
  if (-not (Hasta { Hay 'Conectar' } 4)) { $r += 'NO ABRIÓ EL CUADRO' }
  $x = Escribe 'Dirección IP' '127.0.0.1'; if ($x) { $r += $x }
  Start-Sleep -Milliseconds 200
  Toca 'Conectar' | Out-Null
  $t0 = Get-Date
  if (Hasta { Hay 'Desconectar' } 12) { $r += 'conectó en {0:N1} s' -f ((Get-Date) - $t0).TotalSeconds } else { $r += 'NO CONECTÓ' }
  if (Hay 'Detectar por nombre') { Toca 'Detectar por nombre' | Out-Null; $r += 'escenas detectadas por nombre' } # OBS: las escenas no se asignan solas
  Start-Sleep -Milliseconds 5500
  Foto "tb-marca-$marca.png" | Out-Null
  $g = @(Todos | Where-Object { $_.Current.Name -match '^CAM \d: ' } | ForEach-Object { $_.Current.Name })
  $r += 'al aire: ' + @($g | Where-Object { $_ -match 'AL AIRE' }).Count + ', en previa: ' + @($g | Where-Object { $_ -match 'PREVIA|PREVIEW' }).Count
  Toca 'Desconectar' | Out-Null
  if (-not (Hasta { Hay 'Buscar' } 6)) { $r += 'NO VOLVIÓ A LA PANTALLA SIN SWITCHER' }
  Start-Sleep -Milliseconds 900
  Stop-Process -Id $p.Id -Force -ErrorAction SilentlyContinue
  $l = @(Get-Content $log -Encoding UTF8 | Where-Object { $_ -match 'recibió' })
  $r += "$($l.Count) avisos a TallyComm; los últimos: " + (($l | Select-Object -Last 2 | ForEach-Object { ($_ -split 'recibió: ')[1] }) -join ' ')
  "$marca | " + ($r -join ' | ')
}
