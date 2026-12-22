# El IFB con el evento real de la configuración de esta laptop: pide el permiso con el motor, toma una entrada y publica
# para los Talent del evento. Corre en la sesión de quien está sentado (por Windows App no se ven las entradas):
#   correr.sh en-sesion.ps1 con este archivo; __MODO__ = mirar | publicar, __ENTRADA__ = parte del nombre (vacío: la
#   predeterminada), __CANAL__, __ESTEREO__ = 0 | 1, __SEG__.
# Nunca muestra la clave de la API ni el token.
$base = "$env:USERPROFILE\Downloads\TallyBridge-pruebas"
function Abrir($exe) {
  $i = New-Object Diagnostics.ProcessStartInfo $exe
  $i.UseShellExecute = $false; $i.CreateNoWindow = $true
  $i.RedirectStandardInput = $true; $i.RedirectStandardOutput = $true
  $i.StandardOutputEncoding = [Text.Encoding]::UTF8
  $x = New-Object Diagnostics.Process; $x.StartInfo = $i; [void]$x.Start(); $x
}
$script:n = 0
function Llamar($p, $metodo, $datos = @{}) {
  $script:n++
  $b = [Text.Encoding]::UTF8.GetBytes((@{ id = $script:n; method = $metodo; args = $datos } | ConvertTo-Json -Compress -Depth 6) + "`n")
  $p.StandardInput.BaseStream.Write($b, 0, $b.Length); $p.StandardInput.BaseStream.Flush()
  while ($null -ne ($l = $p.StandardOutput.ReadLine())) {
    $r = $l | ConvertFrom-Json
    if ($r.id -eq $script:n) { return $r }
    if ($r.event.type -in 'return', 'participants', 'inputLost') { "  aviso: " + ($r.event | ConvertTo-Json -Compress -Depth 5) | Out-Host }
  }
}
$ifb = Abrir "$base\ifb\tallybridge-ifb.exe"
$motor = Abrir "$base\app20\tallybridge-motor.exe"
try {
  $entradas = (Llamar $ifb 'inputs').result
  "Entradas:"; foreach ($e in $entradas) { "  $($e.name)  $($e.channels) canales, $($e.rate) Hz$(if ($e.default) {', predeterminada'})" }
  $g = (Llamar $motor 'ifbReturnGrant' @{ refresh = $false }).result
  if (-not $g.ok) { "Sin permiso: $($g.key) $($g.status)"; return }
  "Permiso para la sala $($g.room). Talent: $($g.talent -join ', ')"
  if ('__MODO__' -ne 'publicar') { return }
  $e = $entradas | Where-Object { if ('__ENTRADA__') { $_.name -like '*__ENTRADA__*' } else { $_.default } } | Select-Object -First 1
  if (-not $e) { 'No está esa entrada.'; return }
  $c = Llamar $ifb 'capture' @{ id = $e.id; channel = [int]'__CANAL__'; stereo = ('__ESTEREO__' -eq '1') }
  "Entrada: $($e.name) → $(if ($c.ok) { "$($c.result.channels) canales a $($c.result.rate) Hz" } else { "$($c.kind) $($c.error)" })"
  $r = Llamar $ifb 'publish' @{ livekitUrl = $g.livekitUrl; token = $g.token; trackName = $g.trackName; talent = @($g.talent) }
  if (-not $r.ok) { "No publicó: $($r.error)"; return }
  'Publicando.'
  for ($t = 0; $t -lt [int]'__SEG__'; $t += 2) {
    Start-Sleep 2
    $v = (Llamar $ifb 'levels').result
    '{0,3} s  entra {1:0.0}  pico {2:0.0}  sale {3:0.0} dBFS  cortes {4}  atraso {5:0.0} ms' -f ($t + 2), $v.programUnducked, $v.programPeak, $v.output, $v.health.programCuts, $v.health.maxLateMs
  }
} finally {
  $ifb.StandardInput.Close(); $motor.StandardInput.Close()
  foreach ($p in $ifb, $motor) { if (-not $p.WaitForExit(6000)) { $p.Kill() } }
  'Cerrado.'
}
