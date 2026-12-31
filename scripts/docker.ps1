function Invoke-PsboxDocker {
    param(
        [string[]] $PowerShellArgs = @(),
        [string] $Repository = (Split-Path $PSScriptRoot -Parent)
    )

    $docker = Get-Command docker -ErrorAction SilentlyContinue
    if (-not $docker) {
        throw 'Docker was not found. Install Docker Desktop or Docker Engine and put docker on PATH.'
    }

    $dockerOS = & $docker info --format '{{.OSType}}' 2>$null
    if ($LASTEXITCODE -ne 0) {
        throw 'Docker is not reachable. Start Docker Desktop or Docker Engine and check your Docker context.'
    }
    if ($dockerOS -ne 'linux') {
        throw 'This task requires Linux containers. On Windows, switch Docker Desktop to Linux containers.'
    }

    & $docker build --tag psbox-dev:local --file (Join-Path $Repository 'Dockerfile') $Repository
    if ($LASTEXITCODE -ne 0) {
        throw 'The psbox development image could not be built.'
    }

    [string[]] $terminalArgs = if ($PowerShellArgs.Count -eq 0) { @('-it') } else { @() }
    & $docker run --rm @terminalArgs --workdir /workspace psbox-dev:local @PowerShellArgs
}

# Keep the function available to tests without starting a container.
if ($MyInvocation.InvocationName -ne '.') {
    $ErrorActionPreference = 'Stop'
    Set-StrictMode -Version Latest
    try {
        Invoke-PsboxDocker -PowerShellArgs $args
        exit $LASTEXITCODE
    } catch {
        Write-Error $_ -ErrorAction Continue
        exit 1
    }
}
