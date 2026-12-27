$ErrorActionPreference = 'Stop'
Push-Location $PSScriptRoot
try {
    go test ./...
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
    $name = -join [char[]](0x5c0f, 0x7389, 0x4e91, 0x7b08)
    $output = Join-Path $PSScriptRoot "build\$name.exe"
    go build -trimpath -ldflags '-H=windowsgui -s -w' -o $output ./cmd/kogyokufolio
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
    Get-Item -LiteralPath $output | Select-Object FullName, Length, LastWriteTime
} finally {
    Pop-Location
}
