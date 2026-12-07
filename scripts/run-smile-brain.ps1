$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $PSScriptRoot
$brainDir = Join-Path $root "brain"
Set-Location $brainDir
$exe = Join-Path $brainDir "joker-smile-brain.exe"
if (-not (Test-Path $exe)) {
  Write-Host "Building joker-smile-brain.exe..."
  go build -o joker-smile-brain.exe .
}
Write-Host "Starting Joker Smile Brain at http://127.0.0.1:8081"
& $exe -addr 127.0.0.1:8081 -project $root
