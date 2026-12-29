param([string]$OutputDirectory = 'build')
$ErrorActionPreference = 'Stop'
Push-Location $PSScriptRoot
try {
    go test ./...
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
    $name = -join [char[]](0x5c0f, 0x7389, 0x4e91, 0x7b08)
    $output = Join-Path $OutputDirectory "$name.exe"
    $arch = go env GOARCH
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
    $resource = "cmd\kogyokufolio\icon_windows_$arch.syso"
    try {
        go run github.com/akavel/rsrc@v0.10.2 -arch $arch -ico assets/icons/icon_05_mascot.ico -o $resource
        if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
        go build -trimpath -ldflags '-H=windowsgui -s -w' -o $output ./cmd/kogyokufolio
        if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
    } finally {
        if (Test-Path -LiteralPath $resource) { Remove-Item -LiteralPath $resource }
    }
    Get-Item -LiteralPath $output | Select-Object FullName, Length, LastWriteTime
} finally {
    Pop-Location
}
