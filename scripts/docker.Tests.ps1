$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest
. (Join-Path $PSScriptRoot 'docker.ps1')

# Simulate Docker at the command boundary; these tests never start containers.
function docker {
    $script:calls.Add(@($args))
    switch ($args[0]) {
        'info' {
            $global:LASTEXITCODE = $script:infoExit
            Write-Output $script:dockerOS
        }
        'build' { $global:LASTEXITCODE = $script:buildExit }
        'run' { $global:LASTEXITCODE = $script:runExit }
        default { throw "Unexpected Docker command: $($args[0])" }
    }
}

function Reset-Docker {
    $script:calls = [Collections.Generic.List[object]]::new()
    $script:dockerOS = 'linux'
    $script:infoExit = 0
    $script:buildExit = 0
    $script:runExit = 0
}

function Assert-Failure {
    param([scriptblock] $Action, [string] $Message)
    $caught = $null
    try { & $Action } catch { $caught = $_ }
    if (-not $caught -or $caught.ToString() -notlike "*$Message*") {
        throw "Expected failure containing '$Message', got '$caught'."
    }
}

Reset-Docker
$repository = Join-Path ([IO.Path]::GetTempPath()) 'psbox 空白 path'
Invoke-PsboxDocker -Repository $repository
if ($calls.Count -ne 3 -or $calls[1][-1] -ne $repository -or $calls[2] -notcontains '-it' -or $calls[2] -notcontains '--rm') {
    throw "Interactive launch or repository path forwarding failed: $($calls | ConvertTo-Json -Depth 5 -Compress)"
}

Reset-Docker
$command = 'Write-Output ''$HOME; 日本語 "quoted"''; exit 37'
$script:runExit = 37
Invoke-PsboxDocker -Repository $repository -PowerShellArgs @('-Command', $command)
if ($LASTEXITCODE -ne 37 -or $calls[2] -contains '-it' -or $calls[2][-1] -cne $command -or $calls[2][-2] -ne '-Command') {
    throw 'Non-interactive arguments or exit code forwarding failed.'
}

Reset-Docker
$script:infoExit = 1
Assert-Failure { Invoke-PsboxDocker } 'Docker is not reachable'
if ($calls.Count -ne 1) { throw 'Docker must not build after an info failure.' }

Reset-Docker
$script:dockerOS = 'windows'
Assert-Failure { Invoke-PsboxDocker } 'requires Linux containers'
if ($calls.Count -ne 1) { throw 'Docker must not build with Windows containers.' }

Reset-Docker
$script:buildExit = 1
Assert-Failure { Invoke-PsboxDocker } 'could not be built'
if ($calls.Count -ne 2) { throw 'Docker must not run after a build failure.' }

Reset-Docker
function Get-Command { return $null }
try {
    Assert-Failure { Invoke-PsboxDocker } 'Docker was not found'
    if ($calls.Count -ne 0) { throw 'Docker must not be called when missing.' }
} finally {
    Remove-Item Function:\Get-Command
}

Write-Host 'Docker launcher tests passed (6 scenarios).'
