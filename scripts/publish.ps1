$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest

$root = Split-Path $PSScriptRoot -Parent
Push-Location $root
try {
    $versionOutput = & go run ./cmd/psbox version
    if ($LASTEXITCODE -ne 0 -or $versionOutput -notmatch '^psbox (\d+\.\d+\.\d+)$') {
        throw 'Could not determine the psbox version.'
    }
    $version = $Matches[1]
    $reference = "ghcr.io/urchin-hat/psbox:$version"
    Set-Location (Join-Path $root "dist/$version")
    $files = @()
    foreach ($line in Get-Content -LiteralPath 'SHA256SUMS') {
        if ($line -notmatch '^([a-f0-9]{64})  (psbox_[0-9.]+_(windows|linux)_(amd64|arm64)(\.exe)?)$') {
            throw 'Invalid checksum entry.'
        }
        $expected = $Matches[1]
        $filename = $Matches[2]
        if ((Get-FileHash -Algorithm SHA256 -LiteralPath $filename).Hash.ToLowerInvariant() -ne $expected) {
            throw "Checksum mismatch: $filename"
        }
        $files += "${filename}:application/octet-stream"
    }
    if ($files.Count -ne 4) {
        throw 'Expected four Windows/Linux binaries.'
    }
    & oras push $reference --artifact-type 'application/vnd.psbox.binaries.v1' `
        --annotation 'org.opencontainers.image.source=https://github.com/urchin-hat/psbox' `
        --annotation "org.opencontainers.image.version=$version" `
        @files 'SHA256SUMS:text/plain'
    if ($LASTEXITCODE -ne 0) {
        throw 'Publish failed. Authenticate with oras login ghcr.io using a token with write:packages.'
    }
} finally {
    Pop-Location
}
