[CmdletBinding()]
param(
    [Parameter(Mandatory)][ValidatePattern('^(?:dev|v[0-9]+\.[0-9]+\.[0-9]+(?:[-+][0-9A-Za-z.+-]+)?)$')][string]$Version,
    [Parameter(Mandatory)][string]$QtRoot,
    [Parameter(Mandatory)][string]$Output,
    [string]$WaterRouteDLL
)

$ErrorActionPreference = 'Stop'
$outputFile = $ExecutionContext.SessionState.Path.GetUnresolvedProviderPathFromPSPath($Output)
if ($WaterRouteDLL) { $WaterRouteDLL = (Resolve-Path -LiteralPath $WaterRouteDLL).Path }
$temp = Join-Path ([IO.Path]::GetTempPath()) "sims3uihd-ci-$([Guid]::NewGuid())"
New-Item -ItemType Directory -Path $temp | Out-Null
Push-Location (Join-Path $PSScriptRoot '..')
try {
    $env:GOOS = 'windows'
    $env:GOARCH = 'amd64'
    $env:CGO_ENABLED = '0'
    $backend = Join-Path $temp 'app.exe'
    go build -trimpath -ldflags "-X main.version=$Version" -o $backend .
    if ($LASTEXITCODE -ne 0) { throw 'Could not build the installer backend.' }
    $actual = & $backend --version
    if ($LASTEXITCODE -ne 0 -or $actual -cne $Version) {
        throw "Expected embedded version $Version, got $actual."
    }

    & (Join-Path $PSScriptRoot 'package.ps1') -Backend $backend -QtRoot $QtRoot -Output $outputFile -WaterRouteDLL $WaterRouteDLL
    $runtime = Join-Path $temp 'runtime'
    $extract = Start-Process -FilePath $outputFile -Wait -PassThru -ArgumentList @('--extract-to', ('"{0}"' -f $runtime))
    if ($extract.ExitCode -ne 0) { throw 'Could not extract the portable installer.' }

    $embeddedBackend = Join-Path $runtime 'app.exe'
    if ((Get-FileHash -Algorithm SHA256 -LiteralPath $embeddedBackend).Hash -cne
        (Get-FileHash -Algorithm SHA256 -LiteralPath $backend).Hash) {
        throw 'The self-contained installer contains a different backend.'
    }
    foreach ($name in @('setup.json', 'setup.ico', 'screenshot.jpg', 'THIRD-PARTY.txt')) {
        $expected = (Get-FileHash -Algorithm SHA256 -LiteralPath (Join-Path $PSScriptRoot $name)).Hash
        if ((Get-FileHash -Algorithm SHA256 -LiteralPath (Join-Path $runtime $name)).Hash -cne $expected) {
            throw "The self-contained installer contains a different $name."
        }
    }
    if ($WaterRouteDLL -and
        (Get-FileHash -Algorithm SHA256 -LiteralPath (Join-Path $runtime 'Sims3UIHDRoute.dll')).Hash -cne
        (Get-FileHash -Algorithm SHA256 -LiteralPath $WaterRouteDLL).Hash) {
        throw 'The self-contained installer contains a different water route library.'
    }

    $hash = (Get-FileHash -Algorithm SHA256 -LiteralPath $outputFile).Hash.ToLowerInvariant()
    $name = [IO.Path]::GetFileName($outputFile)
    [IO.File]::WriteAllText("$outputFile.sha256", "$hash  $name`n")
} finally {
    Pop-Location
    Remove-Item -LiteralPath $temp -Recurse -Force
}
