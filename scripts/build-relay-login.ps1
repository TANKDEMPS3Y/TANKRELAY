# Builds TANK-Relay-Login.exe as a portable Windows 10/11 AMD64 folder, ZIP,
# SHA-256 manifests, and checks the extracted copy with a short GUI launch.
# Run in Windows PowerShell 5.1 or PowerShell 7. Flutter 3.50.3 / Dart 3.14.3
# is the validated toolchain.
# The WSL Go toolchain cross-compiles the restricted Windows Core.
#
# Flutter's Windows plugin generation normally uses directory symlinks. On a
# Windows account without that privilege, this script uses NTFS directory
# junctions, which Flutter recognizes as links and which need no elevation.
# It leaves any pre-existing plugin link or non-link untouched.
#
# Existing output paths are refused. No user-data directory is copied.
# Examples:
#   .\scripts\build-relay-login.ps1
#   .\scripts\build-relay-login.ps1 -SkipPub
#   .\scripts\build-relay-login.ps1 -FlutterExe C:\src\flutter\bin\flutter.bat
#   .\scripts\build-relay-login.ps1 -WslGoBin /path/to/go/bin
#Requires -Version 5.1
param(
    [string]$FlutterExe = "$env:USERPROFILE\develop\flutter\bin\flutter.bat",
    [string]$WslGoBin = '',
    [string]$OutputDirectory,
    [switch]$SkipPub,
    [switch]$SkipLaunchTest
)
$ErrorActionPreference = 'Stop'
$utf8NoBom = [System.Text.UTF8Encoding]::new($false)

