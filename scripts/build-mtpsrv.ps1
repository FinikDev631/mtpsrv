param(
    [string]$OutDir = "bin"
)

$ErrorActionPreference = "Stop"
$repoRoot = Split-Path -Parent $PSScriptRoot
Push-Location $repoRoot
try {
    New-Item -ItemType Directory -Force -Path $OutDir | Out-Null
    $targets = @(
        @{ Name = "mtpsrv.exe";            Pkg = "./cmd/telesrv" }
        @{ Name = "mtpsrv-admin.exe";      Pkg = "./cmd/telesrv-admin" }
        @{ Name = "mtpsrv-giftfetch.exe";  Pkg = "./cmd/giftfetch" }
        @{ Name = "mtpsrv-giftimport.exe"; Pkg = "./cmd/giftimport" }
        @{ Name = "mtpsrv-verifymark.exe"; Pkg = "./cmd/verifymark" }
        @{ Name = "mtpsrv-backup.exe";     Pkg = "./cmd/gramsrv-backup" }
    )
    foreach ($t in $targets) {
        $dest = Join-Path $OutDir $t.Name
        Write-Host "Building $($t.Name) from $($t.Pkg)..."
        go build -o $dest $t.Pkg
        if ($LASTEXITCODE -ne 0) {
            throw "Failed to build $($t.Name)"
        }
    }
    if ((Test-Path "mtpsrv-app-rs\Cargo.toml") -and (Get-Command cargo -ErrorAction SilentlyContinue)) {
        Write-Host "Building native Rust mtpsrv-app.exe..."
        Push-Location "mtpsrv-app-rs"
        try {
            cargo build --release
            if ($LASTEXITCODE -ne 0) { throw "Failed to build mtpsrv-app.exe" }
            Copy-Item "target\release\mtpsrv-app.exe" (Join-Path $repoRoot "mtpsrv-app.exe") -Force
            Copy-Item "target\release\mtpsrv-app.exe" (Join-Path $repoRoot (Join-Path $OutDir "mtpsrv-app.exe")) -Force
        } finally {
            Pop-Location
        }
    }
    Write-Host "All mtpsrv binaries built in $OutDir."
} finally {
    Pop-Location
}
