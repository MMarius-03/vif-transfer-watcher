param(
    [string]$Version = "1.6.6"
)

$ErrorActionPreference = "Stop"
$projectRoot = [System.IO.Path]::GetFullPath((Join-Path $PSScriptRoot ".."))
$releaseRoot = Join-Path $projectRoot "release"
$packageName = "VIFTransferWatcher_${Version}_windows_amd64"
$stageRoot = Join-Path $releaseRoot $packageName
$archivePath = Join-Path $releaseRoot ($packageName + ".zip")

Push-Location $projectRoot
try {
    go test ./...
    go vet ./...

    if (Test-Path -LiteralPath $stageRoot) {
        Remove-Item -LiteralPath $stageRoot -Recurse -Force
    }
    if (Test-Path -LiteralPath $archivePath) {
        Remove-Item -LiteralPath $archivePath -Force
    }
    New-Item -ItemType Directory -Force $stageRoot | Out-Null

    foreach ($folder in @(
        "fisiere transfer intrare",
        "fisiere trasabilitate intrare",
        "fisiere pret intrare",
        "rapoarte finale",
        "processed",
        "errors",
        "logs"
    )) {
        New-Item -ItemType Directory -Force (Join-Path $stageRoot $folder) | Out-Null
    }

    go build -trimpath -ldflags="-s -w" -o (Join-Path $stageRoot "vif_watcher.exe") .
    Copy-Item config.json, README.md, GHID_RULARE_PROGRAM.md, ROBUSTETE_SI_OPERARE.md, CHANGELOG.md, LICENSE -Destination $stageRoot

    Compress-Archive -Path $stageRoot -DestinationPath $archivePath -CompressionLevel Optimal
    Write-Output $stageRoot
    Write-Output $archivePath
}
finally {
    Pop-Location
}
