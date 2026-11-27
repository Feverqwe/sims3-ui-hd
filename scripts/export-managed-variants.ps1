param(
    [Parameter(Mandatory)] [string] $Stock,
    [Parameter(Mandatory)] [string] $HD,
    [Parameter(Mandatory)] [string] $Cecil,
    [Parameter(Mandatory)] [string] $Library,
    [Parameter(Mandatory)] [string] $Output
)
$ErrorActionPreference = 'Stop'
$root = Join-Path $PSScriptRoot '..'
$Cecil = (Resolve-Path -LiteralPath $Cecil).Path
[void][Reflection.Assembly]::LoadFrom($Cecil)
foreach ($name in 'System.Custom','s3pi.Interfaces','s3pi.Package','s3pi.WrapperDealer','s3pi.ScriptResource') {
    [void][Reflection.Assembly]::LoadFrom((Join-Path $Library "$name.dll"))
}
Add-Type -Path @((Join-Path $PSScriptRoot 'RestoreStoreMethods.cs'), (Join-Path $root 'mods/no-store/NoStorePatcher.cs')) -ReferencedAssemblies $Cecil,'System.Core.dll'
$stockPackage = [s3pi.Package.Package]::OpenPackage(1,$Stock,$false)
$hdPackage = [s3pi.Package.Package]::OpenPackage(1,$HD,$false)
function Read-Script($package, [string]$instance) {
    $key = @($package.GetResourceList | Where-Object { $_.ResourceType -eq 0x073faa07 -and
        $_.ResourceGroup -eq 0 -and $_.Instance.ToString('X16') -eq $instance })
    if ($key.Count -ne 1) { throw "Expected one assembly with instance $instance" }
    $wrapper = [s3pi.WrapperDealer.WrapperDealer]::GetResource(1,$package,$key[0])
    $buffer = [IO.MemoryStream]::new()
    $stream = $wrapper.Assembly.BaseStream
    $stream.Position = 0
    $stream.CopyTo($buffer)
    $buffer.Position = 0
    return $buffer
}
try {
    foreach ($part in 'stock','hd-store','stock-no-store') {
        [void](New-Item -ItemType Directory -Force -Path (Join-Path $Output $part))
    }
    $resolver = [NoStoreAssemblyResolver]::new()
    foreach ($archive in 'gameplay.package','scripts.package','simcore.package') {
        $reference = [s3pi.Package.Package]::OpenPackage(1,(Join-Path (Split-Path -Parent $Stock) $archive),$false)
        try {
            foreach ($entry in $reference.GetResourceList) {
                if ($entry.ResourceType -eq 0x073faa07) {
                    $wrapper = [s3pi.WrapperDealer.WrapperDealer]::GetResource(1,$reference,$entry)
                    $resolver.AddReference($wrapper.Assembly.BaseStream)
                }
            }
        } finally { [s3pi.Package.Package]::ClosePackage(1,$reference) }
    }
    $reader = [Mono.Cecil.ReaderParameters]::new()
    $reader.AssemblyResolver = $resolver
    foreach ($row in @(@('UI.dll','F7C3ADE896D4E765'),@('GameplaySystems.dll','03D6C8D903CE868C'))) {
        $name,$key = $row
        $original = Read-Script $stockPackage $key
        $installed = Read-Script $hdPackage $key
        [IO.File]::WriteAllBytes((Join-Path $Output "stock/$name"),$original.ToArray())
        $a = [Mono.Cecil.AssemblyDefinition]::ReadAssembly($original,$reader)
        $b = [Mono.Cecil.AssemblyDefinition]::ReadAssembly($installed,$reader)
        $oldReferences = @($b.MainModule.AssemblyReferences | ForEach-Object { $_.FullName })
        if ($name -eq 'UI.dll') {
            [RestoreStoreMethods]::RestoreUI($a.MainModule,$b.MainModule)
            [NoStorePatcher]::PatchUI($a)
        } else {
            [RestoreStoreMethods]::RestoreGameplay($a.MainModule,$b.MainModule)
            [NoStorePatcher]::PatchGameplay($a)
        }
        $newReferences = @($b.MainModule.AssemblyReferences | ForEach-Object { $_.FullName } |
            Where-Object { $_ -notin $oldReferences })
        if ($newReferences.Count) {
            throw "Unexpected assembly references in ${name}: $newReferences"
        }
        $b.Write((Join-Path $Output "hd-store/$name"))
        $a.Write((Join-Path $Output "stock-no-store/$name"))
        $a.Dispose(); $b.Dispose(); $original.Dispose(); $installed.Dispose()
    }
} catch {
    if ($_.Exception.InnerException) { [Console]::Error.WriteLine($_.Exception.InnerException.ToString()) }
    throw
} finally {
    [s3pi.Package.Package]::ClosePackage(1,$stockPackage)
    [s3pi.Package.Package]::ClosePackage(1,$hdPackage)
}
