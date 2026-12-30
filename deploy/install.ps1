# Installs Harmattan on Windows.
#
#   irm https://harmattan-fhir.github.io/harmattan/install.ps1 | iex
#   .\install.ps1 -From D:\                 without internet
#   .\install.ps1 -Uninstall
#
# It downloads one program, checks it against the published checksums, puts it in your own programs folder
# and looks for problems. It never asks for an administrator and sends nothing about you.
[CmdletBinding()]
param(
  [string]$Version = '',
  [string]$To = (Join-Path $env:LOCALAPPDATA 'Programs\Harmattan'),
  [string]$From = '',
  [switch]$NoPath,
  [switch]$Demo,
  [switch]$NoDemo,
  [switch]$Uninstall
)

function Install-Harmattan {
  $ErrorActionPreference = 'Stop'
  $ProgressPreference = 'SilentlyContinue'
  $releases = if ($env:HARMATTAN_FROM) { $env:HARMATTAN_FROM } else { 'https://github.com/harmattan-fhir/harmattan/releases' }
  $exe = Join-Path $To 'harmattan.exe'

  function Get-UserPath { @([Environment]::GetEnvironmentVariable('Path', 'User') -split ';' | Where-Object { $_ }) }

  if ($Uninstall) {
    $previous = Join-Path $To 'harmattan.previous.exe' # the copy an update keeps
    foreach ($f in $exe, $previous) {
      if ((Test-Path $f) -and "$(try { & $f version 2>$null } catch { '' })" -notlike 'harmattan *') {
        throw "$f is not Harmattan, or no longer runs, so nothing was removed. If it is yours to remove, delete it by hand."
      }
    }
    # The last holds the usage counts.
    foreach ($f in $exe, $previous, (Join-Path $env:APPDATA 'harmattan\counts.json')) {
      if (Test-Path $f) { Remove-Item $f }
    }
    foreach ($d in $To, (Join-Path $env:APPDATA 'harmattan')) {
      if ((Test-Path $d) -and -not (Get-ChildItem $d -Force)) { Remove-Item $d }
    }
    [Environment]::SetEnvironmentVariable('Path', ((Get-UserPath | Where-Object { $_ -ne $To }) -join ';'), 'User')
    Write-Host "Removed $exe"
    return
  }

  $Version = $Version -replace '^v', ''
  if ($Version -and $Version -notmatch '^[0-9][0-9A-Za-z.-]*$') { throw 'Write -Version as a number, such as 1.1.0.' }
  if (-not [Environment]::Is64BitOperatingSystem) { throw 'Harmattan needs 64-bit Windows.' }
  $on = 'windows_amd64' # Windows on Arm runs this too

  function Get-File($url, $file) {
    Write-Host "Getting $(Split-Path $url -Leaf)"
    if ($url -like '*.zip') { Write-Host 'On a slow connection this can take several minutes.' }
    try { Invoke-WebRequest -Uri $url -OutFile $file -UseBasicParsing }
    catch { throw "Cannot get $url. Check the internet connection, the version and this machine's clock ($(Get-Date)). Without internet, copy the release files here and use -From. It said: $($_.Exception.Message)" }
  }

  [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12
  $work = Join-Path ([IO.Path]::GetTempPath()) ('harmattan-' + [Guid]::NewGuid())
  New-Item -ItemType Directory -Path $work | Out-Null
  try {
    $sums = Join-Path $work 'SHA256SUMS'
    if ($From) { Copy-Item (Join-Path $From 'SHA256SUMS') $sums }
    elseif ($Version) { Get-File "$releases/download/v$Version/SHA256SUMS" $sums }
    else { Get-File "$releases/latest/download/SHA256SUMS" $sums }

    $name = if ($Version) { [regex]::Escape($Version) } else { '[0-9A-Za-z.-]+' }
    $line = Get-Content $sums | Where-Object { $_ -match "^[0-9a-f]{64}  harmattan_${name}_$on\.zip$" } | Select-Object -First 1
    if (-not $line) { throw "There is no Harmattan $Version for $on in this release." }
    $want, $file = $line -split '  ', 2
    $Version = $file -replace '^harmattan_', '' -replace "_$on\.zip$", ''

    $archive = Join-Path $work $file
    if ($From) { Copy-Item (Join-Path $From $file) $archive }
    else { Get-File "$releases/download/v$Version/$file" $archive }
    if ((Get-FileHash $archive -Algorithm SHA256).Hash.ToLower() -ne $want) {
      throw 'The download is damaged or was changed, so nothing was installed. Try again. If it happens twice, tell us.'
    }

    Expand-Archive $archive -DestinationPath (Join-Path $work 'out')
    New-Item -ItemType Directory -Force -Path $To | Out-Null
    try { Copy-Item (Join-Path $work 'out\harmattan.exe') $exe -Force }
    catch { throw "Cannot write $exe. Close Harmattan if it is running, then try again." }
    Write-Host "Installed Harmattan $Version at $exe"

    if (-not $NoPath) {
      if ((Get-UserPath) -notcontains $To) {
        [Environment]::SetEnvironmentVariable('Path', ((@(Get-UserPath) + $To) -join ';'), 'User')
        Write-Host 'Added it to your PATH. Other terminals see it once they are opened again.'
      }
      if (($env:Path -split ';') -notcontains $To) { $env:Path = "$env:Path;$To" }
    }
    & $exe doctor
    Write-Host 'To see it at work in a demo clinic: harmattan demo'
  }
  finally { Remove-Item $work -Recurse -Force }

  # Asks a person whether to open the demo clinic now. A script is never asked, and nothing extra is installed.
  $open = [bool]$Demo
  if (-not $Demo -and -not $NoDemo -and -not $env:CI -and [Environment]::UserInteractive -and -not [Console]::IsInputRedirected -and -not [Console]::IsOutputRedirected) {
    Write-Host 'Harmattan comes with a demo clinic: a pretend clinic system, with invented patients only.'
    # -NonInteractive cannot ask, and that is a no.
    try { $open = (Read-Host 'Open it now? [y/N]') -match '^(y|yes)$' } catch { $open = $false }
  }
  if ($open) { & $exe demo }
}

Install-Harmattan
