# Builds every plugin and signs a repository index into dist/.
#
#   ./build.ps1 [-Key repo.key] [-Shiki ../shiki]
#
# The key is created once with:
#   go -C ../shiki run ./cmd/shiki-repo keygen ../shiki-plugins/repo.key
# and never committed. Serve dist/ over HTTPS and add
# <url>/index.json with the printed public key in Shiki.
param(
    [string]$Key = (Join-Path $PSScriptRoot 'repo.key'),
    [string]$Shiki = (Join-Path $PSScriptRoot '..\shiki'),
    [string]$Name = 'Shiki 中文源'
)
$ErrorActionPreference = 'Stop'
$plugins = 'zaimanhua', 'copymanga'

if (-not (Test-Path $Key)) {
    throw "no signing key at $Key; create one with: go -C $Shiki run ./cmd/shiki-repo keygen $Key"
}
$build = Join-Path $PSScriptRoot 'build'
New-Item -ItemType Directory -Force $build | Out-Null

Push-Location $PSScriptRoot
$env:GOOS = 'wasip1'; $env:GOARCH = 'wasm'
try {
    $modules = foreach ($p in $plugins) {
        $out = Join-Path $build "$p.wasm"
        go build -buildmode=c-shared -trimpath -ldflags=-s -o $out "./$p"
        if ($LASTEXITCODE) { throw "building $p failed" }
        $out
    }
} finally {
    Remove-Item Env:GOOS, Env:GOARCH
    Pop-Location
}

# shiki-repo loads each module through Shiki's runtime, so a module whose
# manifest Shiki would refuse fails here.
go -C $Shiki run ./cmd/shiki-repo build -key $Key -name $Name -out (Join-Path $PSScriptRoot 'dist') @modules
if ($LASTEXITCODE) { throw 'signing the index failed' }
