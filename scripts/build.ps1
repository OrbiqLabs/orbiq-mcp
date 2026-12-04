# Build orbiq-mcp: web UI (playground + MCP App player) then the Go binary with both embedded.
#   ./scripts/build.ps1            # build for this machine into bin/
#   ./scripts/build.ps1 -SkipWeb   # reuse the committed UI build
#   ./scripts/build.ps1 -Release v0.1.0   # also cross-build linux-x64 and zip both into dist/
param(
  [switch]$SkipWeb,
  [string]$Release = ''
)
$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
Set-Location $root

if (-not $SkipWeb) {
  Push-Location web
  if (-not (Test-Path node_modules)) { npm ci --no-fund --no-audit }
  npm run build
  if ($LASTEXITCODE -ne 0) { throw 'web build failed' }
  Pop-Location
}

$version = if ($Release) { $Release.TrimStart('v') } else { '' }
$ldflags = '-s -w'
if ($version) { $ldflags += " -X github.com/OrbiqLabs/orbiq-mcp/internal/app.Version=$version" }

go vet ./...
go test ./...
go build -trimpath -ldflags $ldflags -o bin/orbiq-mcp.exe ./cmd/orbiq-mcp
Write-Host "built bin/orbiq-mcp.exe"

if ($Release) {
  $out = Join-Path $root 'dist'
  New-Item -ItemType Directory -Force $out | Out-Null
  foreach ($t in @(@{os = 'windows'; arch = 'amd64'; name = 'windows-x64'; exe = 'orbiq-mcp.exe' }, @{os = 'linux'; arch = 'amd64'; name = 'linux-x64'; exe = 'orbiq-mcp' }, @{os = 'darwin'; arch = 'arm64'; name = 'macos-arm64'; exe = 'orbiq-mcp' })) {
    $env:GOOS = $t.os; $env:GOARCH = $t.arch; $env:CGO_ENABLED = '0'
    $stage = Join-Path $out "orbiq-mcp-$Release-$($t.name)"
    New-Item -ItemType Directory -Force $stage | Out-Null
    go build -trimpath -ldflags $ldflags -o (Join-Path $stage $t.exe) ./cmd/orbiq-mcp
    Copy-Item README.md, LICENSE $stage
    $zip = "$stage.zip"
    if (Test-Path $zip) { Remove-Item $zip }
    Compress-Archive -Path "$stage/*" -DestinationPath $zip
    Remove-Item -Recurse -Force $stage
    Write-Host "packaged $zip"
  }
  Remove-Item Env:GOOS, Env:GOARCH, Env:CGO_ENABLED
  Get-ChildItem $out -Filter *.zip | ForEach-Object { "{0}  {1}" -f (Get-FileHash $_.FullName -Algorithm SHA256).Hash.ToLower(), $_.Name } | Set-Content (Join-Path $out 'SHA256SUMS.txt') -Encoding ascii
}
