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

function Assert-Failure {
    param([scriptblock] $Action, [string] $Message)

    $caught = $null
    try { & $Action } catch { $caught = $_ }
    Assert-True ($null -ne $caught -and $caught.ToString() -like "*$Message*") "Expected failure containing '$Message', got '$caught'."
}

# Replace only the persistence boundary, keeping real Path parsing and updates.
# Neither the tests nor their cleanup write the operating system's user Path.
function Get-PsboxUserPath { return $script:userPathValue }
function Set-PsboxUserPath {
    param([string] $Value)
    $script:userPathValue = $Value
}

$originalLocalAppData = $env:LOCALAPPDATA
$originalProcessPath = $env:Path
$script:userPathValue = ''
$tempRoot = Join-Path ([IO.Path]::GetTempPath()) ("psbox-installer-" + [Guid]::NewGuid().ToString('N'))

try {
    New-Item -ItemType Directory -Path $tempRoot -Force | Out-Null
    $env:LOCALAPPDATA = $tempRoot

    $installDirectory = Get-PsboxInstallDirectory -LocalAppData $tempRoot
    Assert-True ($installDirectory -eq (Join-Path $tempRoot 'psbox\bin')) 'Install directory was not resolved under LOCALAPPDATA.'

    Set-PsboxUserPath -Value 'C:\Existing;C:\Other'
    $env:Path = 'C:\Existing;C:\Other'
    Add-PsboxPathEntry -InstallDirectory $installDirectory
    $afterFirstAdd = Get-PsboxUserPath
    Assert-True ($afterFirstAdd -split ';' -contains $installDirectory) 'Install directory was not added to the user Path.'
    Assert-True ($env:Path -split ';' -contains $installDirectory) 'Install directory was not added to the process Path.'

    Add-PsboxPathEntry -InstallDirectory $installDirectory
    $afterSecondAdd = Get-PsboxUserPath
    Assert-True ((@($afterSecondAdd -split ';' | Where-Object { [string]::Equals($_, $installDirectory, [StringComparison]::OrdinalIgnoreCase) })).Count -eq 1) 'Install directory was duplicated in the user Path.'

    Remove-PsboxPathEntry -InstallDirectory $installDirectory
    $afterRemoval = Get-PsboxUserPath
    Assert-False ($afterRemoval -split ';' -contains $installDirectory) 'Install directory was not removed from the user Path.'
    Assert-False ($env:Path -split ';' -contains $installDirectory) 'Install directory was not removed from the process Path.'
    Assert-True ($afterRemoval -eq 'C:\Existing;C:\Other') 'Removing psbox changed unrelated user Path entries.'
    Assert-True ($env:Path -eq 'C:\Existing;C:\Other') 'Removing psbox changed unrelated process Path entries.'

    Set-PsboxUserPath -Value " ; C:\Existing\;C:\Other; "
    Assert-True (Test-PsboxPathEntry -PathEntry 'c:\existing' -Entries @(Get-PsboxUserPathEntries)) 'Path matching did not ignore case, whitespace, and trailing separators.'
    Assert-False (Test-PsboxPathEntry -PathEntry 'C:\Exist' -Entries @(Get-PsboxUserPathEntries)) 'Path matching accepted a partial entry.'

    Set-PsboxUserPath -Value ''
    $env:Path = ''
    Add-PsboxPathEntry -InstallDirectory $installDirectory
    Assert-True ((Get-PsboxUserPath) -eq $installDirectory) 'Adding to an empty user Path failed.'
    Remove-PsboxPathEntry -InstallDirectory $installDirectory
    Assert-True ([string]::IsNullOrEmpty((Get-PsboxUserPath))) 'Removing the only user Path entry failed.'
    Assert-True ([string]::IsNullOrEmpty($env:Path)) 'Removing the only process Path entry failed.'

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
    Assert-Failure { Resolve-PsboxAsset -Release $release -Architecture 'unsupported' } 'No Windows unsupported binary'
    $duplicateRelease = [pscustomobject]@{ assets = @($release.assets[0], $release.assets[0]) }
    Assert-Failure { Resolve-PsboxAsset -Release $duplicateRelease -Architecture 'amd64' } 'Multiple Windows amd64 binaries'

    $appDirectory = Get-PsboxAppDirectory -LocalAppData $tempRoot
    $testBin = Join-Path $appDirectory 'bin'
    New-Item -ItemType Directory -Path $testBin -Force | Out-Null
    Set-Content -LiteralPath (Join-Path $testBin 'psbox.exe') -Value 'test'
    Set-PsboxUserPath -Value "C:\Existing;$testBin"
    $env:Path = "C:\Existing;$testBin"
    if ($IsWindows) {
        Uninstall-Psbox -LocalAppDataOverride $tempRoot
        Assert-False (Test-Path -LiteralPath $appDirectory) 'Uninstaller did not remove the app directory.'
        Assert-True ((Get-PsboxUserPath) -eq 'C:\Existing') 'Uninstaller did not preserve unrelated user Path entries.'
        Assert-True ($env:Path -eq 'C:\Existing') 'Uninstaller did not preserve unrelated process Path entries.'
    } else {
        Assert-Failure { Install-Psbox -LocalAppDataOverride $tempRoot } 'installation is supported only on Windows'
        Assert-Failure { Uninstall-Psbox -LocalAppDataOverride $tempRoot } 'uninstallation is supported only on Windows'
        Assert-True (Test-Path -LiteralPath $appDirectory) 'Rejected uninstall modified the app directory.'
        Assert-True ((Get-PsboxUserPath) -eq "C:\Existing;$testBin") 'Rejected uninstall modified the user Path.'
        Assert-True ($env:Path -eq "C:\Existing;$testBin") 'Rejected uninstall modified the process Path.'
        Write-Host 'SKIP: Windows uninstall integration; platform rejection was verified instead.'
    }

    Write-Host 'Installer tests passed (user Path persistence is simulated).'
} finally {
    $env:LOCALAPPDATA = $originalLocalAppData
    $env:Path = $originalProcessPath
    if (Test-Path -LiteralPath $tempRoot) {
        Remove-Item -LiteralPath $tempRoot -Recurse -Force
    }
}
