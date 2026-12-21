# Builds the standalone TANK Relay Android login app as a universal APK.
# It uses the TANK Relay product flavor and its Android-specific Flutter entry point.
param(
    [string]$FlutterExe = "$env:USERPROFILE\develop\flutter\bin\flutter.bat",
    [string]$OutputPath,
    [switch]$SkipPub
)
$ErrorActionPreference = 'Stop'

$root = Split-Path -Parent $PSScriptRoot
$app = Join-Path $root 'app'
$versionMatch = Select-String -Path (Join-Path $app 'pubspec.yaml') -Pattern '^version:\s*(\d+\.\d+\.\d+)'
if (-not $versionMatch) { throw 'Could not read app version from app\pubspec.yaml' }
$version = $versionMatch.Matches[0].Groups[1].Value
if (-not $OutputPath) {
    $OutputPath = Join-Path $root "dist\TANK-Relay-Login-Android-$version.apk"
}
$output = [IO.Path]::GetFullPath($OutputPath)
if (Test-Path -LiteralPath $output) {
    throw "Refusing to overwrite an existing APK: $output"
}
if (-not (Test-Path -LiteralPath $FlutterExe -PathType Leaf)) {
    throw "Flutter was not found at $FlutterExe. Pass -FlutterExe with flutter.bat."
}

if (-not $env:ANDROID_HOME) { $env:ANDROID_HOME = "$env:LOCALAPPDATA\Android\Sdk" }
$ndkMatch = Select-String -Path (Join-Path $app 'android\app\build.gradle.kts') -Pattern 'ndkVersion\s*=\s*"([^"]+)"'
if (-not $ndkMatch) { throw 'Could not read the Android NDK version from build.gradle.kts' }
if (-not $env:ANDROID_NDK_HOME) {
    $env:ANDROID_NDK_HOME = Join-Path $env:ANDROID_HOME "ndk\$($ndkMatch.Matches[0].Groups[1].Value)"
}
if (-not $env:JAVA_HOME) { $env:JAVA_HOME = "$env:ProgramFiles\Android\Android Studio\jbr" }
$env:PATH = "$(Split-Path -Parent $FlutterExe);$env:JAVA_HOME\bin;$env:PATH"

Push-Location $app
try {
    if (-not $SkipPub) {
        & $FlutterExe pub get --offline
        if ($LASTEXITCODE -ne 0) { throw 'flutter pub get --offline failed' }
    }
    & $FlutterExe build apk --release --no-pub --flavor tankRelay `
        --target lib/relay_android_main.dart "--dart-define=APP_VERSION=$version"
    if ($LASTEXITCODE -ne 0) { throw "Flutter Android build failed with exit code $LASTEXITCODE" }
} finally {
    Pop-Location
}

$apk = Join-Path $app 'build\app\outputs\flutter-apk\app-tankrelay-release.apk'
if (-not (Test-Path -LiteralPath $apk -PathType Leaf)) {
    throw "Flutter did not produce the TANK Relay APK at $apk"
}
New-Item -ItemType Directory -Force (Split-Path -Parent $output) | Out-Null
Copy-Item -LiteralPath $apk -Destination $output
Write-Host ("Built {0} ({1:N1} MB)" -f $output, ((Get-Item -LiteralPath $output).Length / 1MB))
