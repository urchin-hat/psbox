#requires -Version 7.0
$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest

$AppName = 'psbox'
$ExeName = 'psbox.exe'
$ReleaseApiUrl = 'https://api.github.com/repos/urchin-hat/psbox/releases/latest'

function Get-PsboxInstallDirectory {
    param([string] $LocalAppData)

    if (-not $LocalAppData) {
        throw 'LOCALAPPDATA is not set.'
    }
    return Join-Path $LocalAppData "$AppName\bin"
}

function Get-PsboxUserPath {
    return [Environment]::GetEnvironmentVariable('Path', 'User')
}

function Set-PsboxUserPath {
    param([string] $Value)

    [Environment]::SetEnvironmentVariable('Path', $Value, 'User')
}

function Get-PsboxUserPathEntries {
    $pathValue = Get-PsboxUserPath
    if (-not $pathValue) {
        return @()
    }
    return @($pathValue -split ';' | Where-Object { $_ } | ForEach-Object { $_.Trim().TrimEnd('\') })
}

function Test-PsboxPathEntry {
    param([string] $PathEntry, [string[]] $Entries)

    $normalized = $PathEntry.Trim().TrimEnd('\')
    foreach ($entry in $Entries) {
        if ([string]::Equals($entry, $normalized, [StringComparison]::OrdinalIgnoreCase)) {
            return $true
        }
    }
    return $false
}

function Add-PsboxPathEntry {
    param([string] $InstallDirectory)

    $entries = @(Get-PsboxUserPathEntries)
    if (-not (Test-PsboxPathEntry -PathEntry $InstallDirectory -Entries $entries)) {
        $entries += $InstallDirectory
    }
    Set-PsboxUserPath -Value (($entries | Where-Object { $_ }) -join ';')

    $processEntries = @($env:Path -split ';' | Where-Object { $_ })
    if (-not (Test-PsboxPathEntry -PathEntry $InstallDirectory -Entries $processEntries)) {
        $env:Path = (($processEntries + $InstallDirectory) -join ';')
    }
}

function Resolve-PsboxAsset {
    param(
        [Parameter(Mandatory)]
        [object] $Release,
        [Parameter(Mandatory)]
        [string] $Architecture
    )

    $pattern = "^${AppName}_[0-9]+\.[0-9]+\.[0-9]+_windows_${Architecture}\.exe$"
    $asset = @($Release.assets | Where-Object { $_.name -match $pattern })
    if ($asset.Count -eq 0) {
        throw "No Windows $Architecture binary was found in the latest psbox release."
    }
    if ($asset.Count -gt 1) {
        throw "Multiple Windows $Architecture binaries were found in the latest psbox release."
    }
    return $asset[0]
}

function Get-PsboxArchitecture {
    $architecture = [Runtime.InteropServices.RuntimeInformation]::OSArchitecture
    switch ($architecture) {
        ([Runtime.InteropServices.Architecture]::X64) { return 'amd64' }
        ([Runtime.InteropServices.Architecture]::Arm64) { return 'arm64' }
        default { throw "Unsupported Windows architecture: $architecture" }
    }
}

function Install-Psbox {
    param(
        [string] $ReleaseApiUrlOverride = $ReleaseApiUrl,
        [string] $LocalAppDataOverride,
        [string] $ArchitectureOverride
    )

    if (-not $IsWindows) {
        throw 'psbox installation is supported only on Windows.'
    }

    $localAppData = if ($LocalAppDataOverride) { $LocalAppDataOverride } else { $env:LOCALAPPDATA }
    $installDirectory = Get-PsboxInstallDirectory -LocalAppData $localAppData
    $architecture = if ($ArchitectureOverride) { $ArchitectureOverride } else { Get-PsboxArchitecture }

    $release = Invoke-RestMethod -Uri $ReleaseApiUrlOverride -Method Get
    $asset = Resolve-PsboxAsset -Release $release -Architecture $architecture

    New-Item -ItemType Directory -Path $installDirectory -Force | Out-Null
    $temporaryFile = Join-Path $installDirectory ".${ExeName}.download"
    $destination = Join-Path $installDirectory $ExeName

    try {
        Invoke-WebRequest -Uri $asset.browser_download_url -OutFile $temporaryFile
        if (-not (Test-Path -LiteralPath $temporaryFile -PathType Leaf)) {
            throw 'The downloaded binary was not created.'
        }
        Move-Item -LiteralPath $temporaryFile -Destination $destination -Force
    } finally {
        if (Test-Path -LiteralPath $temporaryFile -PathType Leaf) {
            Remove-Item -LiteralPath $temporaryFile -Force
        }
    }

    Add-PsboxPathEntry -InstallDirectory $installDirectory
    Write-Host "Installed $AppName to $destination"
    Write-Host "The $AppName directory was added to the user Path."
}

if ($MyInvocation.InvocationName -ne '.') {
    Install-Psbox
}
