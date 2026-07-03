# SwarmOS quickstart script for Windows PowerShell
# Checks prerequisites and provides next steps.

$ErrorActionPreference = "Stop"
Write-Host "=== SwarmOS Quickstart (Windows) ===" -ForegroundColor Cyan
Write-Host ""

function Check($name, $cmd, $minVersion, $installUrl) {
    try {
        $ver = & $cmd 2>&1 | Select-String -Pattern '\d+\.\d+' | ForEach-Object { $_.Matches[0].Value } | Select-Object -First 1
        Write-Host "  [OK] $name $ver" -ForegroundColor Green
    } catch {
        Write-Host "  [MISSING] $name — install from $installUrl" -ForegroundColor Red
    }
}

Write-Host "Checking prerequisites..."
Check "Go"     { go version }     "1.21" "https://go.dev/dl/"
Check "Rust"   { rustc --version } "1.70" "https://rustup.rs/"
Check "Node"   { node --version }  "18"   "https://nodejs.org/"
Check "Docker" { docker --version } ""    "https://www.docker.com/products/docker-desktop/"

Write-Host ""
Write-Host "Build options:" -ForegroundColor Cyan
Write-Host "  go build ./...          (from swarm-orchestrator\)"
Write-Host "  cargo build --release   (from swarm-core\)"
Write-Host "  npm ci && npm run build (from swarm-dashboard\)"
Write-Host ""
Write-Host "Quick demo (no hardware needed):" -ForegroundColor Cyan
Write-Host "  docker compose -f docker-compose.demo.yml up --build"
Write-Host ""
Write-Host "Then open http://localhost:5173"
