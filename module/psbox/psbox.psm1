param([Parameter(Mandatory)][string] $CliPath)
Set-StrictMode -Version Latest
if ($PSVersionTable.PSVersion -lt [version]'7.6' -or $PSVersionTable.PSVersion -ge [version]'8.0' -or $PSVersionTable.ContainsKey('PSPreReleaseLabel')) {
    throw 'psbox requires stable PowerShell >=7.6 and <8.0.'
}
$script:Cli = (Get-Item -LiteralPath $CliPath -ErrorAction Stop).FullName
if (-not [IO.File]::Exists($script:Cli)) { throw 'CliPath must be an executable file.' }

function Get-PsboxPlan {
    param([string] $Command, [string[]] $Arguments)
    $start = [Diagnostics.ProcessStartInfo]::new()
    $start.FileName = $script:Cli
    $start.UseShellExecute = $false
    $start.RedirectStandardOutput = $true
    $start.RedirectStandardError = $true
    $start.RedirectStandardInput = $true
    $start.StandardOutputEncoding = [Text.UTF8Encoding]::new($false, $true)
    $start.StandardErrorEncoding = [Text.UTF8Encoding]::new($false, $true)
    foreach ($argument in @('plan', '--json', '--', $Command) + $Arguments) {
        $start.ArgumentList.Add($argument)
    }
    $process = [Diagnostics.Process]::new()
    $process.StartInfo = $start
    try {
        [void] $process.Start()
        $process.StandardInput.Close()
        $outputTask = $process.StandardOutput.ReadToEndAsync()
        $errorTask = $process.StandardError.ReadToEndAsync()
        $process.WaitForExit()
        $json = $outputTask.GetAwaiter().GetResult()
        $diagnostic = $errorTask.GetAwaiter().GetResult()
        $code = $process.ExitCode
    } finally { $process.Dispose() }
    if ($code -ne 0) { throw "psbox plan refused execution (exit $code): $json $diagnostic" }
    if ($diagnostic.Length -ne 0) { throw 'Unexpected plan stderr.' }
    $plan = Microsoft.PowerShell.Utility\ConvertFrom-Json -InputObject $json -AsHashtable -ErrorAction Stop
    if ($plan -isnot [Collections.IDictionary]) { throw 'Plan must be a JSON object.' }
    foreach ($key in @('schema_version','ok','command','args','powershell','input_mode','explain','risk','requires_opt_in','blocked','caveats','error')) {
        if (-not $plan.Contains($key)) { throw "Missing plan field: $key" }
    }
    if (($plan.schema_version -isnot [long] -and $plan.schema_version -isnot [int]) -or $plan.schema_version -ne 1) { throw 'Unsupported plan schema.' }
    foreach ($key in @('ok','explain','requires_opt_in','blocked')) {
        if ($plan[$key] -isnot [bool]) { throw "Invalid plan boolean: $key" }
    }
    if (-not $plan.ok -or $plan.blocked -or $null -ne $plan.error) { throw 'Plan is not executable.' }
    foreach ($key in @('command','powershell','input_mode','risk')) {
        if ($plan[$key] -isnot [string]) { throw "Invalid plan string: $key" }
    }
    if ($plan.command -cne $Command -or [string]::IsNullOrWhiteSpace($plan.powershell)) { throw 'Plan command/source mismatch.' }
    if ($plan.input_mode -cnotin @('none','text') -or $plan.risk -cnotin @('read','destructive')) { throw 'Unknown plan input mode or risk.' }
    if (($Command -ceq 'rm') -ne ($plan.risk -ceq 'destructive') -or ($plan.requires_opt_in -and $plan.risk -cne 'destructive')) { throw 'Inconsistent plan risk.' }
    if ($Command -cin @('ls','find','which','rm') -and $plan.input_mode -cne 'none') { throw 'Invalid command input mode.' }
    foreach ($key in @('args','caveats')) {
        if ($plan[$key] -isnot [array]) { throw "Invalid plan array: $key" }
        foreach ($item in $plan[$key]) { if ($item -isnot [string]) { throw "Invalid plan array element: $key" } }
    }
    if ($plan.args.Count -ne $Arguments.Count) { throw 'Plan arguments mismatch.' }
    for ($i = 0; $i -lt $Arguments.Count; $i++) {
        if ($plan.args[$i] -cne $Arguments[$i]) { throw 'Plan arguments mismatch.' }
    }
    return $plan
}

