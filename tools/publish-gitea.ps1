# Stellt ein Release auf git.lrafs.net bereit (GitHub-Actions erreicht den internen Server nicht).
# Baut den angegebenen Tag in einem eigenen Worktree, pusht Tag und main zum Remote "lrafs"
# und legt das Release mit Raxoon.exe, Raxoon.exe.sha256 sowie derselben Datei unter dem alten Namen
# TermixExplorer.exe (+ .sha256) an, damit installierte Termix-Explorer-2.x das Update finden.
# Voraussetzung: $env:GITEA_TOKEN mit Recht write:repository.
#   pwsh tools/publish-gitea.ps1 -Tag v2.10.1
param(
    [Parameter(Mandatory)][string]$Tag,
    [string]$Api = "https://git.lrafs.net/api/v1",
    [string]$Repo = "beubl/Termix-Explorer",
    [string]$Remote = "lrafs"
)
$ErrorActionPreference = "Stop"
if (-not $env:GITEA_TOKEN) { throw "GITEA_TOKEN ist nicht gesetzt" }
$root = git rev-parse --show-toplevel
$headers = @{ Authorization = "token $env:GITEA_TOKEN" }

# Version im Code muss zum Tag passen (Zusatz wie -beta.1 zählt nicht).
$want = ($Tag.TrimStart('v') -split '-')[0]
$code = (git show "${Tag}:app.go" | Select-String 'const Version = "([^"]+)"').Matches[0].Groups[1].Value
if ($code -ne $want) { throw "Tag $Tag passt nicht zur Version $code in app.go" }

$wt = Join-Path ([IO.Path]::GetTempPath()) "termix-gitea-$Tag"
if (Test-Path $wt) { git worktree remove --force $wt }
git worktree add --detach $wt $Tag | Out-Null
try {
    Push-Location $wt
    wails build -clean -platform windows/amd64 -trimpath -ldflags "-s -w"
    if ($LASTEXITCODE) { throw "Build fehlgeschlagen" }
    $exe = Join-Path (Get-Location) "build/bin/Raxoon.exe"
    $sum = (Get-FileHash $exe -Algorithm SHA256).Hash.ToLower()
    $sumFile = "$exe.sha256"
    Set-Content -NoNewline -Encoding ascii $sumFile "$sum  Raxoon.exe`n"
    # Übergang: dieselbe EXE zusätzlich unter dem alten Namen (alte Explorer suchen sie so).
    $oldExe = Join-Path (Get-Location) "build/bin/TermixExplorer.exe"
    Copy-Item $exe $oldExe
    $oldSumFile = "$oldExe.sha256"
    Set-Content -NoNewline -Encoding ascii $oldSumFile "$sum  TermixExplorer.exe`n"
    Pop-Location

    # Der erste Push scheitert manchmal an der Anmeldung, der zweite klappt.
    git -C $root push $Remote main "refs/tags/$Tag"
    if ($LASTEXITCODE) { git -C $root push $Remote main "refs/tags/$Tag" }
    if ($LASTEXITCODE) { throw "Push nach $Remote fehlgeschlagen" }

    $body = @{
        tag_name   = $Tag
        name       = $Tag
        prerelease = $Tag.Contains('-')
        body       = "Raxoon $Tag"
    } | ConvertTo-Json
    $rel = Invoke-RestMethod -Method Post -Uri "$Api/repos/$Repo/releases" -Headers $headers `
        -ContentType "application/json; charset=utf-8" -Body ([Text.Encoding]::UTF8.GetBytes($body))
    foreach ($f in @($exe, $sumFile, $oldExe, $oldSumFile)) {
        $name = Split-Path $f -Leaf
        Invoke-RestMethod -Method Post -Uri "$Api/repos/$Repo/releases/$($rel.id)/assets?name=$name" `
            -Headers $headers -Form @{ attachment = Get-Item $f } | Out-Null
    }
    Write-Host "Veröffentlicht: $($rel.html_url)  (SHA-256 $sum)"
}
finally {
    if ((Get-Location).Path -like "$wt*") { Pop-Location }
    git -C $root worktree remove --force $wt
}
