# Lo que pasa cuando algo sale mal, desde la ventana: dirección equivocada, OBS con contraseña, el equipo que se cae y vuelve,
# TallyComm que no contesta, el evento sin datos, la búsqueda sin resultados y limpiar el registro. Con marcas.exe.
#   ./sesion.sh fallas.ps1 PARTE=1|2     (la app abierta, sin switcher; fotos en %TEMP%\tb-falla-*.png)
function Hay($texto) { @(Todos | Where-Object { $_.Current.Name -like $texto }).Count -gt 0 }
function Dice($texto) { (Todos | Where-Object { $_.Current.Name -like $texto } | Select-Object -First 1).Current.Name }
function Hasta($f, $s) { $fin = (Get-Date).AddSeconds($s); while ((Get-Date) -lt $fin) { if (& $f) { return $true }; Start-Sleep -Milliseconds 150 }; $false }
function Escribe($campo, $valor) {
  $c = Todos | Where-Object { $_.Current.Name -eq $campo -and $_.Current.ControlType.ProgrammaticName -eq 'ControlType.Edit' } | Select-Object -First 1
  if ($c) { $c.GetCurrentPattern([Windows.Automation.ValuePattern]::Pattern).SetValue($valor) } else { "no hay campo $campo" }
}
function Equipo($marca, $clave = '') {
  $a = @('-marca', $marca, '-cada', '1500ms'); if ($clave) { $a += '-clave', $clave }
  $script:eq = Start-Process "$base\marcas.exe" -ArgumentList $a -WindowStyle Hidden -RedirectStandardError "$base\marcas-falla.log" -PassThru
  Start-Sleep -Milliseconds 700
}
function Fuera { Stop-Process -Id $script:eq.Id -Force -ErrorAction SilentlyContinue }
if ('__PARTE__' -eq '1') {
  Toca 'vMix' | Out-Null; [void](Hasta { Hay 'Probar' } 4)
  Escribe 'Dirección IP' '127.0.0.1'; Start-Sleep -Milliseconds 200
  Toca 'Probar' | Out-Null; [void](Hasta { Hay 'No responde*' } 9); 'probar sin equipo: ' + (Dice 'No responde*')
  Toca 'Conectar' | Out-Null; [void](Hasta { Hay 'No se pudo conectar*' } 9); 'conectar sin equipo: ' + (Dice 'No se pudo conectar*') + ' | la hoja sigue abierta: ' + (Hay 'Probar')
  Foto 'tb-falla-direccion.png' | Out-Null
  Equipo vmix
  Toca 'Probar' | Out-Null; [void](Hasta { Hay '*responde: * fuentes' } 6); 'probar con equipo: ' + (Dice '*responde: * fuentes')
  Toca 'Cancelar' | Out-Null; Start-Sleep -Milliseconds 500; Fuera
  Equipo obs 'prueba'
  Toca 'OBS Studio' | Out-Null; [void](Hasta { Hay 'Probar' } 4); Escribe 'Dirección IP' '127.0.0.1'; Start-Sleep -Milliseconds 200
  Toca 'Conectar' | Out-Null; [void](Hasta { Hay 'No se pudo conectar*' } 8); 'OBS sin contraseña: ' + (Dice 'No se pudo conectar*')
  Escribe 'Contraseña' 'otra'; Toca 'Conectar' | Out-Null; Start-Sleep -Milliseconds 1500; 'OBS con otra: ' + (Dice 'No se pudo conectar*')
  Escribe 'Contraseña' 'prueba'; Toca 'Conectar' | Out-Null; 'OBS con la buena, conecta: ' + (Hasta { Hay 'Desconectar' } 8)
  Toca 'Desconectar' | Out-Null; Start-Sleep 1; Fuera
}
else {
  Equipo vmix; Toca 'vMix' | Out-Null; [void](Hasta { Hay 'Conectar' } 4); Escribe 'Dirección IP' '127.0.0.1'; Start-Sleep -Milliseconds 200; Toca 'Conectar' | Out-Null
  [void](Hasta { Hay 'Desconectar' } 8); Start-Sleep 2; Fuera
  $t0 = Get-Date; [void](Hasta { Hay '*no responde desde*' } 15); 'se cae: {0} ({1:N1} s)' -f (Dice '*no responde desde*'), ((Get-Date) - $t0).TotalSeconds
  Foto 'tb-falla-caida.png' | Out-Null
  $g = @(Todos | Where-Object { $_.Current.Name -match '^CAM \d: (AL AIRE|PREVIA|PREVIEW)' }).Count; "cámaras encendidas con el equipo caído: $g"
  Equipo vmix; $t0 = Get-Date; $v = Hasta { (Hay 'Conectada') -and -not (Hay '*no responde desde*') } 20; 'vuelve solo: {0} ({1:N1} s)' -f $v, ((Get-Date) - $t0).TotalSeconds
  Toca 'Desconectar' | Out-Null; Start-Sleep 1; Fuera
  Toca 'Registro*' | Out-Null; Start-Sleep -Milliseconds 700; $n = Dice 'Registro (*'; Toca 'Limpiar' | Out-Null; Start-Sleep -Milliseconds 500; "limpiar: $n → " + (Dice 'Registro (*'); Toca 'Cerrar' | Out-Null
  Start-Sleep -Milliseconds 500; Toca 'Buscar*' | Out-Null; [void](Hasta { Hay 'No se encontró*' } 14); 'búsqueda vacía: ' + (Dice 'No se encontró*')
  Foto 'tb-falla-busqueda.png' | Out-Null
}
