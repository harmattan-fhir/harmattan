#!/bin/sh
# Installs Harmattan on Linux and macOS.
#
#   curl -fsSL https://harmattan-fhir.github.io/harmattan/install.sh | sh
#   sh install.sh --from /media/usb        without internet
#   sh install.sh --uninstall
#
# It downloads one program, checks it against the published checksums, puts it in ~/.local/bin and
# looks for problems. It never asks for an administrator and sends nothing about you.
set -eu

main() {
  releases="${HARMATTAN_FROM:-https://github.com/harmattan-fhir/harmattan/releases}"
  to="${HARMATTAN_TO:-$HOME/.local/bin}"
  version=""
  from=""
  fix="--fix"
  remove=""
  demo="${HARMATTAN_DEMO:-ask}"
  while [ $# -gt 0 ]; do
    case "$1" in
      --version | --to | --from)
        [ $# -gt 1 ] || stop "$1 needs a value after it"
        case "$1" in
          --version) version="${2#v}" ;;
          --to) to="$2" ;;
          --from) from="$2" ;;
        esac
        shift 2
        ;;
      --no-path) fix="" && shift ;;
      --demo) demo=yes && shift ;;
      --no-demo) demo=no && shift ;;
      --uninstall) remove=yes && shift ;;
      -h | --help) usage && return 0 ;;
      *) stop "there is no option $1. See them all with --help" ;;
    esac
  done
  case "$version" in
    "") ;;
    *[!0-9A-Za-z.-]* | .* | -*) stop "write --version as a number, such as 1.1.0" ;;
  esac

  if [ -n "$remove" ]; then
    uninstall
    return 0
  fi

  platform
  if [ -e "$to/harmattan" ]; then
    ours "$to/harmattan" || stop "$to/harmattan is already there and is not Harmattan. Choose another folder with --to"
  fi
  mkdir -p "$to" 2>/dev/null || stop "cannot make the folder $to. Choose one you own with --to"
  # Work beside the final place, so the last step is one move and a power cut leaves the old copy or the new one.
  work=$(mktemp -d "$to/.harmattan-XXXXXX" 2>/dev/null) || stop "cannot write in $to. Choose a folder you own with --to"
  pid=""
  drawing=""
  trap 'leave' EXIT
  trap 'exit 130' HUP INT TERM

  if [ -n "$from" ]; then
    [ -f "$from/SHA256SUMS" ] || stop "$from has no SHA256SUMS. Copy it there from the release, beside the archive"
    cp "$from/SHA256SUMS" "$work/SHA256SUMS"
  elif [ -n "$version" ]; then
    get "$releases/download/v$version/SHA256SUMS" "$work/SHA256SUMS"
  else
    get "$releases/latest/download/SHA256SUMS" "$work/SHA256SUMS"
  fi

  # The list names every file, so it also tells us the newest version.
  file=$(sed -n "s/^[0-9a-f]\{64\}  \(harmattan_${version:-[0-9A-Za-z.-]*}_$on\.tar\.gz\)\$/\1/p" "$work/SHA256SUMS" | head -n 1)
  [ -n "$file" ] || stop "there is no Harmattan ${version:+$version }for $on in this release"
  want=$(sed -n "s/^\([0-9a-f]\{64\}\)  $file\$/\1/p" "$work/SHA256SUMS" | head -n 1)
  version=${file#harmattan_}
  version=${version%"_$on.tar.gz"}

  if [ -n "$from" ]; then
    [ -f "$from/$file" ] || stop "$from has no $file"
    cp "$from/$file" "$work/$file"
  else
    get "$releases/download/v$version/$file" "$work/$file"
  fi
  [ "$(sum "$work/$file")" = "$want" ] || stop "the download is damaged or was changed, so nothing was installed. Try again. If it happens twice, tell us"

  tar -xzf "$work/$file" -C "$work" harmattan || stop "the archive could not be opened"
  chmod 755 "$work/harmattan"
  if [ "$os" = darwin ] && [ -n "$from" ] && xattr -p com.apple.quarantine "$work/harmattan" >/dev/null 2>&1; then
    stop "macOS blocks this copy because a browser or app downloaded it. Install with curl, as at the top of this script. Or, if you trust where it came from, run: xattr -d com.apple.quarantine \"$from/$file\" and try again"
  fi
  said=$("$work/harmattan" version 2>&1) || stop "the program will not run from $to. If that disk refuses to run programs, choose another folder with --to. It said: $said"
  mv -f "$work/harmattan" "$to/harmattan"

  say "Installed ${said%%,*} at $to/harmattan"
  say ""
  # Finds and mends what would stop it working, such as a folder missing from PATH.
  # shellcheck disable=SC2086
  "$to/harmattan" doctor $fix || true
  say ""
  say "To see it at work in a demo clinic: harmattan demo"
  say "To remove it: sh install.sh --uninstall"
  offer
}

