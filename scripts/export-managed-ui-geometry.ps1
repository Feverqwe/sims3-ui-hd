param(
    [Parameter(Mandatory)] [string] $InputDirectory,
    [Parameter(Mandatory)] [string] $OutputDirectory,
    [Parameter(Mandatory)] [string] $Cecil,
    [Parameter(Mandatory)] [string] $ReferenceDirectory
)
$ErrorActionPreference = 'Stop'
$Cecil = (Resolve-Path -LiteralPath $Cecil).Path
[void][Reflection.Assembly]::LoadFrom($Cecil)
Add-Type -Path (Join-Path $PSScriptRoot 'ManagedGeometryOperands.cs') -ReferencedAssemblies $Cecil,'System.Core.dll'
Add-Type -Path (Join-Path $PSScriptRoot 'ManagedResolutionFloor.cs') -ReferencedAssemblies $Cecil,'System.Core.dll'
$rules = Get-Content -LiteralPath (Join-Path $PSScriptRoot 'managed-ui-geometry-150.json') -Raw | ConvertFrom-Json
$input = (Resolve-Path -LiteralPath $InputDirectory).Path
$references = (Resolve-Path -LiteralPath $ReferenceDirectory).Path
if (Test-Path -LiteralPath $OutputDirectory) { throw "Choose a new output directory" }
[void](New-Item -ItemType Directory -Path $OutputDirectory)
foreach ($name in 'UI.dll','GameplaySystems.dll') {
    $edits = [Collections.Generic.List[ManagedGeometryOperands+Edit]]::new()
    foreach ($method in $rules.$name.PSObject.Properties) {
        foreach ($entry in $method.Value) {
            $edits.Add([ManagedGeometryOperands+Edit]::new($method.Name,$entry[0],$entry[1],$entry[2]))
        }
    }
    $arrays = [Collections.Generic.List[ManagedGeometryOperands+FloatArrayEdit]]::new()
    foreach ($entry in $rules.staticFloatArrays.$name) {
        $arrays.Add([ManagedGeometryOperands+FloatArrayEdit]::new(
            $entry.owner,$entry.target,[float[]]$entry.before,[float[]]$entry.after))
    }
    $source = Join-Path $input $name
    $target = Join-Path $OutputDirectory $name
    if ($name -eq 'UI.dll') {
        $geometry = "$target.geometry"
        try {
            [ManagedGeometryOperands]::Retarget($source,$geometry,$edits,$arrays)
            [ManagedResolutionFloor]::Apply($geometry,$target,$references)
        } finally {
            if (Test-Path -LiteralPath $geometry) { Remove-Item -LiteralPath $geometry }
        }
    } else {
        [ManagedGeometryOperands]::Retarget($source,$target,$edits,$arrays)
    }
    Write-Output "$name $($edits.Count) geometry operands and $($arrays.Count) arrays"
}
