#requires -Version 7.0
$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest

. (Join-Path $PSScriptRoot 'install.ps1')
. (Join-Path $PSScriptRoot 'uninstall.ps1')

function Assert-True {
    param([bool] $Value, [string] $Message)
    if (-not $Value) {
        throw $Message
    }
}

function Assert-False {
    param([bool] $Value, [string] $Message)
    if ($Value) {
        throw $Message
    }
}

$originalLocalAppData = $env:LOCALAPPDATA
$originalUserPath = [Environment]::GetEnvironmentVariable('Path', 'User')
$originalProcessPath = $env:Path
$tempRoot = Join-Path ([IO.Path]::GetTempPath()) ("psbox-installer-" + [Guid]::NewGuid().ToString('N'))

try {
    New-Item -ItemType Directory -Path $tempRoot -Force | Out-Null
    $env:LOCALAPPDATA = $tempRoot

    $installDirectory = Get-PsboxInstallDirectory -LocalAppData $tempRoot
    Assert-True ($installDirectory -eq (Join-Path $tempRoot 'psbox\bin')) 'Install directory was not resolved under LOCALAPPDATA.'

    [Environment]::SetEnvironmentVariable('Path', 'C:\Existing;C:\Other', 'User')
    $env:Path = 'C:\Existing;C:\Other'
    Add-PsboxPathEntry -InstallDirectory $installDirectory
    $afterFirstAdd = [Environment]::GetEnvironmentVariable('Path', 'User')
    Assert-True ($afterFirstAdd -split ';' -contains $installDirectory) 'Install directory was not added to the user Path.'
    Assert-True ($env:Path -split ';' -contains $installDirectory) 'Install directory was not added to the process Path.'

    Add-PsboxPathEntry -InstallDirectory $installDirectory
    $afterSecondAdd = [Environment]::GetEnvironmentVariable('Path', 'User')
    Assert-True ((@($afterSecondAdd -split ';' | Where-Object { [string]::Equals($_, $installDirectory, [StringComparison]::OrdinalIgnoreCase) })).Count -eq 1) 'Install directory was duplicated in the user Path.'

    Remove-PsboxPathEntry -InstallDirectory $installDirectory
    $afterRemoval = [Environment]::GetEnvironmentVariable('Path', 'User')
    Assert-False ($afterRemoval -split ';' -contains $installDirectory) 'Install directory was not removed from the user Path.'
    Assert-False ($env:Path -split ';' -contains $installDirectory) 'Install directory was not removed from the process Path.'

    $release = [pscustomobject]@{
        assets = @(
            [pscustomobject]@{ name = 'psbox_0.0.1_windows_amd64.exe'; browser_download_url = 'https://example.test/amd64.exe' },
            [pscustomobject]@{ name = 'psbox_0.0.1_windows_arm64.exe'; browser_download_url = 'https://example.test/arm64.exe' },
            [pscustomobject]@{ name = 'SHA256SUMS'; browser_download_url = 'https://example.test/SHA256SUMS' }
        )
    }
    $amd64 = Resolve-PsboxAsset -Release $release -Architecture 'amd64'
    Assert-True ($amd64.browser_download_url -eq 'https://example.test/amd64.exe') 'amd64 asset resolution failed.'
    $arm64 = Resolve-PsboxAsset -Release $release -Architecture 'arm64'
    Assert-True ($arm64.browser_download_url -eq 'https://example.test/arm64.exe') 'arm64 asset resolution failed.'

    $appDirectory = Get-PsboxAppDirectory -LocalAppData $tempRoot
    $testBin = Join-Path $appDirectory 'bin'
    New-Item -ItemType Directory -Path $testBin -Force | Out-Null
    Set-Content -LiteralPath (Join-Path $testBin 'psbox.exe') -Value 'test'
    [Environment]::SetEnvironmentVariable('Path', "C:\Existing;$testBin", 'User')
    $env:Path = "C:\Existing;$testBin"
    Uninstall-Psbox -LocalAppDataOverride $tempRoot
    Assert-False (Test-Path -LiteralPath $appDirectory) 'Uninstaller did not remove the app directory.'
    Assert-False ([Environment]::GetEnvironmentVariable('Path', 'User') -split ';' -contains $testBin) 'Uninstaller did not remove the user Path entry.'

    Write-Host 'Installer tests passed (8 scenarios).'
} finally {
    [Environment]::SetEnvironmentVariable('Path', $originalUserPath, 'User')
    $env:LOCALAPPDATA = $originalLocalAppData
    $env:Path = $originalProcessPath
    if (Test-Path -LiteralPath $tempRoot) {
        Remove-Item -LiteralPath $tempRoot -Recurse -Force
    }
}