# offer asks a person whether to open the demo clinic now. A script is never asked, and nothing extra is installed.
offer() {
  if [ "$demo" = ask ] && [ -z "${CI:-}" ] && [ -t 1 ] && (: </dev/tty) 2>/dev/null; then
    say ""
    say "Harmattan comes with a demo clinic: a pretend clinic system, with invented patients only."
    printf 'Open it now? [y/N] '
    read -r reply </dev/tty || reply=""
    case "$reply" in
      [Yy] | [Yy][Ee][Ss]) demo=yes ;;
    esac
  fi
  if [ "$demo" = yes ]; then
    rm -rf "$work"
    say ""
    "$to/harmattan" demo || say "Harmattan is installed, but the demo clinic stopped. To try it again: harmattan demo"
  fi
}

usage() {
  cat <<'TEXT'
Installs Harmattan on Linux and macOS.

  --version 1.1.0   this version, not the newest
  --to folder       somewhere other than ~/.local/bin
  --from folder     use files already here, for a machine without internet
  --no-path         leave your PATH alone
  --demo            open the demo clinic when it is installed
  --no-demo         do not ask about the demo clinic
  --uninstall       remove it

To read it before you run it, download it first: curl -fsSLO <address>
TEXT
}

say() { printf '%s\n' "$*"; }

stop() {
  printf 'Error: %s.\n' "$*" >&2
  exit 1
}

# show_cursor never fails, because the terminal may be gone and the folder must still be removed.
show_cursor() { printf '\033[?25h\n' >&2 2>/dev/null || true; }

# leave stops a download that is still running, shows the cursor again and removes the working folder.
leave() {
  if [ -n "$pid" ]; then kill "$pid" 2>/dev/null || true; fi
  if [ -n "$drawing" ]; then show_cursor; fi
  rm -rf "$work"
}

has() { command -v "$1" >/dev/null 2>&1; }

platform() {
  case "$(uname -s)" in
    Linux) os=linux ;;
    Darwin) os=darwin ;;
    MINGW* | MSYS* | CYGWIN*) stop "this is Windows. Use install.ps1 in PowerShell" ;;
    *) stop "there is no ready copy for $(uname -s). Build it with Go: go build ./cmd/harmattan" ;;
  esac
  case "$(uname -m)" in
    x86_64 | amd64) cpu=amd64 ;;
    aarch64 | arm64) cpu=arm64 ;;
    *) stop "there is no ready copy for $(uname -m). Build it with Go: go build ./cmd/harmattan" ;;
  esac
  # An Intel terminal on an Apple chip says x86_64.
  if [ "$os$cpu" = darwinamd64 ] && [ "$(sysctl -n sysctl.proc_translated 2>/dev/null || true)" = 1 ]; then
    cpu=arm64
  fi
  on="${os}_$cpu"
}

