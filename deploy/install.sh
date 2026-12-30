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
  trap 'rm -rf "$work"' EXIT
  trap 'exit 130' INT TERM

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
  say "Getting ${1##*/}"
  how=-fsSL
  exec 3>/dev/null
  case "$1" in
    *.tar.gz)
      say "On a slow connection this can take several minutes."
      if [ -t 2 ]; then how=-f#L; exec 3>&2; fi # a person is watching, so show how far it is
      ;;
  esac
  code=0
  if has curl; then
    curl "$how" --proto-redir '=https' --retry 3 --connect-timeout 15 -o "$2" "$1" 2>&3 || code=$?
    case "$code" in
      0) return 0 ;;
      22) stop "${1##*/} is not at $1. Check the version, or look at the releases page" ;;
      5 | 6 | 7 | 28) stop "cannot reach the download. Check the internet connection, or set https_proxy if you use a proxy. Without internet, copy the release files here and use --from <folder>" ;;
      35 | 51 | 58 | 60) stop "the secure connection failed. This is often a wrong clock: this machine says $(date '+%d %B %Y %H:%M'). Correct it and try again" ;;
      23) stop "the disk is full, or it cannot be written to" ;;
      *) stop "the download stopped (curl code $code). Try again, or use --from <folder>" ;;
    esac
  elif has wget; then
    wget -q -O "$2" "$1" || stop "cannot get $1. Check the internet connection and the version. Without internet, use --from <folder>"
  else
    stop "this needs curl or wget. Install one, or copy the release files here and use --from <folder>"
  fi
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
