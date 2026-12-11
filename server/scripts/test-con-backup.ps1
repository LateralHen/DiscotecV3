<#
.SYNOPSIS
  Fa il backup dei database e poi lancia i test del server.

.DESCRIPTION
  1. Legge server\.env (le variabili gia' impostate nell'ambiente hanno la precedenza).
  2. Si ferma se DB_TEST_URL manca o se il nome del database non contiene "test".
  3. Esegue pg_dump (formato custom) del gestionale (DB_URL) e del DB di test
     (DB_TEST_URL) in server\backups-pre-test\AAAAMMGG-HHMMSS\.
     Se un dump fallisce i test NON partono.
  4. Tiene solo gli ultimi 10 backup (TEST_BACKUP_KEEP per cambiarlo).
  5. Lancia: go test -p 1 -count=1 ./...

  Ripristino di un dump:
    pg_restore --clean --if-exists -d "<connessione>" <file>.dump

.PARAMETER Pacchetti
  Pacchetti da testare (default ./...).
.PARAMETER Run
  Filtro sui nomi dei test (come go test -run).
.PARAMETER Dettagli
  Output dettagliato (come go test -v).

.EXAMPLE
  .\scripts\test-con-backup.ps1
  .\scripts\test-con-backup.ps1 -Pacchetti ./internal/db/ -Run TestArtist -Dettagli
#>
param(
    [string[]] $Pacchetti = @('./...'),
    [string] $Run = '',
    [switch] $Dettagli
)

$ErrorActionPreference = 'Stop'
$serverDir = Split-Path -Parent $PSScriptRoot

function Import-DotEnv([string] $path) {
    if (-not (Test-Path $path)) { return }
    foreach ($line in Get-Content $path) {
        $l = $line.Trim()
        if ($l -eq '' -or $l.StartsWith('#')) { continue }
        $i = $l.IndexOf('=')
        if ($i -lt 1) { continue }
        $name = $l.Substring(0, $i).Trim()
        $value = $l.Substring($i + 1).Trim().Trim('"').Trim("'")
        if (-not [Environment]::GetEnvironmentVariable($name)) {
            [Environment]::SetEnvironmentVariable($name, $value)
        }
    }
}

function Get-DbName([string] $conn) {
    if ($conn -match '^postgres(ql)?://[^/]*/([^?]+)') { return [uri]::UnescapeDataString($Matches[2]) }
    if ($conn -match '(^|\s)dbname=(\S+)') { return $Matches[2].Trim("'") }
    return ''
}

function Find-PgDump {
    if ($env:PG_DUMP_BIN) { return $env:PG_DUMP_BIN }
    $cmd = Get-Command pg_dump -ErrorAction SilentlyContinue
    if ($cmd) { return $cmd.Source }
    $found = Get-ChildItem 'C:\Program Files\PostgreSQL\*\bin\pg_dump.exe' -ErrorAction SilentlyContinue |
        Sort-Object { [int]($_.Directory.Parent.Name -replace '\D', '') } -Descending |
        Select-Object -First 1
    if ($found) { return $found.FullName }
    return $null
}

function Fail([string] $msg) {
    Write-Host "ERRORE: $msg" -ForegroundColor Red
    Write-Host 'Test NON eseguiti.' -ForegroundColor Red
    exit 1
}

Import-DotEnv (Join-Path $serverDir '.env')

# --- 1. controlli sul DB di test -------------------------------------------
$testUrl = $env:DB_TEST_URL
if (-not $testUrl) {
    Fail 'DB_TEST_URL non impostata (in server\.env o nell''ambiente). Deve puntare a un database con "test" nel nome, es. gestionale_test.'
}
$testDb = Get-DbName $testUrl
if ($testDb -notmatch 'test') {
    Fail "DB_TEST_URL punta al database '$testDb', il cui nome non contiene 'test'."
}
if ($env:DB_URL -and ((Get-DbName $env:DB_URL) -eq $testDb)) {
    Fail "DB_TEST_URL e DB_URL puntano allo stesso database '$testDb'."
}

# --- 2. backup ------------------------------------------------------------
$pgDump = Find-PgDump
if (-not $pgDump) {
    Fail 'pg_dump non trovato. Imposta PG_DUMP_BIN (es. C:\Program Files\PostgreSQL\17\bin\pg_dump.exe).'
}

$root = $env:TEST_BACKUP_DIR
if (-not $root) { $root = Join-Path $serverDir 'backups-pre-test' }
$dest = Join-Path $root (Get-Date -Format 'yyyyMMdd-HHmmss')
New-Item -ItemType Directory -Force -Path $dest | Out-Null

$targets = @()
if ($env:DB_URL) { $targets += , @('gestionale', $env:DB_URL) }
$targets += , @('test', $testUrl)

foreach ($t in $targets) {
    $file = Join-Path $dest "$($t[0])-$(Get-DbName $t[1]).dump"
    Write-Host "[backup] $($t[0]) -> $file"
    & $pgDump -Fc -f $file -d $t[1]
    if ($LASTEXITCODE -ne 0) { Fail "pg_dump del DB '$($t[0])' fallito (codice $LASTEXITCODE)." }
}
Write-Host "[backup] completato in $dest" -ForegroundColor Green

# --- 3. pulizia backup vecchi --------------------------------------------
$keep = 10
if ($env:TEST_BACKUP_KEEP) { $keep = [int]$env:TEST_BACKUP_KEEP }
Get-ChildItem $root -Directory | Sort-Object Name -Descending | Select-Object -Skip $keep |
    ForEach-Object { Remove-Item $_.FullName -Recurse -Force; Write-Host "[backup] rimosso vecchio $($_.Name)" }

# --- 4. test ---------------------------------------------------------------
# -p 1: i pacchetti db e api usano lo stesso DB di test, non vanno in parallelo.
$GoTestArgs = @('-p', '1', '-count=1')
if ($Dettagli) { $GoTestArgs += '-v' }
if ($Run) { $GoTestArgs += @('-run', $Run) }
# da 'powershell -File' una lista a virgole arriva come stringa unica
$GoTestArgs += ($Pacchetti | ForEach-Object { $_ -split ',' } | Where-Object { $_ })
Push-Location $serverDir
try {
    Write-Host "[test] go test $($GoTestArgs -join ' ')"
    & go test @GoTestArgs
    $code = $LASTEXITCODE
} finally {
    Pop-Location
}
exit $code
