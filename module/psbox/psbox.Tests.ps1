$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest
$root = [IO.Path]::GetFullPath((Join-Path $PSScriptRoot '../..'))
$temp = Join-Path ([IO.Path]::GetTempPath()) ([guid]::NewGuid().ToString())
[void] [IO.Directory]::CreateDirectory($temp)
$oldPlan = $env:PSBOX_TEST_PLAN
$oldCode = $env:PSBOX_TEST_CODE
$oldArgs = $env:PSBOX_TEST_ARGS
function Assert-True($Value, [string] $Message) { if (-not $Value) { throw $Message } }
function Assert-Failure([scriptblock] $Action) {
    $caught = $false
    try { & $Action } catch { $caught = $true }
    Assert-True $caught 'Expected rejection.'
}
function Get-AliasSnapshot {
    param([string[]] $Names)
    $snapshot = @{}
    foreach ($name in $Names) {
        $alias = Get-Alias $name -Scope Global -ErrorAction SilentlyContinue
        if ($null -eq $alias) {
            $snapshot[$name] = $null
        } else {
            $snapshot[$name] = [PSCustomObject]@{
                Definition = $alias.Definition
                Options = $alias.Options
                Description = $alias.Description
                Module = $alias.Module
            }
        }
    }
    return $snapshot
}
function Set-Plan($Plan) { [IO.File]::WriteAllText($env:PSBOX_TEST_PLAN, (ConvertTo-Json -Depth 10 -Compress -InputObject $Plan)) }
function New-Plan {
    return @{ schema_version=1;ok=$true;powershell="'executed'";input_mode='none';explain=$false;risk='read';requires_opt_in=$false;blocked=$false;caveats=@();error=$null }
}
try {
    # A real native process exercises ArgumentList and exit-code handling. The
    # fixture fills only command/args; tests supply all other envelope fields.
    $fixtureSource = Join-Path $temp 'main.go'
    [IO.File]::WriteAllText($fixtureSource, @'
package main
import("encoding/json";"os";"strconv")
func main(){captured,_:=json.Marshal(os.Args[1:]);os.WriteFile(os.Getenv("PSBOX_TEST_ARGS"),captured,0600);data,_:=os.ReadFile(os.Getenv("PSBOX_TEST_PLAN"));var p map[string]json.RawMessage;if json.Unmarshal(data,&p)!=nil {os.Stdout.Write(data);return};if _,ok:=p["command"];!ok {p["command"],_=json.Marshal(os.Args[4])};if _,ok:=p["args"];!ok {p["args"],_=json.Marshal(os.Args[5:])};json.NewEncoder(os.Stdout).Encode(p);code,_:=strconv.Atoi(os.Getenv("PSBOX_TEST_CODE"));os.Exit(code)}
'@)
    $fixture = Join-Path $temp $(if ($IsWindows) { 'fixture.exe' } else { 'fixture' })
    & go build -o $fixture $fixtureSource
    if ($LASTEXITCODE -ne 0) { throw 'Fixture build failed.' }
    $env:PSBOX_TEST_PLAN = Join-Path $temp 'plan.json'
    $env:PSBOX_TEST_CODE = '0'
    $env:PSBOX_TEST_ARGS = Join-Path $temp 'args.json'
    $before = Get-AliasSnapshot @('ls','grep','cat','head','tail','find','wc','which','rm')
    Import-Module (Join-Path $PSScriptRoot 'psbox.psd1') -ArgumentList $fixture
    Set-Plan (New-Plan)
    $result = ls -la '' '日本語' '$HOME' "a'b" '‘’‚‛' "line1`nline2" 'C:\a b\x' '\\server\share\x'
    Assert-True ($result -ceq 'executed') 'Argument forwarding or execution failed.'
    $success = $?
    Assert-True $success 'Success status failed.'
    $plan = New-Plan; $plan.explain = $true; Set-Plan $plan
    $originalError = [Console]::Error
    $captured = [IO.StringWriter]::new()
    try {
        [Console]::SetError($captured)
        $value = ls
        Assert-True ($value -ceq 'executed' -and $captured.ToString().Contains("# -> 'executed'")) 'Explanation polluted output or was missing.'
        $captured.GetStringBuilder().Clear() | Out-Null
        Set-Plan (New-Plan)
        $value = ls
        Assert-True ($captured.ToString() -ceq '') 'Explanation suppression failed.'
    } finally { [Console]::SetError($originalError); $captured.Dispose() }
    Assert-True ((grep -i -v 'pattern') -ceq 'executed') 'Bash flags collided with PowerShell parameters.'
    $forwarded = ConvertFrom-Json ([IO.File]::ReadAllText($env:PSBOX_TEST_ARGS))
    Assert-True (($forwarded -join '|') -ceq 'plan|--json|--|grep|-i|-v|pattern') 'Original Bash flags were not forwarded.'
    foreach ($field in @('schema_version','ok','powershell','input_mode','explain','risk','requires_opt_in','blocked','caveats','error')) {
        $plan = New-Plan; $plan.Remove($field); Set-Plan $plan
        Assert-Failure { ls }
    }
    foreach ($change in @(
        @{schema_version=2}, @{schema_version=1.0}, @{ok='true'}, @{blocked=$true}, @{error=@{code='usage';message='bad'}},
        @{risk='unknown'}, @{risk='destructive'}, @{input_mode='unknown'}, @{args=@('wrong')}, @{command='cat'},
        @{args='x'}, @{args=@(1)}, @{caveats=@(1)}, @{explain=1}, @{requires_opt_in='false'}, @{powershell=$null}, @{powershell=''}
    )) {
        $plan = New-Plan
        foreach ($key in $change.Keys) { $plan[$key] = $change[$key] }
        Set-Plan $plan
        Assert-Failure { ls }
    }
    [IO.File]::WriteAllText($env:PSBOX_TEST_PLAN, '{')
    Assert-Failure { ls }
    Set-Plan (New-Plan)
    $env:PSBOX_TEST_CODE = '3'
    Assert-Failure { ls }
    $env:PSBOX_TEST_CODE = '0'
    $plan = New-Plan; $plan.input_mode = 'text'; $plan.powershell = '$input | Microsoft.PowerShell.Core\ForEach-Object { $_ }'; Set-Plan $plan
    $result = @('a', '', '日本語') | cat
    Assert-True ($result.Count -eq 3 -and $result[1] -ceq '' -and $result[2] -ceq '日本語') 'Streaming input failed.'
    Assert-Failure { cat }
    Assert-Failure { 1 | cat }
    Set-Plan (New-Plan)
    Assert-Failure { 'unexpected' | ls }
    $plan = New-Plan; $plan.powershell = "throw 'execution failed'"; Set-Plan $plan
    Assert-Failure { ls }
    $plan = New-Plan; $plan.powershell = "Microsoft.PowerShell.Utility\Write-Error 'operation error'"; Set-Plan $plan
    Assert-Failure { ls }
    $plan = New-Plan; $plan.input_mode = 'text'
    $plan.powershell = 'process { $_ }'
    Set-Plan $plan
    $result = 1..100 | ForEach-Object { [string] $_ } | cat | Select-Object -First 1
    Assert-True ($result -ceq '1') 'Early pipeline stop failed.'
    $plan = New-Plan; $plan.powershell = "'still alive'"; Set-Plan $plan
    Assert-True ((ls) -ceq 'still alive') 'Session did not recover after failure/early stop.'
    $marker = Join-Path $temp 'must-not-execute'
    $plan = New-Plan
    $plan.risk = 'destructive'; $plan.requires_opt_in = $true; $plan.blocked = $true
    $plan.powershell = "[IO.File]::WriteAllText('$marker', 'bad')"
    Set-Plan $plan
    Assert-Failure { rm -rf 'not-a-real-target' }
    Assert-True (-not [IO.File]::Exists($marker)) 'Blocked plan executed.'
    $plan = New-Plan; $plan.powershell = '123'; Set-Plan $plan
    Assert-Failure { ls }
    $plan = New-Plan; $plan.extra = 'ignored'; Set-Plan $plan
    Assert-True ((ls) -ceq 'executed') 'Additional JSON field rejected.'
    Remove-Module psbox
    foreach ($name in $before.Keys) {
        $after = Get-Alias $name -Scope Global -ErrorAction SilentlyContinue
        if ($null -eq $before[$name]) { Assert-True ($null -eq $after) "Alias $name leaked after module removal." }
        else {
            Assert-True ($null -ne $after) "Alias $name was removed after module removal."
            Assert-True ($after.Definition -ceq $before[$name].Definition -and $after.Options -eq $before[$name].Options -and $after.Description -ceq $before[$name].Description -and [object]::ReferenceEquals($after.Module, $before[$name].Module)) "Alias $name was not restored after module removal."
        }
    }
    Import-Module (Join-Path $PSScriptRoot 'psbox.psd1') -ArgumentList $fixture
    Set-Alias ls Get-Location -Scope Global
    Remove-Module psbox
    Assert-True ((Get-Alias ls).Definition -ceq 'Get-Location') 'User alias change was overwritten.'
    Remove-Alias ls -Scope Global
    if ($null -ne $before.ls) { Set-Alias ls $before.ls.Definition -Option $before.ls.Options -Description $before.ls.Description -Scope Global }
    foreach ($name in $before.Keys) {
        $after = Get-Alias $name -Scope Global -ErrorAction SilentlyContinue
        if ($null -eq $before[$name]) { Assert-True ($null -eq $after) "Alias $name leaked." }
        else {
            Assert-True ($null -ne $after) "Alias $name was removed."
            Assert-True ($after.Definition -ceq $before[$name].Definition -and $after.Options -eq $before[$name].Options -and $after.Description -ceq $before[$name].Description) "Alias $name not restored."
        }
    }
    # Failure after several aliases were installed must roll those back.
    Set-Alias tail Get-Content -Option ReadOnly -Scope Global
    Assert-Failure { Import-Module (Join-Path $PSScriptRoot 'psbox.psd1') -ArgumentList $fixture }
    foreach ($name in @('ls','grep','cat','head')) {
        $after = Get-Alias $name -Scope Global -ErrorAction SilentlyContinue
        if ($null -eq $before[$name]) { Assert-True ($null -eq $after) 'Partial alias installation leaked.' }
        else {
            Assert-True ($null -ne $after) "Partial alias $name was removed."
            Assert-True ($after.Definition -ceq $before[$name].Definition -and [object]::ReferenceEquals($after.Module, $before[$name].Module)) 'Partial alias installation not restored.'
        }
    }
    Assert-True ((Get-Alias tail).Definition -ceq 'Get-Content') 'ReadOnly alias changed.'
    Remove-Alias tail -Scope Global -Force
    if ($null -ne $before.tail) { Set-Alias tail $before.tail.Definition -Option $before.tail.Options -Description $before.tail.Description -Scope Global }
    Set-Plan (New-Plan)
    Import-Module (Join-Path $PSScriptRoot 'psbox.psd1') -ArgumentList $fixture
    Import-Module (Join-Path $PSScriptRoot 'psbox.psd1') -ArgumentList $fixture -Force
    Assert-True ((ls) -ceq 'executed') 'Force reload failed.'
    Remove-Module psbox
    Get-ChildItem -LiteralPath $temp | Out-Null
    'PowerShell shim tests passed.'
} finally {
    Remove-Module psbox -ErrorAction SilentlyContinue
    $env:PSBOX_TEST_PLAN = $oldPlan
    $env:PSBOX_TEST_CODE = $oldCode
    $env:PSBOX_TEST_ARGS = $oldArgs
    # Only the explicitly created test directory is removed.
    [IO.Directory]::Delete($temp, $true)
}
