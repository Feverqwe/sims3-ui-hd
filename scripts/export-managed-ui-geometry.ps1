param(
    [Parameter(Mandatory)] [string] $InputDirectory,
    [Parameter(Mandatory)] [string] $OutputDirectory,
    [Parameter(Mandatory)] [string] $Cecil,
    [string] $ReferenceDirectory,
    [ValidateSet('1.5','2')] [string] $Scale = '1.5'
)
$ErrorActionPreference = 'Stop'
$Cecil = (Resolve-Path -LiteralPath $Cecil).Path
[void][Reflection.Assembly]::LoadFrom($Cecil)
Add-Type -Path (Join-Path $PSScriptRoot 'ManagedGeometryOperands.cs') -ReferencedAssemblies $Cecil,'System.Core.dll'
$profile = if ($Scale -eq '2') { '200' } else { '150' }
$rules = Get-Content -LiteralPath (Join-Path $PSScriptRoot "managed-ui-geometry-$profile.json") -Raw | ConvertFrom-Json
$input = (Resolve-Path -LiteralPath $InputDirectory).Path
if ($Scale -eq '1.5') {
    if (!$ReferenceDirectory) { throw 'ReferenceDirectory is required for scale 1.5' }
    $references = (Resolve-Path -LiteralPath $ReferenceDirectory).Path
    Add-Type -Path (Join-Path $PSScriptRoot 'ManagedResolutionFloor.cs') -ReferencedAssemblies $Cecil,'System.Core.dll'
}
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
    $uiScale = if ($name -eq 'UI.dll') { [float]::Parse($Scale,[Globalization.CultureInfo]::InvariantCulture) } else { 0 }
    if ($name -eq 'UI.dll' -and $Scale -eq '1.5') {
        $geometry = "$target.geometry"
        try {
            [ManagedGeometryOperands]::Retarget($source,$geometry,$edits,$arrays,$uiScale)
            [ManagedResolutionFloor]::Apply($geometry,$target,$references,[Action[Mono.Cecil.ModuleDefinition]]{
                param($module)
                [ManagedGeometryOperands]::RetargetPickerScale($module)
            })
        } finally {
            if (Test-Path -LiteralPath $geometry) { Remove-Item -LiteralPath $geometry }
        }
    } else {
        [ManagedGeometryOperands]::Retarget($source,$target,$edits,$arrays,$uiScale)
    }
    Write-Output "$name $($edits.Count) geometry operands and $($arrays.Count) arrays"
}
