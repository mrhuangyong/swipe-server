# Install the latest dir-serve release for Windows x64/ARM64 (PowerShell 5.1+).
& {
    $ErrorActionPreference = 'Stop'
    if ($env:OS -ne 'Windows_NT') { throw 'On macOS/Linux, use install.sh.' }
    # Identify the native OS, including an emulated x64 PowerShell on ARM64.
    try { $nativeArch = [System.Runtime.InteropServices.RuntimeInformation]::OSArchitecture.ToString() }
    catch { $nativeArch = $env:PROCESSOR_ARCHITECTURE }
    if ($env:PROCESSOR_ARCHITEW6432 -eq 'ARM64' -or $env:PROCESSOR_ARCHITECTURE -eq 'ARM64') {
        $nativeArch = 'ARM64'
    }
    switch -Regex ($nativeArch) {
        '^X64$|^AMD64$' { $arch = 'amd64'; break }
        '^ARM64$' { $arch = 'arm64'; break }
        default { throw "Unsupported architecture: $nativeArch" }
    }
    $base = if ($env:SWIPE_RELEASE_BASE_URL) { $env:SWIPE_RELEASE_BASE_URL.TrimEnd('/') } else { 'https://github.com/mrhuangyong/swipe-server/releases' }
    $version = if ($env:SWIPE_VERSION) { $env:SWIPE_VERSION } else { 'latest' }
    if ($version -eq 'latest') { $url = "$base/latest/download" }
    elseif ($version -match '^v[0-9]+\.[0-9]+\.[0-9]+(-[A-Za-z0-9.-]+)?$') { $url = "$base/download/$version" }
    else { throw 'SWIPE_VERSION must be latest or a v-prefixed release tag.' }
    $asset = "swipe-windows-$arch.zip"
    $dir = if ($env:SWIPE_INSTALL_DIR) { [IO.Path]::GetFullPath($env:SWIPE_INSTALL_DIR) } else { Join-Path $env:LOCALAPPDATA 'Programs\Swipe' }
    $tmp = Join-Path ([IO.Path]::GetTempPath()) ("swipe-install-" + [Guid]::NewGuid().ToString('N'))
    $stage = $null
    $backup = $null
    $replaced = $false
    $aliasStage = $null
    $aliasBackup = $null
    $aliasReplaced = $false
    $oldTls = [Net.ServicePointManager]::SecurityProtocol
    try {
        # PowerShell 5.1 may not enable TLS 1.2 by default.
        [Net.ServicePointManager]::SecurityProtocol = $oldTls -bor [Net.SecurityProtocolType]::Tls12
        [void][IO.Directory]::CreateDirectory($tmp)
        $package = Join-Path $tmp $asset
        $manifest = Join-Path $tmp 'SHA256SUMS'
        Write-Host "Downloading $asset ($version) ..."
        Invoke-WebRequest -UseBasicParsing -Uri "$url/$asset" -OutFile $package -TimeoutSec 120
        Invoke-WebRequest -UseBasicParsing -Uri "$url/SHA256SUMS" -OutFile $manifest -TimeoutSec 60
        $pattern = '^([0-9a-fA-F]{64})\s+\*?' + [Regex]::Escape($asset) + '\s*$'
        $expected = @()
        foreach ($line in [IO.File]::ReadAllLines($manifest)) {
            if ($line -match $pattern) { $expected += $Matches[1] }
        }
        if ($expected.Count -ne 1) { throw "Missing or invalid SHA-256 for $asset." }
        $actual = (Get-FileHash -LiteralPath $package -Algorithm SHA256).Hash
        if ($actual -ine $expected[0]) { throw 'SHA-256 mismatch; installation cancelled.' }
        Write-Host 'SHA-256 verified.'

        [void][IO.Directory]::CreateDirectory($dir)
        $target = Join-Path $dir 'dir-serve.exe'
        $stage = Join-Path $dir ('.swipe-install-' + [Guid]::NewGuid().ToString('N') + '.exe')
        # Extract only the exact executable, not arbitrary archive paths.
        Add-Type -AssemblyName System.IO.Compression.FileSystem
        $zip = [IO.Compression.ZipFile]::OpenRead($package)
        try {
            $entry = $zip.GetEntry('swipe.exe')
            if ($null -eq $entry -or $entry.Length -le 0) { throw 'The package has no executable.' }
            [IO.Compression.ZipFileExtensions]::ExtractToFile($entry, $stage, $false)
        } finally { $zip.Dispose() }
        $installedVersion = & $stage --version
        if ($LASTEXITCODE -ne 0) { throw 'The downloaded executable could not run.' }
        if ([IO.File]::Exists($target)) {
            $backup = Join-Path $dir ('.swipe-backup-' + [Guid]::NewGuid().ToString('N') + '.exe')
            try { [IO.File]::Replace($stage, $target, $backup); $replaced = $true }
            catch { throw "Could not replace $target. If Swipe is running, stop it first and retry. $($_.Exception.Message)" }
        } else { [IO.File]::Move($stage, $target) }
        Write-Host "Installed dir-serve $installedVersion at $target"
        $legacy = Join-Path $dir 'swipe.exe'
        $owned = -not [IO.File]::Exists($legacy) -and -not [IO.Directory]::Exists($legacy)
        if ([IO.File]::Exists($legacy)) {
            try { $owned = ((& $legacy --help 2>$null | Out-String) -match 'local file browser') } catch { $owned = $false }
        }
        if ($owned) {
            $aliasStage = Join-Path $dir ('.dir-serve-alias-' + [Guid]::NewGuid().ToString('N') + '.exe')
            try { New-Item -ItemType HardLink -Path $aliasStage -Target $target -ErrorAction Stop | Out-Null }
            catch { [IO.File]::Copy($target, $aliasStage, $false) }
            try {
                if ([IO.File]::Exists($legacy)) {
                    $aliasBackup = Join-Path $dir ('.dir-serve-alias-backup-' + [Guid]::NewGuid().ToString('N') + '.exe')
                    [IO.File]::Replace($aliasStage, $legacy, $aliasBackup)
                    $aliasReplaced = $true
                } else { [IO.File]::Move($aliasStage, $legacy) }
            } catch { Write-Warning "dir-serve installed but swipe alias could not be replaced. Stop old services and run the installer again. $($_.Exception.Message)" }
        } else { Write-Warning "Existing unrelated swipe command left unchanged: $legacy" }

        if ($env:SWIPE_NO_PATH -ne '1') {
            $userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
            if (($userPath -split ';' | ForEach-Object { $_.TrimEnd('\') }) -inotcontains $dir.TrimEnd('\')) {
                $newPath = if ([string]::IsNullOrWhiteSpace($userPath)) { $dir } else { $userPath.TrimEnd(';') + ';' + $dir }
                [Environment]::SetEnvironmentVariable('Path', $newPath, 'User')
            }
            if (($env:Path -split ';' | ForEach-Object { $_.TrimEnd('\') }) -inotcontains $dir.TrimEnd('\')) {
                $env:Path = $env:Path.TrimEnd(';') + ';' + $dir
            }
            Write-Host 'User PATH configured. Open a new terminal if needed.'
        }
        Write-Host 'Run dir-serve --help to get started. Use dir-serve upgrade or update to upgrade.'
    } finally {
        [Net.ServicePointManager]::SecurityProtocol = $oldTls
        if ($stage -and [IO.File]::Exists($stage)) { Remove-Item -LiteralPath $stage -Force -ErrorAction SilentlyContinue }
        # If replacement failed, preserve a backup rather than removing old data.
        if ($replaced -and $backup -and [IO.File]::Exists($backup)) {
            Remove-Item -LiteralPath $backup -Force -ErrorAction SilentlyContinue
        }
        if ($aliasStage -and [IO.File]::Exists($aliasStage)) { Remove-Item -LiteralPath $aliasStage -Force -ErrorAction SilentlyContinue }
        if ($aliasReplaced -and $aliasBackup -and [IO.File]::Exists($aliasBackup)) { Remove-Item -LiteralPath $aliasBackup -Force -ErrorAction SilentlyContinue }
        if ([IO.Directory]::Exists($tmp)) { Remove-Item -LiteralPath $tmp -Recurse -Force -ErrorAction SilentlyContinue }
    }
}
