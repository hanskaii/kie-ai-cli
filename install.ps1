<#
.SYNOPSIS
  kie CLI installer for Windows.

.DESCRIPTION
  Installs `kie` - a dependency-free CLI for the kie.ai unified API - into a
  per-user directory, and puts that directory on the user PATH. No admin rights
  are needed: nothing is written outside the user profile.

.EXAMPLE
  irm https://raw.githubusercontent.com/hanskaii/kie-ai-cli/main/install.ps1 | iex

.EXAMPLE
  & ([scriptblock]::Create((irm https://raw.githubusercontent.com/hanskaii/kie-ai-cli/main/install.ps1))) -Tag v0.2.0

.EXAMPLE
  .\install.ps1 -Prefix "C:\tools\kie" -FromSource
#>
[CmdletBinding()]
param(
  # Directory the kie.exe is installed into.
  [string]$Prefix = "$env:LOCALAPPDATA\Programs\kie",
  # Release tag to install; the latest release when omitted.
  [string]$Tag = "",
  # Build with the local Go toolchain instead of downloading a release.
  [switch]$FromSource,
  # Skip the PATH update.
  [switch]$NoPath
)

$ErrorActionPreference = "Stop"
Set-StrictMode -Version Latest
[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12

$Repo = "hanskaii/kie-ai-cli"
$Bin = "kie.exe"

# Go's own names, so the release asset name is the same one the workflow built.
$Arch = switch ($env:PROCESSOR_ARCHITECTURE) {
  "AMD64" { "amd64" }
  "ARM64" { "arm64" }
  "x86"   { throw "32-bit Windows is not supported." }
  default { throw "Unsupported architecture: $($env:PROCESSOR_ARCHITECTURE)" }
}

$Tmp = Join-Path ([IO.Path]::GetTempPath()) ("kie-install-" + [Guid]::NewGuid().ToString("N"))
New-Item -ItemType Directory -Path $Tmp -Force | Out-Null

function Get-LatestTag {
  $rel = Invoke-RestMethod "https://api.github.com/repos/$Repo/releases/latest" -UseBasicParsing
  return $rel.tag_name
}

function Build-FromSource {
  if (-not (Get-Command go -ErrorAction SilentlyContinue)) {
    throw "Go toolchain not found - cannot build from source. Install Go 1.21+ from https://go.dev/dl"
  }
  if (-not (Get-Command git -ErrorAction SilentlyContinue)) { throw "git not found." }
  Write-Host "Building kie from source..."
  $src = Join-Path $Tmp "src"
  $branch = if ($Tag) { @("--branch", $Tag) } else { @() }
  git clone --depth 1 @branch "https://github.com/$Repo.git" $src 2>$null | Out-Null
  $ver = if ($Tag) { $Tag.TrimStart("v") } else { "dev" }
  Push-Location $src
  try {
    go build -trimpath -ldflags "-s -w -X github.com/hanskaii/kie-ai-cli/internal/cli.Version=$ver" -o (Join-Path $Tmp $Bin) ./cmd/kie
  } finally { Pop-Location }
  return $ver
}

function Install-Release {
  if (-not $Tag) { $script:Tag = Get-LatestTag }
  if (-not $Tag) { throw "Could not determine the latest release tag." }
  $ver = $Tag.TrimStart("v")
  $zip = "kie_${ver}_windows_${Arch}.zip"
  $url = "https://github.com/$Repo/releases/download/$Tag/$zip"
  Write-Host "Downloading $url"
  $zipPath = Join-Path $Tmp $zip
  Invoke-WebRequest -Uri $url -OutFile $zipPath -UseBasicParsing

  # Verify when the release publishes checksums; a missing file must not block
  # an otherwise valid install, but a mismatch must.
  try {
    $sums = Join-Path $Tmp "checksums.txt"
    Invoke-WebRequest -Uri "https://github.com/$Repo/releases/download/$Tag/checksums.txt" -OutFile $sums -UseBasicParsing
    $line = Select-String -Path $sums -Pattern ([Regex]::Escape($zip)) | Select-Object -First 1
    if ($line) {
      $expected = ($line.Line -split '\s+')[0]
      $actual = (Get-FileHash $zipPath -Algorithm SHA256).Hash.ToLower()
      if ($expected.ToLower() -ne $actual) { throw "Checksum mismatch for $zip." }
    }
  } catch [System.Net.WebException] {
    Write-Host "checksums.txt not published for $Tag - skipping verification."
  }

  Expand-Archive -Path $zipPath -DestinationPath $Tmp -Force
  if (-not (Test-Path (Join-Path $Tmp $Bin))) { throw "Archive did not contain $Bin." }
  return $ver
}

try {
  if ($FromSource) {
    $version = Build-FromSource
  } else {
    try {
      $version = Install-Release
    } catch {
      Write-Host "No matching release asset ($($_.Exception.Message)) - falling back to a source build."
      $version = Build-FromSource
    }
  }

  New-Item -ItemType Directory -Path $Prefix -Force | Out-Null
  $target = Join-Path $Prefix $Bin
  # A running kie.exe cannot be overwritten; say so instead of failing on a
  # bare "access denied".
  try {
    Copy-Item (Join-Path $Tmp $Bin) $target -Force
  } catch {
    throw "Could not write $target. Close any running kie.exe and try again. ($($_.Exception.Message))"
  }

  @{
    install_method = "powershell"
    prefix         = $Prefix
    bin            = $target
    version        = $version
  } | ConvertTo-Json | Set-Content -Path (Join-Path $Prefix "kie.install.json") -Encoding UTF8

  if (-not $NoPath) {
    $userPath = [Environment]::GetEnvironmentVariable("Path", "User")
    if (($userPath -split ';') -notcontains $Prefix) {
      [Environment]::SetEnvironmentVariable("Path", ($userPath.TrimEnd(';') + ";" + $Prefix), "User")
      Write-Host "Added $Prefix to your user PATH (new terminals will pick it up)."
    }
    if (($env:Path -split ';') -notcontains $Prefix) { $env:Path = "$env:Path;$Prefix" }
  }

  Write-Host "Installed: kie $version -> $target"
  Write-Host ""
  Write-Host "Next:  kie auth set <your key>   # from https://kie.ai/api-key"
} finally {
  Remove-Item $Tmp -Recurse -Force -ErrorAction SilentlyContinue
}
