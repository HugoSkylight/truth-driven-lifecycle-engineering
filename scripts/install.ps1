# Public zero-compile Windows installer for TDLE prebuilt binaries (ssotctl.exe and optional ssot-lint.exe).
$ErrorActionPreference = "Stop"

$Repo = if ($env:TDLE_REPO) { $env:TDLE_REPO } else { "HugoSkylight/truth-driven-lifecycle-engineering" }
$Version = if ($env:TDLE_VERSION) { $env:TDLE_VERSION } else { "latest" }
$BinDir = if ($env:TDLE_BIN_DIR) { $env:TDLE_BIN_DIR } else { Join-Path $env:LOCALAPPDATA "Programs\tdle\bin" }
$RawProxy = if ($env:TDLE_PROXY) { $env:TDLE_PROXY } elseif ($env:SSOTCTL_PROXY) { $env:SSOTCTL_PROXY } elseif ($env:HTTPS_PROXY) { $env:HTTPS_PROXY } elseif ($env:HTTP_PROXY) { $env:HTTP_PROXY } else { "" }
$ProxyUrl = ""
if ($RawProxy.Trim()) {
  $TrimmedProxy = $RawProxy.Trim()
  if ($TrimmedProxy -match "^([^\s:/]+)\s+(\d{2,5})$") {
    $ProxyUrl = "http://$($Matches[1]):$($Matches[2])"
  } elseif ($TrimmedProxy -match "^[a-zA-Z][a-zA-Z0-9+.-]*://") {
    $ProxyUrl = $TrimmedProxy
  } else {
    $ProxyUrl = "http://$TrimmedProxy"
  }
}
$OnlyLint = ($env:TDLE_ONLY_LINT -eq "1")
$WithLint = ($env:TDLE_WITH_LINT -eq "1") -or $OnlyLint
$InstallCtl = -not $OnlyLint

$ArchRaw = ""
try {
  $ArchRaw = [System.Runtime.InteropServices.RuntimeInformation]::OSArchitecture.ToString()
} catch {
  $ArchRaw = $env:PROCESSOR_ARCHITECTURE
}

switch -Regex ($ArchRaw) {
  "^(Arm64|ARM64)$" { $GoArch = "arm64" }
  "^(X64|AMD64)$"   { $GoArch = "amd64" }
  default           { throw "install.ps1: unsupported CPU architecture '$ArchRaw'" }
}

if ($env:TDLE_RELEASE_BASE_URL) {
  $Base = $env:TDLE_RELEASE_BASE_URL.TrimEnd("/")
  $DownloadPrefix = if ($Version -eq "latest") { "$Base/latest/download" } else { "$Base/download/v$($Version.TrimStart('v'))" }
} else {
  $DownloadPrefix = if ($Version -eq "latest") {
    "https://github.com/$Repo/releases/latest/download"
  } else {
    "https://github.com/$Repo/releases/download/v$($Version.TrimStart('v'))"
  }
}

$TmpDir = Join-Path ([System.IO.Path]::GetTempPath()) ("tdle-install-" + [System.Guid]::NewGuid().ToString("N"))
New-Item -ItemType Directory -Force -Path $TmpDir | Out-Null

try {
  $IwrParams = @{ UseBasicParsing = $true }
  if ($ProxyUrl) { $IwrParams["Proxy"] = $ProxyUrl }

  $SumsPath = Join-Path $TmpDir "SHA256SUMS"
  Invoke-WebRequest @IwrParams -Uri "$DownloadPrefix/SHA256SUMS" -OutFile $SumsPath

  $Sums = @{}
  foreach ($Line in Get-Content -Path $SumsPath) {
    $Trimmed = $Line.Trim()
    if (-not $Trimmed -or $Trimmed.StartsWith("#")) { continue }
    if ($Trimmed -match "^([0-9a-fA-F]{64})\s+\*?(\./)?(.+)$") {
      $Sums[$Matches[3].Trim()] = $Matches[1].ToLowerInvariant()
    }
  }

  New-Item -ItemType Directory -Force -Path $BinDir | Out-Null

  function Install-TdleAsset([string]$BinName) {
    $Asset = "$BinName-windows-$GoArch.exe"
    if (-not $Sums.ContainsKey($Asset)) {
      throw "install.ps1: SHA256SUMS missing valid entry for $Asset"
    }
    $Expected = $Sums[$Asset]
    $Staged = Join-Path $TmpDir $Asset
    Invoke-WebRequest @IwrParams -Uri "$DownloadPrefix/$Asset" -OutFile $Staged
    $Actual = (Get-FileHash -Algorithm SHA256 -Path $Staged).Hash.ToLowerInvariant()
    if ($Actual -ne $Expected) {
      throw "install.ps1: checksum mismatch for $Asset (expected $Expected, got $Actual)"
    }
    $Dest = Join-Path $BinDir "$BinName.exe"
    Move-Item -Force -Path $Staged -Destination $Dest
    Write-Host "Installed $BinName -> $Dest"
  }

  if ($InstallCtl) { Install-TdleAsset "ssotctl" }
  if ($WithLint)   { Install-TdleAsset "ssot-lint" }

  $UserPath = [Environment]::GetEnvironmentVariable("Path", "User")
  $Parts = if ($UserPath) { $UserPath.Split(";") } else { @() }
  if (-not ($Parts -contains $BinDir)) {
    Write-Host "Add $BinDir to User PATH:"
    Write-Host "  [Environment]::SetEnvironmentVariable('Path', (([Environment]::GetEnvironmentVariable('Path', 'User'), '$BinDir') -join ';').TrimStart(';'), 'User')"
  }
} finally {
  Remove-Item -Recurse -Force -Path $TmpDir -ErrorAction SilentlyContinue
}
