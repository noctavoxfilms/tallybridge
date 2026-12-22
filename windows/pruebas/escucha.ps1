# Queda corriendo en la sesión de Javier y ejecuta los guiones que le deja sesion.sh --orden (abrir una sesión nueva para
# cada uno tarda unos 8 s). Se cierra con la orden «fin» o a los 5 minutos.
$orden = "$env:TEMP\tb-orden.ps1"; $hasta = (Get-Date).AddMinutes(5)
Remove-Item $orden, "$env:TEMP\tb-respuesta*" -ErrorAction SilentlyContinue
$lista = "$env:TEMP\tb-escucha-lista.txt"; Set-Content $lista 'lista' # sesion.sh --escuchar espera este aviso
while ((Get-Date) -lt $hasta) {
  if (-not (Test-Path $orden)) { Start-Sleep -Milliseconds 40; continue }
  $c = [IO.File]::ReadAllText($orden); Remove-Item $orden
  if ($c.Trim() -eq 'fin') { break }
  $resp = "$env:TEMP\tb-respuesta-" + ($c -split "`n")[0].Trim([char]0xFEFF, '#', ' ', "`r") + '.txt'
  try { $t = & ([scriptblock]::Create($c)) *>&1 | Out-String -Width 8000 } catch { $t = "ERROR: $_" }
  [IO.File]::WriteAllText("$resp.tmp", $t, (New-Object Text.UTF8Encoding $false)); Move-Item "$resp.tmp" $resp -Force
}
Remove-Item $lista -ErrorAction SilentlyContinue
