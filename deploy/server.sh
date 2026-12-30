#!/bin/sh
# Sets up a checker for your team on a Linux server, with sign-in, history and a service that starts by itself.
#   sudo sh server.sh                               on this server only, at http://localhost:4880
#   sudo sh server.sh --host check.example.org      with something in front that gives HTTPS, such as Caddy or nginx
#   sudo sh server.sh --from /media/usb             without internet
# Run it again to update. It saves the users and history first, and goes back if the new version does not start.
set -eu

main() {
  program=/usr/local/bin/harmattan
  data=/var/lib/harmattan
  backups=/var/lib/harmattan-backups
  host=""
  from=""
  while [ $# -gt 0 ]; do
    case "$1" in
      --host | --from)
        [ $# -gt 1 ] || stop "$1 needs a value after it"
        if [ "$1" = --host ]; then host="$2"; else from="$2"; fi
        shift 2
        ;;
      -h | --help) sed -n '2,6s/^# *//p' "$0" && return 0 ;;
      *) stop "there is no option $1. See them all with --help" ;;
    esac
  done
  case "$host" in *[!0-9a-z.-]*) stop "write --host as a name in small letters, such as check.example.org" ;; esac
  [ "$(uname -s)" = Linux ] || stop "this is for Linux servers. On other machines use install.sh or Docker"
  [ "$(id -u)" = 0 ] || stop "run it with sudo, because it adds a service"
  command -v systemctl >/dev/null || stop "this server has no systemd. Use Docker with team.yml"

  here=$(cd "$(dirname "$0")" && pwd)
  installer="$here/install.sh"
  if [ ! -f "$installer" ]; then
    installer=$(mktemp)
    trap 'rm -f "$installer"' EXIT
    curl -fsSL --proto-redir '=https' -o "$installer" "${HARMATTAN_FROM:-https://github.com/harmattan-fhir/harmattan/releases}/latest/download/install.sh" ||
      stop "cannot get install.sh. Without internet, put it beside this file and use --from <folder>"
  fi
  # Before an update, save the users and history, and keep the program that works.
  kept=""
  if [ -x "$program" ] && [ -e "$data/users.json" ]; then
    install -d -m 700 -o harmattan -g harmattan "$backups"
    kept="$backups/before-update-$(date +%Y%m%d-%H%M%S).tar.gz"
    runuser -u harmattan -- "$program" backup "$kept" --data "$data" >/dev/null 2>&1 ||
      stop "the users and history could not be saved first, so nothing was changed. Look with: sudo harmattan doctor --data $data"
    cp -p "$program" "$program.previous"
  fi

  if [ -n "$from" ]; then
    sh "$installer" --to /usr/local/bin --no-path --no-demo --from "$from"
  else
    sh "$installer" --to /usr/local/bin --no-path --no-demo
  fi

  id harmattan >/dev/null 2>&1 || useradd --system --home-dir /var/lib/harmattan --shell /usr/sbin/nologin harmattan
  install -d -m 700 -o harmattan -g harmattan "$data" "$backups"
  password=""
  if [ ! -e /var/lib/harmattan/users.json ]; then
    password=$(runuser -u harmattan -- /usr/local/bin/harmattan users add manager --role manager --data /var/lib/harmattan 2>/dev/null) ||
      stop "the first user could not be made. Look with: sudo harmattan doctor --data /var/lib/harmattan"
  fi

  cat >/etc/systemd/system/harmattan-team.service <<UNIT
[Unit]
Description=Harmattan for a team
After=network.target

[Service]
ExecStart=/usr/local/bin/harmattan serve --shared /var/lib/harmattan --listen 127.0.0.1:4880 --plain-http${host:+ --page-host $host}
User=harmattan
Restart=on-failure
RestartSec=5
MemoryMax=1G
Environment=GOMEMLIMIT=800MiB
NoNewPrivileges=yes
ProtectSystem=strict
ReadWritePaths=/var/lib/harmattan
ProtectHome=yes
PrivateTmp=yes
PrivateDevices=yes
ProtectKernelTunables=yes
ProtectKernelModules=yes
ProtectControlGroups=yes
RestrictAddressFamilies=AF_INET AF_INET6 AF_UNIX
IPAddressDeny=any
IPAddressAllow=localhost
CapabilityBoundingSet=

[Install]
WantedBy=multi-user.target
UNIT
  cat >/etc/systemd/system/harmattan-backup.service <<'UNIT'
[Unit]
Description=Save the users and history of Harmattan

[Service]
Type=oneshot
User=harmattan
ExecStart=/bin/sh -c '/usr/local/bin/harmattan backup "/var/lib/harmattan-backups/nightly-$$(date +%%Y%%m%%d-%%H%%M%%S).tar.gz" --data /var/lib/harmattan && find /var/lib/harmattan-backups -name "nightly-*.tar.gz" -mtime +30 -delete'
NoNewPrivileges=yes
ProtectSystem=strict
ReadWritePaths=/var/lib/harmattan-backups /var/lib/harmattan
PrivateNetwork=yes
ProtectHome=yes
PrivateTmp=yes
UNIT
  cat >/etc/systemd/system/harmattan-backup.timer <<'UNIT'
[Unit]
Description=Back up Harmattan every night

[Timer]
OnCalendar=daily
RandomizedDelaySec=1h
Persistent=true

[Install]
WantedBy=timers.target
UNIT
  systemctl daemon-reload
  systemctl enable --quiet harmattan-team
  systemctl enable --quiet --now harmattan-backup.timer
  systemctl restart harmattan-team

  if ! healthy; then
    if [ -n "$kept" ]; then
      mv "$program.previous" "$program"
      systemctl restart harmattan-team
      healthy || stop "the new version did not start, and the old one did not come back. Your users and history are safe in $kept. Look with: journalctl -u harmattan-team -n 20"
      stop "the new version did not start, so the old one is running again. Look with: journalctl -u harmattan-team -n 40"
    fi
    stop "it did not start. Look with: journalctl -u harmattan-team -n 20"
  fi
  echo
  echo "Harmattan is running at http://localhost:4880"
  if [ -n "$password" ]; then
    echo "Sign in as manager. This password is shown once: $password"
  fi
  if [ -n "$kept" ]; then
    echo "Saved the users and history first, in $kept"
  fi
  if [ -n "$host" ]; then
    echo "Point your HTTPS proxy for $host at 127.0.0.1:4880."
  fi
}

# healthy waits for the page to answer.
healthy() {
  tries=0
  until "$program" ping http://127.0.0.1:4880/health >/dev/null 2>&1; do
    tries=$((tries + 1))
    [ $tries -lt "${HARMATTAN_WAIT:-30}" ] || return 1
    sleep 1
  done
}

stop() {
  printf 'Error: %s.\n' "$*" >&2
  exit 1
}

main "$@"
