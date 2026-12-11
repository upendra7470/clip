$ErrorActionPreference = "Stop"
$ProgressPreference = "SilentlyContinue"

$arch = [System.Runtime.InteropServices.RuntimeInformation]::OSArchitecture.ToString().ToLowerInvariant()
if ($arch -ne "x64") {
    throw "Clip currently supports Windows x64. Detected: $arch"
}

$installDir = if ($env:CLIP_INSTALL_DIR) { $env:CLIP_INSTALL_DIR } else { Join-Path $HOME ".local\bin" }
$installDir = $ExecutionContext.SessionState.Path.GetUnresolvedProviderPathFromPSPath($installDir)
$destination = Join-Path $installDir "clip-ocr.exe"
$asset = "clip_windows_amd64.exe"
$releaseUrl = "https://github.com/upendra7470/clip/releases/latest/download"

New-Item -ItemType Directory -Force $installDir | Out-Null
$nonce = [Guid]::NewGuid().ToString("N")
$tempBinary = Join-Path $installDir ".clip-install-$nonce.exe"
$tempChecksums = Join-Path $installDir ".clip-checksums-$nonce.txt"
try {
    Invoke-WebRequest -UseBasicParsing -Uri "$releaseUrl/$asset" -OutFile $tempBinary
    Invoke-WebRequest -UseBasicParsing -Uri "$releaseUrl/checksums.txt" -OutFile $tempChecksums

    $expected = $null
    foreach ($line in Get-Content -LiteralPath $tempChecksums) {
        $parts = $line.Trim() -split '\s+', 2
        if ($parts.Count -eq 2 -and $parts[1].TrimStart('*') -eq $asset) {
            $expected = $parts[0]
            break
        }
    }
    if (-not $expected -or $expected -notmatch '^[0-9a-fA-F]{64}$') {
        throw "Release checksum for $asset is missing or invalid."
    }
    $actual = (Get-FileHash -Algorithm SHA256 -LiteralPath $tempBinary).Hash
    if ($actual -ne $expected) {
        throw "Checksum verification failed for $asset; installation aborted."
    }
    if (-not (Get-Command gh -ErrorAction SilentlyContinue)) {
        throw "Install a current GitHub CLI and run gh auth login before installing Clip."
    }
    & gh attestation verify $tempBinary --repo upendra7470/clip --signer-workflow upendra7470/clip/.github/workflows/release.yml
    if ($LASTEXITCODE -ne 0) {
        throw "Clip provenance verification failed."
    }
    $stagedVersion = & $tempBinary --version
    if ($LASTEXITCODE -ne 0 -or $stagedVersion -notmatch '^clip v[0-9]') {
        throw "The staged Clip executable could not report its version."
    }
    $backup = Join-Path $installDir ".clip-backup-$nonce.exe"
    $hadExisting = Test-Path -LiteralPath $destination
    if ($hadExisting) {
        $item = Get-Item -LiteralPath $destination -Force
        if ($item.PSIsContainer -or ($item.Attributes -band [IO.FileAttributes]::ReparsePoint)) {
            throw "The install destination must be a regular executable: $destination"
        }
        [IO.File]::Replace($tempBinary, $destination, $backup)
    } else {
        [IO.File]::Move($tempBinary, $destination)
    }
    try {
        $installedVersion = & $destination --version
        if ($LASTEXITCODE -ne 0 -or $installedVersion -notmatch '^clip v[0-9]') {
            throw "The installed Clip executable could not report its version."
        }
    } catch {
        if ($hadExisting) {
            [IO.File]::Replace($backup, $destination, $null)
        } else {
            Remove-Item -LiteralPath $destination
        }
        throw
    }
    if ($hadExisting) {
        Remove-Item -LiteralPath $backup
    }
}
finally {
    Remove-Item -Force -ErrorAction SilentlyContinue -LiteralPath $tempBinary, $tempChecksums
}

$userPath = [Environment]::GetEnvironmentVariable("Path", "User")
$parts = @($userPath -split ";" | Where-Object { $_ })
if ($parts -notcontains $installDir) {
    $newPath = (@($parts) + $installDir) -join ";"
    [Environment]::SetEnvironmentVariable("Path", $newPath, "User")
    $env:Path = "$env:Path;$installDir"
}

Write-Host "Installed $installedVersion at $destination"
Write-Host "Open a new terminal window and run: clip-ocr --ocr-status"
