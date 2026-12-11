[CmdletBinding()]
param(
    [string]$Output = (Join-Path $PSScriptRoot "../work/Sims3UIHD-Setup.exe"),
    [Parameter(Mandatory)] [string]$Backend,
    [string]$WaterRouteDLL,
    [string]$QtRoot = $env:QT_ROOT_DIR,
    [string]$Generator = 'MinGW Makefiles'
)

$ErrorActionPreference = 'Stop'
function Invoke-Checked([string]$Program, [string[]]$Arguments) {
    & $Program @Arguments
    if ($LASTEXITCODE -ne 0) { throw "$Program failed with exit code $LASTEXITCODE." }
}

$outputFile = $ExecutionContext.SessionState.Path.GetUnresolvedProviderPathFromPSPath($Output)
if ([IO.Path]::GetExtension($outputFile) -ine '.exe' -or (Test-Path -LiteralPath $outputFile -PathType Container)) {
    throw 'Choose an .exe output file.'
}
if (-not $QtRoot) { throw 'Pass -QtRoot or set QT_ROOT_DIR.' }
$QtRoot = (Resolve-Path -LiteralPath $QtRoot).Path
$deploy = Join-Path $QtRoot 'bin/windeployqt.exe'
if (-not (Test-Path -LiteralPath $deploy -PathType Leaf)) { throw "windeployqt.exe is missing from $QtRoot/bin." }
$Backend = (Resolve-Path -LiteralPath $Backend).Path

$temp = Join-Path ([IO.Path]::GetTempPath()) ("sims3uihd-setup-" + [Guid]::NewGuid().ToString('N'))
$outputDirectory = [IO.Path]::GetDirectoryName($outputFile)
$pending = Join-Path $outputDirectory (".sims3uihd-" + [Guid]::NewGuid().ToString('N') + ".tmp")
try {
    $stage = Join-Path $temp 'runtime'
    $build = Join-Path $temp 'build'
    $bootstrap = Join-Path $temp 'bootstrap'
    New-Item -ItemType Directory -Path $stage, $bootstrap | Out-Null
    Copy-Item -LiteralPath $Backend -Destination (Join-Path $stage 'app.exe')
    if ($WaterRouteDLL) {
        Copy-Item -LiteralPath $WaterRouteDLL -Destination (Join-Path $stage 'Sims3UIHDRoute.dll')
    }
    foreach ($name in @('setup.json', 'THIRD-PARTY.txt', 'setup.ico', 'screenshot.jpg')) {
        Copy-Item -LiteralPath (Join-Path $PSScriptRoot $name) -Destination $stage
    }
    Invoke-Checked cmake @('-S', (Join-Path $PSScriptRoot 'qt'), '-B', $build, '-G', $Generator,
        "-DCMAKE_PREFIX_PATH=$QtRoot", '-DCMAKE_BUILD_TYPE=Release')
    Invoke-Checked cmake @('--build', $build, '--config', 'Release', '--parallel')
    Invoke-Checked cmake @('--install', $build, '--config', 'Release', '--prefix', $stage)
    Invoke-Checked $deploy @('--release', '--no-translations',
        '--skip-plugin-types', 'generic,networkinformation,tls',
        '--no-system-d3d-compiler', '--no-system-dxc-compiler', '--no-opengl-sw',
        (Join-Path $stage 'qt/Setup-UI.exe'))
    if (-not (Test-Path -LiteralPath (Join-Path $stage 'qt/platforms/qwindows.dll'))) {
        throw 'The Qt Windows platform plugin was not deployed.'
    }
    Get-ChildItem -LiteralPath $PSScriptRoot -Filter '*_windows.go' -File | Copy-Item -Destination $bootstrap
    Copy-Item -LiteralPath (Join-Path $PSScriptRoot '../go.mod'), (Join-Path $PSScriptRoot 'setup.ico') -Destination $bootstrap
    Invoke-Checked tar.exe @('-czf', (Join-Path $bootstrap 'runtime.tar.gz'), '-C', $stage, '.')
    New-Item -ItemType Directory -Force -Path $outputDirectory | Out-Null
    Push-Location $bootstrap
    try {
        $env:GOOS = 'windows'
        $env:GOARCH = 'amd64'
        $env:CGO_ENABLED = '0'
        Set-Content -LiteralPath 'setup-icon.rc' -Encoding Ascii -Value '1 ICON "setup.ico"'
        Invoke-Checked windres.exe @('--target=pe-x86-64', '-i', 'setup-icon.rc', '-O', 'coff', '-o', 'setup-icon_windows_amd64.syso')
        Invoke-Checked go @('build', '-trimpath', '-tags', 'bundled', '-ldflags', '-H windowsgui -s -w', '-o', $pending, '.')
    } finally { Pop-Location }
    if (Test-Path -LiteralPath $outputFile -PathType Leaf) {
        [IO.File]::Replace($pending, $outputFile, [NullString]::Value)
    } else {
        [IO.File]::Move($pending, $outputFile)
    }
    Write-Output $outputFile
} finally {
    if (Test-Path -LiteralPath $pending -PathType Leaf) { Remove-Item -LiteralPath $pending -Force }
    if (Test-Path -LiteralPath $temp) { Remove-Item -LiteralPath $temp -Recurse -Force }
}
