$ErrorActionPreference = "Stop"
Push-Location $PSScriptRoot
try {
  $commit = ""
  $dirty = "false"
  try {
    $commit = (git rev-parse --short=7 HEAD 2>$null).Trim()
    $status = git status --porcelain 2>$null
    if ($status) { $dirty = "true" }
  } catch {}

  $ldflags = "-H=windowsgui -X vr-route-assistant/internal/version.Commit=$commit -X vr-route-assistant/internal/version.Dirty=$dirty"
  Write-Host "Building vr-route-assistant.exe (commit=$commit dirty=$dirty)..."
  go build -ldflags $ldflags -o vr-route-assistant.exe ./cmd/vr-route-assistant
  if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

  $ver = if ($commit) { if ($dirty -eq "true") { "0.0.1-$commit-dev" } else { "0.0.1-$commit" } } else { "0.0.1-dev" }
  Write-Host "Built vr-route-assistant.exe v$ver"
} finally {
  Pop-Location
}