# get downloads one file, and turns a failure into something a person can act on.
get() {
  code=0
  if has curl; then
    case "$1" in
      *.tar.gz)
        if can_draw; then
          fetch "$1" "$2" || code=$?
        else
          say "Getting ${1##*/}"
          say "On a slow connection this can take several minutes."
          curl -fsSL --proto-redir '=https' --retry 3 --connect-timeout 15 -o "$2" "$1" 2>/dev/null || code=$?
        fi
        ;;
      *) curl -fsSL --proto-redir '=https' --retry 3 --connect-timeout 15 -o "$2" "$1" 2>/dev/null || code=$? ;;
    esac
    case "$code" in
      0) return 0 ;;
      22) stop "${1##*/} is not at $1. Check the version, or look at the releases page" ;;
      5 | 6 | 7 | 28) stop "cannot reach the download. Check the internet connection, or set https_proxy if you use a proxy. Without internet, copy the release files here and use --from <folder>" ;;
      35 | 51 | 58 | 60) stop "the secure connection failed. This is often a wrong clock: this machine says $(date '+%d %B %Y %H:%M'). Correct it and try again" ;;
      23) stop "the disk is full, or it cannot be written to" ;;
      *) stop "the download stopped (curl code $code). Try again, or use --from <folder>" ;;
    esac
  elif has wget; then
    say "Getting ${1##*/}"
    case "$1" in *.tar.gz) say "On a slow connection this can take several minutes." ;; esac
    wget -q -O "$2" "$1" || stop "cannot get $1. Check the internet connection and the version. Without internet, use --from <folder>"
  else
    stop "this needs curl or wget. Install one, or copy the release files here and use --from <folder>"
  fi
}

# can_draw says whether a person is watching in a terminal that can show the picture. Everyone else gets plain lines.
can_draw() {
  if [ ! -t 2 ] || [ -n "${CI:-}${NO_COLOR:-}" ] || ! has awk; then return 1; fi
  case "${TERM:-dumb}" in *256color* | xterm-kitty | xterm-ghostty | alacritty) ;; *) return 1 ;; esac
  case "${LC_ALL:-${LC_CTYPE:-${LANG:-}}}" in *[Uu][Tt][Ff]8* | *[Uu][Tt][Ff]-8*) ;; *) return 1 ;; esac
  size=$(stty size </dev/tty 2>/dev/null) || return 1
  [ "${size% *}" -ge 14 ] && [ "${size#* }" -ge 72 ]
}

# fetch downloads in the background and draws until it ends: dust blows past and settles into the Harmattan mark.
fetch() {
  : >"$work/heads"
  : >"$2"
  curl -fsSL --proto-redir '=https' --retry 3 --connect-timeout 15 -D "$work/heads" -o "$2" "$1" 2>/dev/null &
  pid=$!
  began=$(date +%s)
  frame=0
  drawing=yes
  printf '\033[?25l' >&2
  while kill -0 "$pid" 2>/dev/null; do
    draw "$2" ""
    frame=$((frame + 1))
    sleep 0.1 2>/dev/null || sleep 1
  done
  ended=0
  wait "$pid" || ended=$?
  pid=""
  if [ "$ended" = 0 ]; then draw "$2" yes; fi
  show_cursor
  drawing=""
  return "$ended"
}

