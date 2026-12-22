# El IFB con el evento real de la configuración de esta laptop: pide el permiso con el motor, toma una entrada y publica
# para los Talent del evento. Se corre directo por SSH (correr.sh): ahí se ven las entradas reales; en la sesión de Windows
# App no. Antes, reemplazar: __MODO__ = mirar | publicar, __ENTRADA__ = parte del nombre (vacío: la predeterminada; tono:
# un tono de 440 Hz), __CANAL__, __ESTEREO__ = 0 | 1, __SEG__.
# Mientras publica, atiende el Cue del Director como la app: el botón del Director funciona.
# Nunca muestra la clave de la API ni el token.
[Console]::OutputEncoding = [Text.Encoding]::UTF8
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
  if ('__ENTRADA__' -eq 'tono') { [void](Llamar $ifb 'capture' @{ tone = 440; db = -20 }); 'Entrada: tono de 440 Hz' }
  else {
    $e = $entradas | Where-Object { if ('__ENTRADA__') { $_.name -like '*__ENTRADA__*' } else { $_.default } } | Select-Object -First 1
    if (-not $e) { 'No está esa entrada.'; return }
    $c = Llamar $ifb 'capture' @{ id = $e.id; channel = [int]'__CANAL__'; stereo = ('__ESTEREO__' -eq '1') }
    "Entrada: $($e.name) → $(if ($c.ok) { "$($c.result.channels) canales a $($c.result.rate) Hz" } else { "$($c.kind) $($c.error)" })"
  }
  $r = Llamar $ifb 'publish' @{ livekitUrl = $g.livekitUrl; token = $g.token; trackName = $g.trackName; talent = @($g.talent) }
  if (-not $r.ok) { "No publicó: $($r.error)"; return }
  'Publicando.'
  $q = (Llamar $motor 'ifbCueGrant').result
  if ($q.ok) { $k = Llamar $ifb 'cueConnect' @{ livekitUrl = $q.livekitUrl; token = $q.token; trackName = $q.trackName; director = '' }; "Cue: $(if ($k.ok) { 'listo' } else { $k.error })" }
  else { "Cue: $($q.key) $($q.status)" }
  $dirige = ''; $solto = 0; $reloj = [Diagnostics.Stopwatch]::StartNew(); $sigue = 2
  # Si el Director habló, termina 40 s después de que suelte por última vez.
  while ($reloj.Elapsed.TotalSeconds -lt [int]'__SEG__' -and ($dirige -or -not $solto -or $reloj.Elapsed.TotalSeconds - $solto -lt 40)) {
    $l = (Llamar $motor 'ifbCueLease').result
    $ahora = if ($l.active) { $l.identity } else { '' }
    if ($ahora -ne $dirige) { $dirige = $ahora; if (-not $dirige) { $solto = $reloj.Elapsed.TotalSeconds }; [void](Llamar $ifb 'cueDirector' @{ director = $dirige }); '{0,5:0.0} s  Director: {1}' -f $reloj.Elapsed.TotalSeconds, $(if ($dirige) { "habla $dirige" } else { 'soltó' }) }
    if ($reloj.Elapsed.TotalSeconds -ge $sigue) {
      $sigue += 2; $v = (Llamar $ifb 'levels').result
      '{0,5:0.0} s  entra {1:0.0}  sale {2:0.0} dBFS  Director {3:0.0}{4}  cortes {5}  atraso {6:0.0} ms' -f $reloj.Elapsed.TotalSeconds, $v.programUnducked, $v.output, $v.cue, $(if ($v.ducked) { ' (programa bajo)' }), $v.health.programCuts, $v.health.maxLateMs
    }
    Start-Sleep -Milliseconds $(if ($dirige) { 250 } else { 700 })
  }
} finally {
  $ifb.StandardInput.Close(); $motor.StandardInput.Close()
  foreach ($p in $ifb, $motor) { if (-not $p.WaitForExit(6000)) { $p.Kill() } }
  'Cerrado.'
}
