# One Harmattan for a team

When several people test the same software, it helps to work in one place. A team page is one Harmattan that everyone opens in their browser. Each person signs in with their own name, and managers can see what was checked and which mistakes come up most.

It runs on your own server, and it keeps names, totals and rule codes only, never a patient's details. Use invented patients only.

## Set it up
The quickest way is one of the ready setups in [Install and deploy](install.md#on-a-linux-server): a server script, Docker Compose, Kubernetes or a cloud button. To do it by hand:
```bash
mkdir -m 700 /srv/harmattan
harmattan users add amina --role manager --data /srv/harmattan
harmattan serve --shared /srv/harmattan --listen 0.0.0.0:4880 --page-host harmattan.example.org --tls-cert cert.pem --tls-key key.pem
```
If a proxy in front already provides HTTPS, use `--plain-http` in place of the two TLS options.

## Who can do what
| Role | Can |
|---|---|
| `checker` | Check records, read rules and situations |
| `manager` | The same, and open **Team**, see the counts and clear them |

- Passwords are made for you and shown once. Lost one? Remove the user and add them again.
- `harmattan users role amina --role checker --data ...` and `harmattan users remove amina --data ...` work at once, without a restart.
- The browser remembers the sign-in until it is closed. There is no sign-out button.
- One request can hold 5 MB or 5,000 records. Two checks run at a time; the others wait a few seconds.
- Everyone sees the name they signed in with under the record they check.

## The Team page
**Team**, in the menu, is for managers. It shows three things:
- **Who did what.** Each check with how many records got each answer. Open one to see the rules behind it, and where to read about each.
- **Most common problems.** Choose one to see only the checks that found it. This is what to fix, or to teach, first.
- **People.** Who may sign in, their role and when they last checked something.

Filter by person, time or kind of event, then use **Download CSV** to keep what is on screen, such as for a test report. It shows the last 500 lines. For more, run `harmattan history --n 5000 --data ...` on the server.

History holds names, totals and rule codes, never anything from a record. If it cannot be written, checks stop.

## Backup
```bash
harmattan backup backup.tar.gz --data /srv/harmattan
harmattan restore backup.tar.gz --data /srv/harmattan-new
```
It holds names and password hashes. Keep it private, and try a restore before you need one. Rule packs are not in it; keep those files yourself.

The [server script](install.md#look-after-a-team-page) makes one every night and before each update.

## What it does not do
Password reset, single sign-on, or two servers sharing one folder. Anyone who can write to the folder can change the history, so protect the server as you would any other.
