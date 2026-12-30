# Install and deploy

Harmattan is one program that you can put on your own computer or on a server for your team. It needs no database and no account, and once it is installed it needs no internet.

If you only want to try it, the first row is enough. The others are for whoever looks after your organisation's servers.

| You want | Use |
|---|---|
| Harmattan on your own computer | [The installer](#on-your-machine) |
| A machine with no internet | [An offline copy](#without-internet) |
| A page for your team, on a server | [The server script](#on-a-linux-server) |
| A page for your team, in containers | [Docker Compose](#with-docker-compose) or [Kubernetes](#on-kubernetes) |
| A page for your team, without a server | [A cloud button](#on-a-cloud-platform) |
| A check on every code change | [Put Harmattan to work](../deploy/README.md) |

## On your machine
Linux and macOS:
```bash
curl -fsSL https://harmattan-fhir.github.io/harmattan/install.sh | sh
```
Windows, in PowerShell:
```powershell
irm https://harmattan-fhir.github.io/harmattan/install.ps1 | iex
```
The installer picks the right copy for your machine, checks it against the published checksums, puts it in your own folder and adds that folder to your PATH. It never asks for an administrator. Then it runs `harmattan doctor` to make sure everything works, and asks whether to open the [demo clinic](demo-clinic.md). A script is never asked.

| To | Linux and macOS | Windows |
|---|---|---|
| Choose a version | `sh install.sh --version 1.1.0` | `.\install.ps1 -Version 1.1.0` |
| Choose the folder | `sh install.sh --to ~/tools` | `.\install.ps1 -To D:\tools` |
| Leave PATH alone | `sh install.sh --no-path` | `.\install.ps1 -NoPath` |
| Open the demo clinic, or never ask | `sh install.sh --demo` or `--no-demo` | `.\install.ps1 -Demo` or `-NoDemo` |
| Remove it | `sh install.sh --uninstall` | `.\install.ps1 -Uninstall` |

Removing it also removes the copy an update kept and the [usage counts](usage-counts.md).

Prefer to read a script before running it? Open [`install.sh`](../deploy/install.sh) or [`install.ps1`](../deploy/install.ps1).

With Docker or Go instead, follow the [quick start](start.md).

## Without internet
On a machine with internet, download the release files into one folder: `install.sh` or `install.ps1`, `SHA256SUMS` and the archive for the other machine. Carry the folder across, then:
```bash
sh install.sh --from /media/usb
```
Checksums are still checked. For containers, carry the image as a file with `docker save` and `docker load`.

## On a Linux server
This suits a server in your own building, or any provider that gives you a Linux machine, in Nigeria or elsewhere. It needs systemd, which Ubuntu, Debian and Red Hat have.
```bash
curl -fsSLO https://github.com/harmattan-fhir/harmattan/releases/latest/download/server.sh
```
```bash
sudo sh server.sh --host check.example.org
```
It installs Harmattan as a service with its own user, starts it after every restart, and prints the first password once. Sign in as `manager`.

- The page listens on the server only. Point your HTTPS proxy for that name at `127.0.0.1:4880`. With Caddy the whole setting is `check.example.org { reverse_proxy 127.0.0.1:4880 }`.
- Leave out `--host` to use it at http://localhost:4880 on the server itself.
- Without internet, add `--from /media/usb`.
- Run it again to update. Users and history stay in `/var/lib/harmattan`.

## With Docker Compose
Copy [`team.yml`](../deploy/team.yml), then make the first password and start it:
```bash
export HARMATTAN_FIRST_PASSWORD="$(openssl rand -hex 32)" && echo "$HARMATTAN_FIRST_PASSWORD"
```
```bash
docker compose -f team.yml up -d --wait
```
Open http://localhost:4880 and sign in as `manager`.

## On Kubernetes
Copy [`kubernetes.yml`](../deploy/kubernetes.yml), then:
```bash
kubectl create namespace harmattan
```
```bash
kubectl -n harmattan create secret generic harmattan --from-literal=first-password="$(openssl rand -hex 32)"
```
```bash
kubectl -n harmattan apply -f kubernetes.yml
```
```bash
kubectl -n harmattan port-forward service/harmattan 4880:80
```
It runs as an ordinary user with a read-only file system. Keep it at one copy, because one copy owns the history.

## On a cloud platform
| Platform | Start |
|---|---|
| Render | [Deploy to Render](https://render.com/deploy?repo=https://github.com/harmattan-fhir/harmattan) |
| Google Cloud Run | [Run on Google Cloud](https://deploy.cloud.run/?git_repo=https://github.com/harmattan-fhir/harmattan) |

The platform makes the first password for you. Find `HARMATTAN_FIRST_PASSWORD` in the service's settings and sign in as `manager`.

Any other platform that runs containers needs the same few settings:

| Setting | Value |
|---|---|
| Image | `ghcr.io/harmattan-fhir/harmattan:1.1.0`, or build the `Dockerfile` |
| `HARMATTAN_FIRST_PASSWORD` | At least 32 characters, kept as a secret. `openssl rand -hex 32` makes one |
| `HARMATTAN_PAGE_HOST` | The name people open, such as `check.example.org` |
| `PORT` | Most platforms set it. Otherwise 4880 |
| Health check | `/health` |
| Copies | One |
| Disk | Mount one at `/data` to keep users and history. Without it they start again on each deploy |

Without a first password the image answers only at `localhost`, so it can't open to the internet by accident.

## Keep it up to date
| Installed with | Update | Go back |
|---|---|---|
| The installer | `harmattan update` | `harmattan update --back` |
| The installer, without internet | `harmattan update --from /media/usb` | `harmattan update --back` |
| The server script | Run `server.sh` again | It goes back by itself if the new version doesn't start |
| Containers | Name the new version in your file and start it again | Name the earlier version |

Harmattan never looks for updates by itself. `harmattan update --check` asks, and ends with exit code 1 when there is a newer release, so a scheduled job can tell you. To hear of releases, choose Watch, Custom, Releases on the GitHub page.

A new version can change answers, because rules change. After an update, Harmattan lists the rules that were added, removed or changed, and the [changelog](https://github.com/harmattan-fhir/harmattan/blob/main/CHANGELOG.md) explains why.

### Look after a team page
| Task | With the server script | With containers |
|---|---|---|
| Backup | Every night, kept for 30 days in `/var/lib/harmattan-backups`, and before each update | `docker compose -f team.yml exec harmattan /harmattan backup /data/backup.tar.gz --data /data`, then copy it out |
| Bring a backup back | [Restore it](shared.md#backup) into a new folder | The same |
| Is it healthy? | `sudo harmattan doctor --data /var/lib/harmattan` | `/health` |
| What was done | `sudo harmattan history --data /var/lib/harmattan` | The same command in the container |

Copy the backups to another machine. A backup on the same disk is lost with it.

### Let a tool open the update for you
If your files are in Git, [Dependabot](https://docs.github.com/en/code-security/dependabot) or [Renovate](https://docs.renovatebot.com) can open a pull request when a new image is out, for `team.yml`, `kubernetes.yml` and pipeline files alike. Your tests then run before anyone merges it. Name an exact version rather than `latest`, so that an answer never changes on a day you didn't choose.

## Fix an install
```bash
harmattan doctor
```
It checks the rules, the clock, your PATH, the port, the team folder, your secrets and Docker, and says what to do about each problem. `harmattan doctor --fix` repairs what it safely can: your PATH and the folder's permissions. It never touches your records.

| You see | Do this |
|---|---|
| `command not found: harmattan` | Open a new terminal. Still there? Run `~/.local/bin/harmattan doctor --fix` |
| The download is damaged or was changed | Run the installer again. If it happens twice, a proxy may be changing files, so use an offline copy |
| Cannot get a file | Check the internet connection and the machine's clock. A wrong clock breaks secure downloads |
| Another program is using 4880 | `harmattan serve --port 4882`, or the port `doctor` suggests |
| The page answers 403 | The name in the address isn't the one Harmattan was given. Set `--page-host` or `HARMATTAN_PAGE_HOST` to the name people open |
| The first password doesn't work | It is used only while there are no users. After that, a manager adds people with `harmattan users add` |
| The server page doesn't start | `journalctl -u harmattan-team -n 20` |
| A container stops at once | `docker logs <name>`. A first password under 32 characters is the usual cause |

Asking for help? Send the output of `harmattan doctor --json`. It names no patients and holds no passwords.

## Remove it from a server
```bash
sudo systemctl disable --now harmattan-team
```
Then delete `/etc/systemd/system/harmattan-team.service` and `/usr/local/bin/harmattan`. Users and history stay in `/var/lib/harmattan` until you delete that folder yourself.
