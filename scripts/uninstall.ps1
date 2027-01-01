#requires -Version 7.0
$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest

$AppName = 'psbox'

function Get-PsboxAppDirectory {
    param([string] $LocalAppData)

    if (-not $LocalAppData) {
        throw 'LOCALAPPDATA is not set.'
    }
    return Join-Path $LocalAppData $AppName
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

function Remove-PsboxPathEntry {
    param([string] $InstallDirectory)

    $entries = @(Get-PsboxUserPathEntries | Where-Object {
        -not (Test-PsboxPathEntry -PathEntry $_ -Entries @($InstallDirectory))
    })
    Set-PsboxUserPath -Value (($entries | Where-Object { $_ }) -join ';')

    $processEntries = @($env:Path -split ';' | Where-Object { $_ } | Where-Object {
        -not (Test-PsboxPathEntry -PathEntry $_ -Entries @($InstallDirectory))
    })
    $env:Path = ($processEntries -join ';')
}

function Uninstall-Psbox {
    param(
        [string] $LocalAppDataOverride
    )

    if (-not $IsWindows) {
        throw 'psbox uninstallation is supported only on Windows.'
    }

    $localAppData = if ($LocalAppDataOverride) { $LocalAppDataOverride } else { $env:LOCALAPPDATA }
    $appDirectory = Get-PsboxAppDirectory -LocalAppData $localAppData
    $installDirectory = Join-Path $appDirectory 'bin'

    Remove-PsboxPathEntry -InstallDirectory $installDirectory
    if (Test-Path -LiteralPath $appDirectory) {
        Remove-Item -LiteralPath $appDirectory -Recurse -Force
        Write-Host "Removed $appDirectory"
    } else {
        Write-Host "$appDirectory was not found."
    }
    Write-Host "Removed $AppName from the user Path."
}

if ($MyInvocation.InvocationName -ne '.') {
    Uninstall-Psbox
}
