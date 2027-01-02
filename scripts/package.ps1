$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest

$root = Split-Path $PSScriptRoot -Parent
Push-Location $root
$saved = @{}
foreach ($name in @('GOOS', 'GOARCH', 'CGO_ENABLED')) {
    $saved[$name] = [Environment]::GetEnvironmentVariable($name, 'Process')
}

try {
    $versionOutput = & go run ./cmd/psbox version
    if ($LASTEXITCODE -ne 0 -or $versionOutput -notmatch '^psbox (\d+\.\d+\.\d+)$') {
        throw 'Could not determine the psbox version.'
    }
    $version = $Matches[1]
    $output = Join-Path $root "dist/$version"
    New-Item -ItemType Directory -Path $output -Force | Out-Null
    $checksums = @()
    $env:CGO_ENABLED = '0'

    foreach ($os in @('windows', 'linux')) {
        foreach ($arch in @('amd64', 'arm64')) {
            $env:GOOS = $os
            $env:GOARCH = $arch
            $extension = if ($os -eq 'windows') { '.exe' } else { '' }
            $filename = "psbox_${version}_${os}_${arch}${extension}"
            $path = Join-Path $output $filename
            & go build -trimpath -buildvcs=false -o $path ./cmd/psbox
            if ($LASTEXITCODE -ne 0) {
                throw "Build failed: $os/$arch"
            }
            $hash = (Get-FileHash -Algorithm SHA256 -LiteralPath $path).Hash.ToLowerInvariant()
            $checksums += "$hash  $filename"
        }
    }
    $moduleZip = Join-Path $output "psbox_${version}_module.zip"
    $moduleSource = Join-Path $root 'module/psbox'
    Compress-Archive -LiteralPath (Join-Path $moduleSource 'psbox.psd1'), (Join-Path $moduleSource 'psbox.psm1') -DestinationPath $moduleZip -Force
    $moduleHash = (Get-FileHash -Algorithm SHA256 -LiteralPath $moduleZip).Hash.ToLowerInvariant()
    $checksums += "$moduleHash  $(Split-Path $moduleZip -Leaf)"
    [IO.File]::WriteAllLines((Join-Path $output 'SHA256SUMS'), $checksums, [Text.UTF8Encoding]::new($false))
    Write-Host "Binaries and checksums: $output"
} finally {
    foreach ($name in $saved.Keys) {
        [Environment]::SetEnvironmentVariable($name, $saved[$name], 'Process')
    }
    Pop-Location
}
