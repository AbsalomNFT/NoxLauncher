# Publie une nouvelle version du Nox Launcher.
# Exemple : .\publier.ps1 1.0.1 "Corrige la taille de la fenêtre"
param(
  [Parameter(Mandatory = $true)][string]$Version,
  [string]$Message = ""
)
$ErrorActionPreference = "Stop"
Set-Location -LiteralPath $PSScriptRoot

$Root = $PSScriptRoot
if (-not [System.IO.Directory]::Exists([System.IO.Path]::Combine($Root, ".git"))) {
  throw "Ce dossier n'est pas encore un dépôt git : lance d'abord 'git init -b main' ici."
}

$Version = $Version.TrimStart("v")
if ($Version -notmatch '^\d+\.\d+\.\d+$') { throw "Version attendue au format 1.2.3" }
$tag = "v$Version"
if (git tag --list $tag) { throw "La version $tag existe déjà." }
if (-not $Message) { $Message = "Version $Version" }

# Range le workflow de compilation à sa place (une seule fois).
$wfSrc = [System.IO.Path]::Combine($Root, "release.yml")
if ([System.IO.File]::Exists($wfSrc)) {
  $wfDir = [System.IO.Path]::Combine($Root, ".github", "workflows")
  [System.IO.Directory]::CreateDirectory($wfDir) | Out-Null
  $wfDst = [System.IO.Path]::Combine($wfDir, "release.yml")
  if ([System.IO.File]::Exists($wfDst)) { [System.IO.File]::Delete($wfDst) }
  [System.IO.File]::Move($wfSrc, $wfDst)
}

function Git-Do { git @args; if ($LASTEXITCODE -ne 0) { throw "La commande 'git $args' a échoué." } }

Git-Do add -A
git diff --cached --quiet
if ($LASTEXITCODE -ne 0) { Git-Do commit -m $Message }
Git-Do tag -a $tag -m $Message
Git-Do push -u origin HEAD
Git-Do push origin $tag

Write-Host ""
Write-Host "Version $tag envoyée. GitHub compile NoxLauncher.exe (2 à 3 minutes)," -ForegroundColor Green
Write-Host "puis les launchers des joueurs se mettront à jour tout seuls."
