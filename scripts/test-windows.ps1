param([switch]$CompileOnly)
$ErrorActionPreference = 'Stop'

$go = Get-Command go -ErrorAction Stop
$goVersion = (& $go.Source version).Trim()
if ($goVersion -notmatch 'go1\.26\.') { throw "Go 1.26.x is required by go.mod; found $goVersion" }

New-Item -ItemType Directory -Force -Path '.tmp\gotmp','.tmp\build' | Out-Null
$env:GOTMPDIR = (Resolve-Path '.tmp\gotmp').Path
$testRoot = Join-Path $env:TEMP "noobug-windows-$PID"
New-Item -ItemType Directory -Force -Path $testRoot | Out-Null
$env:NOOBUG_DB = Join-Path $testRoot 'evidence.sqlite3'
$binary = (Join-Path (Resolve-Path '.tmp\build').Path 'noobug.exe')

try {
    & $go.Source mod verify
    if ($LASTEXITCODE -ne 0) { throw 'go mod verify failed' }

    & $go.Source vet ./...
    if ($LASTEXITCODE -ne 0) { throw 'go vet failed' }

    if ($CompileOnly) {
        & $go.Source test -c -o '.tmp\build\noobug.test.exe' .\internal\noobug
        if ($LASTEXITCODE -ne 0) { throw 'Windows test-binary compilation failed' }
        & $go.Source build -o $binary .\cmd\noobug
        if ($LASTEXITCODE -ne 0) { throw 'Windows CLI build failed' }
        Write-Host "Windows compile checks passed; tests were not executed. $goVersion"
        exit 0
    }

    & $go.Source test ./...
    if ($LASTEXITCODE -ne 0) { throw 'native Windows Go tests failed' }
    & $go.Source build -o $binary .\cmd\noobug
    if ($LASTEXITCODE -ne 0) { throw 'native Windows CLI build failed' }

    & $binary doctor
    if ($LASTEXITCODE -ne 0) { throw 'NOOBUG doctor failed' }
    & $binary capture -- cmd.exe /d /c 'exit 0'
    if ($LASTEXITCODE -ne 0) { throw 'NOOBUG CLI capture smoke test failed' }

    $runs = & $binary runs
    $row = $runs | Where-Object { $_ -match "^[0-9a-f-]{36}`t" } | Select-Object -First 1
    if (-not $row) { throw 'NOOBUG CLI did not list the captured execution' }
    $runId = ($row -split "`t")[0]
    $exportPath = Join-Path $testRoot 'export ñ run.json'
    & $binary export --out $exportPath $runId
    if ($LASTEXITCODE -ne 0 -or -not (Test-Path -LiteralPath $exportPath)) { throw 'NOOBUG export smoke test failed' }

    $env:NOOBUG_DB = Join-Path $testRoot 'import-target.sqlite3'
    & $binary import $exportPath
    if ($LASTEXITCODE -ne 0) { throw 'NOOBUG import smoke test failed' }
    & $binary doctor
    if ($LASTEXITCODE -ne 0) { throw 'imported SQLite integrity check failed' }

    Write-Host 'Windows native acceptance checks passed.'
    Write-Host "Test directory ACL:"
    Get-Acl -LiteralPath $testRoot | Format-List Owner,Access
    Write-Host 'Evidence file ACL: '
    Get-Acl -LiteralPath (Join-Path $testRoot 'evidence.sqlite3') | Format-List Owner,Access
}
finally {
    Remove-Item Env:NOOBUG_DB -ErrorAction SilentlyContinue
    if (Test-Path -LiteralPath $testRoot) {
        Remove-Item -LiteralPath $testRoot -Recurse -Force
    }
}