function Get-PortableRelativePath {
    param([string]$BasePath, [string]$TargetPath)
    $baseFull = [IO.Path]::GetFullPath($BasePath)
    if (-not $baseFull.EndsWith([IO.Path]::DirectorySeparatorChar.ToString())) {
        $baseFull += [IO.Path]::DirectorySeparatorChar
    }
    $baseUri = [Uri]$baseFull
    $targetUri = [Uri][IO.Path]::GetFullPath($TargetPath)
    [Uri]::UnescapeDataString($baseUri.MakeRelativeUri($targetUri).ToString()).Replace('/', '\')
}

function Write-Utf8NoBom {
    param([string]$Path, [string[]]$Lines)
    [IO.File]::WriteAllLines($Path, $Lines, $utf8NoBom)
}

function Remove-DirectoryWithRetry {
    param([string]$Path, [int]$Attempts = 8)
    for ($attempt = 1; $attempt -le $Attempts; $attempt++) {
        if (-not (Test-Path -LiteralPath $Path)) { return }
        try {
            Remove-Item -LiteralPath $Path -Recurse -Force -ErrorAction Stop
            return
        } catch {
            if ($attempt -eq $Attempts) {
                throw "Could not remove temporary validation data after $Attempts attempts: $Path ($($_.Exception.Message))"
            }
            Start-Sleep -Milliseconds (250 * $attempt)
        }
    }
}

function ConvertTo-WslPath {
    param([string]$Path)
    $full = [IO.Path]::GetFullPath($Path)
    if ($full -notmatch '^([A-Za-z]):\\(.*)$') {
        throw "Only local drive paths can be mapped into WSL: $full"
    }
    '/mnt/' + $Matches[1].ToLowerInvariant() + '/' + $Matches[2].Replace('\', '/')
}

$root = Split-Path -Parent $PSScriptRoot
$app = Join-Path $root 'app'
$versionMatch = Select-String -Path (Join-Path $app 'pubspec.yaml') -Pattern '^version:\s*(\d+\.\d+\.\d+)'
if (-not $versionMatch) { throw 'Could not read app version from app\pubspec.yaml' }
$version = $versionMatch.Matches[0].Groups[1].Value
if (-not $OutputDirectory) { $OutputDirectory = Join-Path $root 'dist\TANK-Relay-Login' }
$out = [IO.Path]::GetFullPath($OutputDirectory)
$zip = Join-Path (Split-Path -Parent $out) 'TANK-Relay-Login-Windows-x64.zip'
$externalSums = Join-Path (Split-Path -Parent $out) 'TANK-Relay-Login-SHA256SUMS.txt'
foreach ($path in @($out, $zip, $externalSums)) {
    if (Test-Path -LiteralPath $path) { throw "Refusing to overwrite existing output: $path" }
}
if (-not (Test-Path -LiteralPath $FlutterExe -PathType Leaf)) {
    throw "Flutter was not found at $FlutterExe. Pass -FlutterExe with the Flutter 3.50.3 flutter.bat path."
}

function Ensure-WindowsPluginJunctions {
    $manifest = Join-Path $app '.flutter-plugins-dependencies'
    if (-not (Test-Path -LiteralPath $manifest -PathType Leaf)) {
        throw 'Flutter plugin metadata is missing; run flutter pub get first.'
    }
    $metadata = Get-Content -LiteralPath $manifest -Raw | ConvertFrom-Json
    $linkRoot = Join-Path $app 'windows\flutter\ephemeral\.plugin_symlinks'
    New-Item -ItemType Directory -Force -Path $linkRoot | Out-Null
    foreach ($plugin in $metadata.plugins.windows) {
        $link = Join-Path $linkRoot $plugin.name
        $target = [IO.Path]::GetFullPath($plugin.path)
        if (Test-Path -LiteralPath $link) {
            $item = Get-Item -LiteralPath $link
            if ($item.LinkType -notin @('Junction', 'SymbolicLink')) {
                throw "Flutter plugin path is occupied by a non-link; left it untouched: $link"
            }
            $actual = [IO.Path]::GetFullPath([string](@($item.Target)[0]))
            if (-not [string]::Equals($actual.TrimEnd('\'), $target.TrimEnd('\'), [StringComparison]::OrdinalIgnoreCase)) {
                throw "Flutter plugin link points to a different package; left it untouched: $link"
            }
            continue
        }
        if (-not (Test-Path -LiteralPath $target -PathType Container)) {
            throw "Flutter plugin package is missing: $target"
        }
        New-Item -ItemType Junction -Path $link -Target $target | Out-Null
    }
}

Push-Location $app
try {
    $env:PATH = "$(Split-Path -Parent $FlutterExe);$env:PATH"
    if (-not $SkipPub) {
        $pubOutput = & $FlutterExe pub get --offline 2>&1
        $pubExit = $LASTEXITCODE
        $pubOutput | ForEach-Object { Write-Host $_ }
        if ($pubExit -ne 0) {
            $combined = $pubOutput -join "`n"
            if ($combined -notmatch 'Building with plugins requires symlink support') {
                throw "flutter pub get failed with exit code $pubExit"
            }
            # pub get has already resolved and written its plugin metadata. Its
            # final native step failed only because this account cannot create
            # symbolic links; complete that step with equivalent junctions.
            Ensure-WindowsPluginJunctions
        }
    }
    Ensure-WindowsPluginJunctions

    $oldRelayDefine = $env:TANK_RELAY_LOGIN
    try {
        $env:TANK_RELAY_LOGIN = '1'
        & $FlutterExe build windows --release --no-pub --target lib/relay_main.dart "--build-name=$version"
        if ($LASTEXITCODE -ne 0) { throw "Flutter Windows build failed with exit code $LASTEXITCODE" }
    } finally {
        if ($null -eq $oldRelayDefine) { Remove-Item Env:TANK_RELAY_LOGIN -ErrorAction SilentlyContinue }
        else { $env:TANK_RELAY_LOGIN = $oldRelayDefine }
    }
} finally { Pop-Location }

New-Item -ItemType Directory -Force $out | Out-Null
$release = Join-Path $app 'build\windows\x64\runner\Release'
if (-not (Test-Path -LiteralPath (Join-Path $release 'TANK-Relay-Login.exe') -PathType Leaf)) {
    throw 'The Release output does not contain TANK-Relay-Login.exe.'
}
$robocopyOutput = & robocopy.exe $release $out /E /COPY:DAT /DCOPY:DAT /R:2 /W:1 /NFL /NDL /NJH /NJS
$robocopyExit = $LASTEXITCODE
if ($robocopyExit -ge 8) {
    $robocopyOutput | ForEach-Object { Write-Host $_ }
    throw "Could not copy Flutter Release files into the portable directory (robocopy $robocopyExit)."
}
$coreDirectory = Join-Path $out 'core'
New-Item -ItemType Directory -Force $coreDirectory | Out-Null

# Build with Go installed in WSL (or specify its bin directory with -WslGoBin).
# No native Windows Go installation is required.
$wslRoot = ConvertTo-WslPath $root
$wslCore = ConvertTo-WslPath $coreDirectory
$wslQuote = { param([string]$Value) "'" + $Value.Replace("'", "'\''") + "'" }
$quotedRoot = & $wslQuote $wslRoot
$quotedCore = & $wslQuote $wslCore
$goPathPrefix = ''
if ($WslGoBin) {
    $quotedGoBin = & $wslQuote $WslGoBin
    $goPathPrefix = "export PATH=${quotedGoBin}:`$PATH; "
}
$goCommand = "set -e; ${goPathPrefix}command -v go >/dev/null || { echo 'Go is required in WSL; install it or pass -WslGoBin.' >&2; exit 127; }; cd $quotedRoot/core && GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -buildvcs=false -ldflags='-s -w' -o $quotedCore/arman-vpn-core.exe ./cmd/arman-vpn-core"
& wsl.exe -- bash -lc $goCommand
if ($LASTEXITCODE -ne 0) { throw "WSL Windows Core build failed with exit code $LASTEXITCODE" }

$required = @(
    'TANK-Relay-Login.exe',
    'flutter_windows.dll',
    'd3dcompiler_47.dll',
    'data\icudtl.dat',
    'data\flutter_assets\AssetManifest.bin',
    'core\arman-vpn-core.exe'
)
foreach ($relative in $required) {
    if (-not (Test-Path -LiteralPath (Join-Path $out $relative) -PathType Leaf)) {
        throw "Portable bundle is missing required file: $relative"
    }
}
foreach ($runtime in @('msvcp140.dll', 'vcruntime140.dll', 'vcruntime140_1.dll')) {
    if (-not (Test-Path -LiteralPath (Join-Path $out $runtime) -PathType Leaf)) {
        throw "Portable bundle is missing the Visual C++ runtime: $runtime"
    }
}
Write-Utf8NoBom -Path (Join-Path $out 'VERSION.txt') -Lines @(
    'TANK Relay Login'
    "Version: $version"
    'Platform: Windows 10/11 AMD64'
    'Build type: portable directory'
)
Write-Utf8NoBom -Path (Join-Path $out 'README.txt') -Lines @(
    'TANK Relay Login - Windows 10/11 AMD64'
    ''
    'Requires Microsoft Edge WebView2 Runtime. Install the Evergreen Runtime from:'
    'https://developer.microsoft.com/microsoft-edge/webview2/'
    ''
    'On the Linux server, run: sudo tankrelay accounts add'
    'Keep the terminal open. Enter its full one-time upload URL and session password in this app.'
    'Mozilla sign-in, CAPTCHA and confirmation happen in the embedded Mozilla browser page.'
    'Close the server firewall rule for TCP/8080 when the transfer ends.'
    ''
    'This app does not start a VPN or change Windows proxy, registry, service, or autostart settings.'
    'See WINDOWS-LOGIN.md in the TANK Relay source repository for full instructions.'
)

# Hash every portable file except the manifest itself. The manifest uses the
# standard sha256sum format and relative paths, so it works after extraction.
$internalSums = Join-Path $out 'SHA256SUMS.txt'
$lines = foreach ($file in Get-ChildItem -LiteralPath $out -File -Recurse | Where-Object FullName -ne $internalSums | Sort-Object FullName) {
    $relative = (Get-PortableRelativePath -BasePath $out -TargetPath $file.FullName).Replace('\', '/')
    $hash = (Get-FileHash -LiteralPath $file.FullName -Algorithm SHA256).Hash.ToLowerInvariant()
    "$hash *$relative"
}
Write-Utf8NoBom -Path $internalSums -Lines $lines
Compress-Archive -LiteralPath $out -DestinationPath $zip -CompressionLevel Optimal
$outerLines = foreach ($file in @($zip, $internalSums)) {
    $relative = (Get-PortableRelativePath -BasePath (Split-Path -Parent $out) -TargetPath $file).Replace('\', '/')
    $hash = (Get-FileHash -LiteralPath $file -Algorithm SHA256).Hash.ToLowerInvariant()
    "$hash *$relative"
}
Write-Utf8NoBom -Path $externalSums -Lines $outerLines

# Reopen and verify all checksums from the actual ZIP extraction. This catches
# missing DLLs/assets and archive path errors before any release is reported.
$validationRoot = Join-Path $env:TEMP ("tank-relay-login-validation-" + [guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Path $validationRoot | Out-Null
$process = $null
try {
    Expand-Archive -LiteralPath $zip -DestinationPath $validationRoot
    $extracted = Join-Path $validationRoot (Split-Path -Leaf $out)
    foreach ($line in Get-Content -LiteralPath (Join-Path $extracted 'SHA256SUMS.txt')) {
        if ($line -notmatch '^([0-9a-f]{64}) \*(.+)$') { throw "Malformed checksum line: $line" }
        $expected, $relative = $Matches[1], $Matches[2].Replace('/', '\')
        $candidate = [IO.Path]::GetFullPath((Join-Path $extracted $relative))
        if (-not $candidate.StartsWith($extracted.TrimEnd('\') + '\', [StringComparison]::OrdinalIgnoreCase)) {
            throw "Checksum path escapes the extracted bundle: $relative"
        }
        $actual = (Get-FileHash -LiteralPath $candidate -Algorithm SHA256).Hash.ToLowerInvariant()
        if ($actual -ne $expected) { throw "Extracted checksum mismatch: $relative" }
    }
    if (-not $SkipLaunchTest) {
        $beforeTemp = @(Get-ChildItem -LiteralPath $env:TEMP -Directory -Filter 'tank-relay-login-*' -ErrorAction SilentlyContinue | ForEach-Object FullName)
        $beforeCore = @(Get-Process -Name 'arman-vpn-core' -ErrorAction SilentlyContinue | ForEach-Object Id)
        $process = Start-Process -FilePath (Join-Path $extracted 'TANK-Relay-Login.exe') -PassThru
        $windowReady = $false
        $windowDeadline = [DateTime]::UtcNow.AddSeconds(20)
        do {
            $process.Refresh()
            if ($process.HasExited) {
                throw "The extracted GUI exited during startup with code $($process.ExitCode)."
            }
            if ($process.MainWindowHandle -ne 0 -and $process.MainWindowTitle -eq 'TANK Relay Login') {
                $windowReady = $true
                break
            }
            Start-Sleep -Milliseconds 200
        } while ([DateTime]::UtcNow -lt $windowDeadline)
        if (-not $windowReady) {
            throw "The extracted GUI window title was '$($process.MainWindowTitle)'."
        }
        Start-Sleep -Seconds 3
        if ($process.HasExited) { throw "The extracted GUI exited early with code $($process.ExitCode)." }
        if (-not $process.CloseMainWindow()) { throw 'Could not close the extracted GUI window cleanly.' }
        if (-not $process.WaitForExit(20000)) {
            Stop-Process -Id $process.Id -Force -ErrorAction SilentlyContinue
            throw 'The extracted GUI did not finish its normal close path.'
        }
        $afterCore = @(Get-Process -Name 'arman-vpn-core' -ErrorAction SilentlyContinue | ForEach-Object Id)
        if (@($afterCore | Where-Object { $_ -notin $beforeCore }).Count -gt 0) {
            throw 'The login form started a Core before a login attempt.'
        }
        Start-Sleep -Milliseconds 500
        $leftovers = @(Get-ChildItem -LiteralPath $env:TEMP -Directory -Filter 'tank-relay-login-*' -ErrorAction SilentlyContinue | Where-Object FullName -notin $beforeTemp)
        if ($leftovers.Count -gt 0) { throw "The extracted GUI left temporary data behind: $($leftovers.FullName -join ', ')" }
    }
} finally {
    if ($process -and -not $process.HasExited) {
        Stop-Process -Id $process.Id -Force -ErrorAction SilentlyContinue
    }
    if (Test-Path -LiteralPath $validationRoot) {
        Remove-DirectoryWithRetry -Path $validationRoot
    }
}

Write-Host "Portable directory: $out"
Write-Host "Portable ZIP:       $zip"
Write-Host "SHA-256 manifest:   $externalSums"
if ($SkipLaunchTest) { Write-Host 'Extracted-directory GUI launch: skipped by request' }
else { Write-Host 'Extracted-directory checksum and GUI close/cleanup smoke test: PASS' }
