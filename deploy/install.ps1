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

  # Says whether a person is watching in a terminal that can show the picture. Everyone else gets plain lines.
  function Test-Drawing {
    if ($env:CI -or $env:NO_COLOR -or [Console]::IsOutputRedirected -or -not $Host.UI.SupportsVirtualTerminal) { return $false }
    try { [Console]::WindowWidth -ge 72 -and [Console]::WindowHeight -ge 14 } catch { $false }
  }

  # Draws one moment of the download, as install.sh does: dust blows past and settles into the Harmattan mark.
  # The blocks are written as numbers, because older PowerShell misreads them in a script from the web.
  function Get-Picture([long]$got, [long]$total, [double]$secs, [int]$n, [bool]$done) {
    $mark = '#............../###............/###............/###............/###............/####.....#...../######...###.../#######..####../###############/###..####..####/###...###...###/###...###...###/###...###...###/###...###...###/###...###...###/###...###...###' -split '/'
    $e = [string][char]27; $both = [string][char]0x2588; $top = [string][char]0x2580; $low = [string][char]0x2584
    $part = if ($done) { 1.0 } elseif ($total -gt 0) { [Math]::Min(1.0, $got / $total) } else { 0.0 }
    $spots = @(foreach ($y in 15..0) { foreach ($i in 0..14) { $x = ($i * 7 + ($y + 1) * 4) % 15; if ($mark[$y][$x] -eq '#') { , @(($x + 5), $y) } } })
    $dots = @{}
    $settled = [int][Math]::Floor($part * $spots.Count + 0.0001)
    for ($i = 0; $i -lt $settled; $i++) { $x, $y = $spots[$i]; $dots[$y * 26 + $x] = if ($y -lt 5) { 183 } elseif ($y -lt 10) { 141 } else { 99 } }
    if (-not $done) {
      foreach ($g in 1..22) {
        $x = [int][Math]::Floor($g * $g * 7 + $n * (0.5 + $g % 5 * 0.27)) % 26
        $y = ($g * 5 + [int][Math]::Floor(($x + 1 + $g * 3) / 8)) % 16
        if (-not $dots[$y * 26 + $x]) { $dots[$y * 26 + $x] = (44, 140, 103, 140, 103, 140)[$g % 6] }
      }
    }
    $full = [int][Math]::Floor($part * 30 + 0.0001)
    $bar = "$e[38;5;141m" + ($both * $full) + "$e[38;5;103m" + (([string][char]0x2591) * (30 - $full)) + "$e[0m"
    $mb = { param($b) ($b / 1000000).ToString('0.0', [Globalization.CultureInfo]::InvariantCulture) }
    $one = 'Connecting'; $two = ''
    if ($done) { $one = "$bar 100%"; $two = "$(& $mb $got) MB downloaded" }
    elseif ($total -gt 0) {
      $one = "$bar $([int][Math]::Floor($part * 100))%"; $two = "$(& $mb $got) of $(& $mb $total) MB"
      if ($secs -gt 2 -and $got -gt 0) {
        $wait = ($total - $got) * $secs / $got; $m = [int][Math]::Floor($wait / 60 + 0.5)
        $two += ', ' + $(if ($wait -lt 2) { 'a second left' } elseif ($wait -lt 60) { "$([int][Math]::Floor($wait)) seconds left" } elseif ($m -eq 1) { 'about 1 minute left' } else { "about $m minutes left" })
      }
    }
    elseif ($got -gt 0) { $one = "$(& $mb $got) MB so far" }
    $text = @{ 2 = "$e[1;38;5;141mHarmattan$e[0m $Version"; 4 = $one; 5 = $two }
    $s = New-Object Text.StringBuilder
    foreach ($r in 0..7) {
      foreach ($x in 0..25) {
        $a = $dots[2 * $r * 26 + $x]; $b = $dots[(2 * $r + 1) * 26 + $x]
        $cell = if (-not $a -and -not $b) { ' ' } elseif ($a -eq $b) { "$e[38;5;${a}m$both$e[0m" } elseif (-not $b) { "$e[38;5;${a}m$top$e[0m" } elseif (-not $a) { "$e[38;5;${b}m$low$e[0m" } else { "$e[38;5;${a};48;5;${b}m$top$e[0m" }
        [void]$s.Append($cell)
      }
      [void]$s.Append('  ' + $text[$r] + "$e[K`n")
    }
    $s.ToString()
  }

  function Get-Drawn($url, $file) {
    $e = [string][char]27; $n = 0; $got = 0L; $ask = $null; $in = $null; $to = $null; $answer = $null
    $began = [Diagnostics.Stopwatch]::StartNew(); $last = -1000
    [Console]::Write("$e[?25l" + (Get-Picture 0 0 0 0 $false))
    try {
      $ask = [Net.WebRequest]::Create($url)
      $wait = $ask.BeginGetResponse($null, $null)
      while (-not $wait.AsyncWaitHandle.WaitOne(100)) {
        if ($began.Elapsed.TotalSeconds -ge 100) { $ask.Abort(); throw 'the server did not answer in 100 seconds' }
        $n++; [Console]::Write("$e[8A" + (Get-Picture 0 0 0 $n $false))
      }
      $answer = $ask.EndGetResponse($wait)
      $in = $answer.GetResponseStream(); $to = [IO.File]::Create($file); $some = New-Object byte[] 65536
      do {
        # Short waits, here and above, keep the dust moving and let Ctrl+C through.
        $read = $in.ReadAsync($some, 0, $some.Length)
        while (-not $read.Wait(100)) { $n++; [Console]::Write("$e[8A" + (Get-Picture $got $answer.ContentLength $began.Elapsed.TotalSeconds $n $false)) }
        $to.Write($some, 0, $read.Result); $got += $read.Result
        if ($began.ElapsedMilliseconds - $last -ge 100) {
          $last = $began.ElapsedMilliseconds; $n++
          [Console]::Write("$e[8A" + (Get-Picture $got $answer.ContentLength $began.Elapsed.TotalSeconds $n $false))
        }
      } while ($read.Result -gt 0)
      if ($answer.ContentLength -gt 0 -and $got -ne $answer.ContentLength) { throw 'the download stopped early' }
      [Console]::Write("$e[8A" + (Get-Picture $got $got $began.Elapsed.TotalSeconds $n $true))
    }
    finally {
      if ($ask) { $ask.Abort() } # it may still be waiting for an answer
      foreach ($open in $to, $in, $answer) { if ($open) { $open.Dispose() } }
      [Console]::Write("$e[?25h`n")
    }
  }

  function Get-File($url, $file) {
    try {
      $drawn = Test-Drawing
      if ($drawn -and $url -like '*.zip') { Get-Drawn $url $file; return }
      if (-not $drawn) { Write-Host "Getting $(Split-Path $url -Leaf)" }
      if ($url -like '*.zip') { Write-Host 'On a slow connection this can take several minutes.' }
      Invoke-WebRequest -Uri $url -OutFile $file -UseBasicParsing
    }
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
