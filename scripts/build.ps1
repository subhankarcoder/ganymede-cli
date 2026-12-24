<#
.SYNOPSIS
    Builds Ganymede CLI for local testing or release packaging.
.DESCRIPTION
    Produces two programs that must stay in the same folder:
      ganymede.exe   the command line program
      ganymedew.exe  the same program without a console window, which runs the
                     background hotkey listener (like python.exe / pythonw.exe)
.PARAMETER Version
    The version to bake into the binaries.
.PARAMETER Arch
    Target architecture of a local build (default: this machine's).
.PARAMETER OutDir
    Output folder of a local build (default: current directory).
.PARAMETER Package
    Creates release ZIP archives for amd64 and arm64 with checksums.
#>
param (
    [string]$Version = 'dev',
    [ValidateSet('', 'amd64', 'arm64')]
    [string]$Arch = '',
    [string]$OutDir = '.',
    [switch]$Package
)

$ErrorActionPreference = 'Stop'

function Build-Programs([string]$GoArch, [string]$Destination) {
    New-Item -ItemType Directory -Force -Path $Destination | Out-Null
    $ldflags = "-s -w -X ganymede-cli/banner.Version=$Version"
    $previous = $env:GOOS, $env:GOARCH
    try {
        $env:GOOS = 'windows'
        if ($GoArch) { $env:GOARCH = $GoArch }
        go build -trimpath -ldflags $ldflags -o "$Destination/ganymede.exe" .
        if ($LASTEXITCODE -ne 0) { throw 'Building ganymede.exe failed' }
        go build -trimpath -ldflags "$ldflags -H=windowsgui" -o "$Destination/ganymedew.exe" .
        if ($LASTEXITCODE -ne 0) { throw 'Building ganymedew.exe failed' }
    } finally {
        $env:GOOS, $env:GOARCH = $previous
    }
}

if (-not $Package) {
    Build-Programs $Arch $OutDir
    Write-Host "Built ganymede.exe and ganymedew.exe ($Version) in $OutDir" -ForegroundColor Green
    exit 0
}

New-Item -ItemType Directory -Force -Path 'artifacts' | Out-Null
$checksums = foreach ($target in 'amd64', 'arm64') {
    Write-Host "Packaging Windows $target..." -ForegroundColor Cyan
    Build-Programs $target "dist/$target"
    $zip = "artifacts/ganymede-windows-$target.zip"
    Compress-Archive -Path "dist/$target/ganymede.exe", "dist/$target/ganymedew.exe", 'README.md', 'LICENSE' -DestinationPath $zip -Force
    (Get-FileHash -Algorithm SHA256 $zip).Hash + '  ' + (Split-Path -Leaf $zip)
}
$checksums | Out-File -FilePath 'artifacts/checksums.txt' -Encoding ascii
$checksums
Write-Host 'Release assets ready in ./artifacts/' -ForegroundColor Green
