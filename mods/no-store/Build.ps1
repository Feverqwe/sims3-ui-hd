[CmdletBinding()]
param(
    [Parameter(Mandatory = $true)] [string] $Game,
    [Parameter(Mandatory = $true)] [string] $Cecil,
    [Parameter(Mandatory = $true)] [string] $DBPFLibrary,
    [Parameter(Mandatory = $true)] [string] $Output,
    [string] $UIOverride,
    [string] $GameplayOverride
)

$ErrorActionPreference = 'Stop'
$Game = (Resolve-Path -LiteralPath $Game).Path
$Output = $ExecutionContext.SessionState.Path.GetUnresolvedProviderPathFromPSPath($Output)
if (Test-Path -LiteralPath $Output) { throw 'Choose a new output path.' }
$bin = Join-Path $Game 'Game\Bin'
$version = Get-Content -LiteralPath (Join-Path $bin 'skuversion.txt')
if (-not ($version -match '^GameVersion\s*=\s*1\.67\.2\.024037\s*$')) {
    throw 'No Store requires The Sims 3 Steam 1.67.2.024037.'
}

$Cecil = (Resolve-Path -LiteralPath $Cecil).Path
$null = [Reflection.Assembly]::LoadFrom($Cecil)
foreach ($name in 'System.Custom', 's3pi.Interfaces', 's3pi.Package', 's3pi.WrapperDealer', 's3pi.ScriptResource') {
    $library = (Resolve-Path -LiteralPath (Join-Path $DBPFLibrary "$name.dll")).Path
    $null = [Reflection.Assembly]::LoadFrom($library)
}
Add-Type -Path (Join-Path $PSScriptRoot 'NoStorePatcher.cs') -ReferencedAssemblies $Cecil, 'System.Core.dll'

function Get-ScriptKey($package, [string] $instance) {
    $keys = @($package.GetResourceList | Where-Object {
        $_.ResourceType -eq 0x073faa07 -and $_.ResourceGroup -eq 0 -and $_.Instance.ToString('X16') -eq $instance
    })
    if ($keys.Count -ne 1) { throw "Expected one S3SA resource with instance $instance." }
    $keys[0]
}

function Add-PatchedAssembly($source, $delta, $reader, [string] $instance, [scriptblock] $patch) {
    $key = Get-ScriptKey $source $instance
    $wrapper = [s3pi.WrapperDealer.WrapperDealer]::GetResource(1, $source, $key)
    $assembly = [Mono.Cecil.AssemblyDefinition]::ReadAssembly($wrapper.Assembly.BaseStream, $reader)
    $updated = [IO.MemoryStream]::new()
    try {
        & $patch $assembly
        $assembly.Write($updated)
        $updated.Position = 0
        $wrapper.Assembly = [IO.BinaryReader]::new($updated)
        $null = $delta.AddResource($key, $wrapper.Stream, $false)
        [Convert]::ToBase64String($updated.ToArray())
    } finally {
        $assembly.Dispose()
        $updated.Dispose()
    }
}

$gameplay = Join-Path $bin 'gameplay.package'
$uiSource = $gameplay
if ($UIOverride) { $uiSource = (Resolve-Path -LiteralPath $UIOverride).Path }
$systemsSource = $gameplay
if ($GameplayOverride) { $systemsSource = (Resolve-Path -LiteralPath $GameplayOverride).Path }
$staged = $Output + '.' + [Guid]::NewGuid().ToString('N') + '.tmp'
$stock = [s3pi.Package.Package]::OpenPackage(1, $gameplay, $false)
$delta = $null
$ui = $stock
$systems = $stock
$resolver = [NoStoreAssemblyResolver]::new()
$reader = [Mono.Cecil.ReaderParameters]::new()
$reader.AssemblyResolver = $resolver
try {
    if ($uiSource -ne $gameplay) { $ui = [s3pi.Package.Package]::OpenPackage(1, $uiSource, $false) }
    if ($systemsSource -ne $gameplay) { $systems = [s3pi.Package.Package]::OpenPackage(1, $systemsSource, $false) }
    foreach ($archive in 'gameplay.package', 'scripts.package', 'simcore.package') {
        $references = [s3pi.Package.Package]::OpenPackage(1, (Join-Path $bin $archive), $false)
        try {
            foreach ($key in $references.GetResourceList) {
                if ($key.ResourceType -ne 0x073faa07) { continue }
                $wrapper = [s3pi.WrapperDealer.WrapperDealer]::GetResource(1, $references, $key)
                $resolver.AddReference($wrapper.Assembly.BaseStream)
            }
        } finally {
            [s3pi.Package.Package]::ClosePackage(1, $references)
        }
    }
    $delta = [s3pi.Package.Package]::NewPackage(1)
    $expected = @{
        'F7C3ADE896D4E765' = Add-PatchedAssembly $ui $delta $reader 'F7C3ADE896D4E765' { param($assembly) [NoStorePatcher]::PatchUI($assembly) }
        '03D6C8D903CE868C' = Add-PatchedAssembly $systems $delta $reader '03D6C8D903CE868C' { param($assembly) [NoStorePatcher]::PatchGameplay($assembly) }
    }
    $delta.SaveAs($staged)
    $saved = [s3pi.Package.Package]::OpenPackage(1, $staged, $false)
    try {
        if (@($saved.GetResourceList).Count -ne $expected.Count) { throw 'Unexpected resources in No Store package.' }
        foreach ($entry in $expected.GetEnumerator()) {
            $key = Get-ScriptKey $saved $entry.Key
            $wrapper = [s3pi.WrapperDealer.WrapperDealer]::GetResource(1, $saved, $key)
            $bytes = [IO.MemoryStream]::new()
            try {
                $wrapper.Assembly.BaseStream.CopyTo($bytes)
                if ([Convert]::ToBase64String($bytes.ToArray()) -cne $entry.Value) {
                    throw "The packaged assembly differs from the patched assembly for $($entry.Key)."
                }
            } finally {
                $bytes.Dispose()
            }
        }
    } finally {
        [s3pi.Package.Package]::ClosePackage(1, $saved)
    }

    [IO.File]::Move($staged, $Output)
    Write-Output $Output
} finally {
    $resolver.Dispose()
    if ($delta -ne $null) { [s3pi.Package.Package]::ClosePackage(1, $delta) }
    if ($ui -ne $stock) { [s3pi.Package.Package]::ClosePackage(1, $ui) }
    if ($systems -ne $stock) { [s3pi.Package.Package]::ClosePackage(1, $systems) }
    [s3pi.Package.Package]::ClosePackage(1, $stock)
    [IO.File]::Delete($staged)
}