# Fixed command names are inserted into a fixed wrapper template. User arguments
# never become PowerShell source; the CLI receives them via ArgumentList.
$script:Commands = [ordered]@{ls='Ls';grep='Grep';cat='Cat';head='Head';tail='Tail';find='Find';wc='Wc';which='Which';rm='Rm'}
foreach ($command in $script:Commands.Keys) {
    $body = @'
begin {
    $Arguments = [string[]] $args
    $ErrorActionPreference = 'Stop'
    $pipeline = $null
    $hasInput = $MyInvocation.ExpectingInput
    $plan = Get-PsboxPlan '__COMMAND__' $Arguments
    if (($plan.input_mode -ceq 'text') -ne $hasInput) { throw 'Pipeline input does not match the plan input mode.' }
    $operation = $ExecutionContext.SessionState.Module.NewBoundScriptBlock([scriptblock]::Create($plan.powershell))
    if ($plan.explain) { [Console]::Error.WriteLine("# -> $($plan.powershell)") }
    $pipeline = {
        & $operation | Microsoft.PowerShell.Core\ForEach-Object {
            if ($_ -isnot [string]) { throw 'Plan success output must be text.' }
            $_
        }
    }.GetSteppablePipeline()
    $pipeline.Begin($hasInput)
}
process {
    if ($hasInput) {
        if ($_ -isnot [string]) { throw 'psbox accepts only string pipeline input.' }
        $pipeline.Process($_)
    } else { $pipeline.Process() }
}
end { $pipeline.End() }
clean { if ($null -ne $pipeline) { $pipeline.Clean() } }
'@
    Set-Item -LiteralPath "Function:Invoke-Psbox$($script:Commands[$command])" -Value ($ExecutionContext.SessionState.Module.NewBoundScriptBlock([scriptblock]::Create($body.Replace('__COMMAND__', $command))))
}

$script:SavedAliases = @{}
function Restore-PsboxAliases {
    foreach ($name in $script:SavedAliases.Keys) {
        $current = Get-Alias -Name $name -Scope Global -ErrorAction SilentlyContinue
        $owned = "psbox\Invoke-Psbox$($script:Commands[$name])"
        if ($null -ne $current -and $current.Definition -cne $owned) { continue }
        $saved = $script:SavedAliases[$name]
        if ($null -eq $saved) { Remove-Alias -Name $name -Scope Global -Force -ErrorAction Stop }
        else { Set-Alias -Name $name -Value $saved.Definition -Option $saved.Options -Description $saved.Description -Scope Global -Force -ErrorAction Stop }
    }
}
try {
    foreach ($name in $script:Commands.Keys) {
        $existing = Get-Alias -Name $name -Scope Global -ErrorAction SilentlyContinue
        if ($null -ne $existing -and ($existing.Options -band ([Management.Automation.ScopedItemOptions]::Constant -bor [Management.Automation.ScopedItemOptions]::ReadOnly))) {
            throw "Alias $name is not writable."
        }
        if ($null -ne $existing -and $existing.Definition -like 'psbox\Invoke-Psbox*') { throw "Cannot recover original alias $name." }
        $script:SavedAliases[$name] = $existing
        Set-Alias -Name $name -Value "psbox\Invoke-Psbox$($script:Commands[$name])" -Scope Global -ErrorAction Stop
    }
} catch { Restore-PsboxAliases; throw }
$ExecutionContext.SessionState.Module.OnRemove = {
    foreach ($name in $script:SavedAliases.Keys) {
        $current = Get-Alias -Name $name -Scope Global -ErrorAction SilentlyContinue
        $owned = "psbox\Invoke-Psbox$($script:Commands[$name])"
        if ($null -ne $current -and $current.Definition -cne $owned) { continue }
        $saved = $script:SavedAliases[$name]
        if ($null -eq $saved) {
            Remove-Alias -Name $name -Scope Global -Force -ErrorAction SilentlyContinue
        } else {
            Set-Alias -Name $name -Value $saved.Definition -Option $saved.Options -Description $saved.Description -Scope Global -Force -ErrorAction Stop
        }
    }
}
Export-ModuleMember -Function ($script:Commands.Values | ForEach-Object { "Invoke-Psbox$_" })