# draw shows one picture. The sizes are the real ones: what is on the disk, and what the server said is coming.
draw() {
  # shellcheck disable=SC2012 # ls gives the size without reading the file, on every system
  ls -ln "$1" | awk -v frame="$frame" -v done="$2" -v secs="$(($(date +%s) - began))" -v version="$version" '
    function mb(n) { return sprintf("%.1f", n / 1000000) }
    function left(s) {
      if (s < 60) return (s < 2 ? "a second" : int(s) " seconds") " left"
      s = int(s / 60 + 0.5)
      return "about " s (s == 1 ? " minute" : " minutes") " left"
    }
    function paint(top, low) {
      if (!top && !low) return " "
      if (top == low) return "\033[38;5;" top "m█\033[0m"
      if (!low) return "\033[38;5;" top "m▀\033[0m"
      if (!top) return "\033[38;5;" low "m▄\033[0m"
      return "\033[38;5;" top ";48;5;" low "m▀\033[0m"
    }
    FNR == NR && FILENAME != "-" { if ($1 ~ /^HTTP\//) total = 0; if (tolower($1) == "content-length:" && $2 + 0 > 0) total = $2 + 0; next }
    { got = $5 }
    END {
      wide = 26; high = 16
      n = split("#............../###............/###............/###............/###............/####.....#...../######...###.../#######..####../###############/###..####..####/###...###...###/###...###...###/###...###...###/###...###...###/###...###...###/###...###...###", mark, "/")
      part = done ? 1 : (total ? got / total : 0)
      if (part > 1) part = 1
      # Count the pixels of the mark, lowest first, and settle as many as the download has earned.
      for (y = high; y >= 1; y--) for (i = 0; i < 15; i++) {
        x = (i * 7 + y * 4) % 15 + 1
        if (substr(mark[y], x, 1) == "#") { all++; spot[all] = y "," (x + 5) }
      }
      for (i = 1; i <= int(part * all + 0.0001); i++) {
        split(spot[i], at, ",")
        dot[spot[i]] = at[1] < 6 ? 183 : (at[1] < 11 ? 141 : 99)
      }
      # Dust: each grain keeps its height and speed, and dips a little as it goes.
      if (!done) for (g = 1; g <= 22; g++) {
        x = int(g * g * 7 + frame * (0.5 + g % 5 * 0.27)) % wide + 1
        y = (g * 5 + int((x + g * 3) / 8)) % high + 1
        if (!((y "," x) in dot)) dot[y "," x] = g % 6 ? (g % 2 ? 140 : 103) : 44
      }
      bar = 30; full = int(part * bar + 0.0001)
      for (i = 1; i <= bar; i++) line = line (i <= full ? "\033[38;5;141m█" : "\033[38;5;103m░")
      text[3] = "\033[1;38;5;141mHarmattan\033[0m " version
      if (done) { text[5] = line "\033[0m 100%"; text[6] = mb(got) " MB downloaded" }
      else if (total) {
        text[5] = line "\033[0m " int(part * 100) "%"
        text[6] = mb(got) " of " mb(total) " MB"
        if (secs > 2 && got) text[6] = text[6] ", " left((total - got) * secs / got)
      } else text[5] = got ? mb(got) " MB so far" : "Connecting"
      if (frame) out = "\033[8A"
      for (r = 1; r <= 8; r++) {
        out = out "\r"
        for (x = 1; x <= wide; x++) out = out paint(dot[(2 * r - 1) "," x], dot[(2 * r) "," x])
        out = out "  " text[r] "\033[K\n"
      }
      printf "%s", out
    }' "$work/heads" - >&2
}

sum() {
  if has sha256sum; then
    sha256sum "$1" | cut -d ' ' -f 1
  elif has shasum; then
    shasum -a 256 "$1" | cut -d ' ' -f 1
  elif has openssl; then
    openssl dgst -sha256 "$1" | sed 's/.* //'
  else
    stop "cannot check the download, because this machine has no sha256sum, shasum or openssl"
  fi
}

# ours says whether a program is Harmattan, so that no other one is replaced or removed.
ours() {
  case "$("$1" version 2>/dev/null </dev/null || true)" in
    "harmattan "*) return 0 ;;
  esac
  return 1
}

uninstall() {
  if [ ! -e "$to/harmattan" ] && [ ! -e "$to/harmattan.previous" ]; then
    say "Harmattan is not installed in $to"
    return 0
  fi
  for f in "$to/harmattan" "$to/harmattan.previous"; do
    if [ -e "$f" ] && ! ours "$f"; then
      stop "$f is not Harmattan, or no longer runs, so nothing was removed. If it is yours to remove, delete it by hand"
    fi
  done
  rm -f "$to/harmattan" "$to/harmattan.previous" # the second is the copy an update keeps
  for d in "${XDG_CONFIG_HOME:-$HOME/.config}/harmattan" "$HOME/Library/Application Support/harmattan"; do
    rm -f "$d/counts.json"
    rmdir "$d" 2>/dev/null || true # only when nothing else is in it
  done
  for f in "$HOME/.zshrc" "$HOME/.bashrc" "$HOME/.bash_profile" "$HOME/.profile" "$HOME/.config/fish/conf.d/harmattan.fish"; do
    if [ -f "$f" ] && grep -q ' # Harmattan$' "$f"; then
      kept=$(mktemp)
      grep -v ' # Harmattan$' "$f" >"$kept" || true
      cat "$kept" >"$f" # keeps the file's owner, mode and links
      rm -f "$kept"
    fi
  done
  say "Removed $to/harmattan"
}

main "$@"
