# Meld server stack

Everything Meld talks to runs on one machine inside your own tailnet. No public
ports, no domains, no paid services. This directory holds the compose stack
(Tuwunel homeserver + Caddy reverse proxy), the configuration templates, and the
guide below.

Meld is a personal, single-user messenger. Treat this stack the same way: one
human, one set of accounts. Do not open it to other people and do not turn on
federation.

## What runs

| Service | Image | Role |
| --- | --- | --- |
| `tuwunel` | `ghcr.io/matrix-construct/tuwunel:v2.1.0` | Matrix homeserver. Listens on 6167 inside the compose network only. Loads appservice registrations from `TUWUNEL_APPSERVICE_DIR` (`/etc/tuwunel/appservices`, mounted from `server/data/appservices/`). |
| `caddy` | `caddy:2.11.9` | Reverse proxy on `127.0.0.1:8080`, forwarding `/_matrix/*`, `/_tuwunel/*`, and `/.well-known/matrix/*` to Tuwunel, `/_provision/tg/*` to the Telegram bridge, and `/_provision/wa/*` to the WhatsApp bridge. |
| `telegram` | `dock.mau.dev/mautrix/telegram:v0.2611.0` | `mautrix-telegram` megabridge. Listens on 29317 inside the compose network only, provisioned via `/_provision/tg/*` through Caddy and backed by SQLite in `server/data/telegram/`. |
| `whatsapp` | `dock.mau.dev/mautrix/whatsapp:v26.11` | `mautrix-whatsapp` megabridge. Listens on 29318 inside the compose network only, provisioned via `/_provision/wa/*` through Caddy and backed by SQLite in `server/data/whatsapp/`. |
| `sygnal` | `matrixdotorg/sygnal:v0.17.0` | Internal push gateway listening on 5000 inside the compose network only (no public proxy route). Enabled via the Compose `push` profile once Firebase is configured. |

`tailscale serve` terminates TLS in front of Caddy, so nothing is published on a
non-loopback interface. Federation is off, so no `/.well-known/matrix/server` is
needed and no one outside the tailnet can reach the homeserver.

## Prerequisites

- Docker (or OrbStack / Docker Desktop) running locally.
- Tailscale installed, logged in, and **HTTPS certificates enabled** for your
  tailnet in the Tailscale admin console (DNS page). Without this, `tailscale
  serve` cannot issue a certificate and clients will fail TLS validation.

## 1. Configure

```sh
cd server
cp .env.example .env
```

Fill in the three values:

**`SERVER_NAME`** is the Matrix server name. It is stored in every user ID and
room ID (`@you:server_name`) and **cannot be changed after the first boot** — a
different value means a brand new, empty server. Pick a stable name that does
not depend on the machine's hostname, so you can move the stack to another
machine later without breaking every account:

```text
meld.<your-tailnet-name>.ts.net
```

Federation is disabled, so this name never has to resolve in public DNS. It is
just an identifier.

**`PUBLIC_URL`** is the address clients actually connect to: the machine's real
MagicDNS name plus the HTTPS port you will expose with `tailscale serve`.

```sh
tailscale status --json | grep -m1 DNSName
```

Take that hostname (strip the trailing dot) and write:

```text
https://<machine>.<your-tailnet>.ts.net:8443
```

This is not the same value as `SERVER_NAME`, and that is fine. `PUBLIC_URL` is
what Tuwunel advertises through `/.well-known/matrix/client`.

**`REGISTRATION_TOKEN`** gates account creation. Generate one:

```sh
openssl rand -hex 32
```

Paste the output. Keep the `.env` file private; it is gitignored.

## 2. Start the stack

```sh
docker compose up -d
```

The first boot initializes the RocksDB database and can take a minute or two.
Watch it come up:

```sh
docker compose ps
docker compose logs -f tuwunel
```

Wait until `tuwunel` reports `healthy`. The image ships its own healthcheck
(`tuwunel --health-check`); Caddy will not start before that passes.

`tuwunel` is deliberately given a 30 minute stop grace period. Database
migrations and compaction must never be killed with SIGKILL. Never use
`docker compose down -t 0`, `docker kill`, or a forced restart.

## 3. Expose it over HTTPS on the tailnet

```sh
tailscale serve --bg --https=8443 http://127.0.0.1:8080
```

`--https=8443` is used instead of 443 so Meld never collides with another
`tailscale serve` configuration on the same machine (heading to a photo app,
a dashboard, and so on). Any free HTTPS port works; if you change it, change
`PUBLIC_URL` to match.

Check the chain end to end:

```sh
curl -s https://<machine>.<your-tailnet>.ts.net:8443/_matrix/client/versions
curl -s https://<machine>.<your-tailnet>.ts.net:8443/_tuwunel/server_version
curl -s https://<machine>.<your-tailnet>.ts.net:8443/.well-known/matrix/client
```

All three should return JSON. If the first one works, serve, TLS, Caddy and
Tuwunel are all wired correctly.

## 4. Create your account

Registration is enabled but requires the token from `.env`. Matrix user
registration is a two step flow: the first request returns `401` with the
supported flows and a `session` id, then you repeat the request with an `auth`
object proving you own the token.

Step one:

```sh
curl -s -X POST "https://<machine>.<your-tailnet>.ts.net:8443/_matrix/client/v3/register" \
  -H 'Content-Type: application/json' \
  -d '{"username":"you","password":"<a-long-password>"}'
```

The response contains `flows` with `m.login.registration_token` and a `session`
value. Step two repeats the request with `auth`:

```sh
curl -s -X POST "https://<machine>.<your-tailnet>.ts.net:8443/_matrix/client/v3/register" \
  -H 'Content-Type: application/json' \
  -d '{"username":"you","password":"<a-long-password>","auth":{"type":"m.login.registration_token","token":"<REGISTRATION_TOKEN>","session":"<session-from-step-one>"}}'
```

Success returns a `user_id` and an `access_token`. The **first** user to register
is automatically made a server admin.

Generate a strong password rather than inventing one, and store it in
`server/.env` as `MELD_ADMIN_PASSWORD` so you have it when you need to log in
again:

```sh
openssl rand -base64 18
```

Then confirm login works:

```sh
curl -s -X POST "https://<machine>.<your-tailnet>.ts.net:8443/_matrix/client/v3/login" \
  -H 'Content-Type: application/json' \
  -d '{"type":"m.login.password","identifier":{"type":"m.id.user","user":"you"},"password":"<password>"}'
```

If you ever need to create further users, that is the same two step flow with
the same token; keep registration disabled in spirit by simply not sharing the
token.

## 5. Log in with Element X

Install Element X (iOS or Android/desktop clients work too) and sign in with a
password, not SSO:

- Homeserver: `https://<machine>.<your-tailnet>.ts.net:8443`
- Username: `you` (the localpart you registered)
- Password: the value in `MELD_ADMIN_PASSWORD` in `server/.env`

The phone must be on the same tailnet (Tailscale app logged into the same
account). Element X uses Matrix's native sliding sync (MSC4186) which Tuwunel
serves directly; no proxy or websocket tuning is needed.

## 6. Telegram bridge

### 6.1 Telegram API credentials & `.env`

1. Sign in at `https://my.telegram.org/apps` and create an app to obtain your
   personal `api_id` and `api_hash`.
2. Generate a provisioning secret:

```sh
openssl rand -hex 32
```

3. Set `TELEGRAM_API_ID`, `TELEGRAM_API_HASH`, and
   `TELEGRAM_PROVISIONING_SECRET` in `server/.env`.

### 6.2 Shared double-puppeting appservice (one-time setup)

Create `server/data/appservices/doublepuppet.yaml` (reusable by both the
WhatsApp and Telegram bridges). Generate two separate tokens with
`openssl rand -hex 32` for `as_token` and `hs_token`:

```yaml
id: doublepuppet
url: null
as_token: <doublepuppet_as_token>
hs_token: <doublepuppet_hs_token>
sender_localpart: doublepuppet
rate_limited: false
namespaces:
  users:
    - exclusive: false
      regex: '@.*:<escaped-server-name>'
```

Dots in `SERVER_NAME` must be escaped with `\.` in the regex (for example,
`meld.<your-tailnet-name>.ts.net` becomes `meld\.<your-tailnet-name>\.ts\.net`).

### 6.3 Telegram bridge config & registration

Create the data directories and copy the template config (from the repo root):

```sh
mkdir -p server/data/telegram server/data/appservices
cp server/bridges/telegram/config.yaml.example server/data/telegram/config.yaml
```

Edit `server/data/telegram/config.yaml`:

- Replace `meld.example.ts.net` and `@you:meld.example.ts.net` in
  `bridge.permissions` with your `SERVER_NAME` and Matrix user ID
  (`@you:<server_name>`).
- Set `double_puppet.secrets.<SERVER_NAME>` to
  `as_token:<doublepuppet_as_token>` (using the `as_token` from
  `doublepuppet.yaml`).

Generate `registration.yaml` (run from `server/`):

```sh
docker compose run --rm --no-deps --entrypoint /usr/bin/mautrix-telegram telegram -g -c /data/config.yaml -r /data/registration.yaml
```

Copy `server/data/telegram/registration.yaml` to
`server/data/appservices/telegram.yaml`.

### 6.4 Restart Tuwunel and start the bridge

Apply the updated stack, reload Caddy for the `/_provision/tg/*` route, and
restart Tuwunel cleanly so it loads both `doublepuppet.yaml` and
`telegram.yaml` from `TUWUNEL_APPSERVICE_DIR` (never force-kill Tuwunel):

```sh
docker compose up -d
docker compose restart tuwunel caddy
```

Verify `docker compose ps` shows `telegram` as `healthy` (checked via
`/_matrix/mau/live`).

### 6.5 Verify provisioning endpoint (Matrix auth)

Query the bridge through Caddy using your Matrix `access_token` (no
`shared_secret` is passed by the client):

```sh
curl -s -H "Authorization: Bearer <matrix_access_token>" \
  "https://<machine>.<your-tailnet>.ts.net:8443/_provision/tg/_matrix/provision/v3/whoami?user_id=@you:<server_name>"
```

This should return JSON containing the Telegram bridge bot info and current
login state.

### 6.6 Pair your Telegram account & test

1. In Element X, start a DM with `@telegrambot:<server_name>` and send `login`
   (supports phone + OTP + optional 2FA, or QR code).
2. Test round-trip messaging: send and receive a Telegram DM in Element X, then
   send a message from the official Telegram app and confirm it appears as your
   own Matrix user in Element X (double-puppeting).

**Channel opt-in behavior:** `network.sync.direct_chats: true`,
`network.sync.create_limit: 0`, `network.max_member_count: 200`,
`network.member_list.sync_broadcast_channels: false`, and
`network.bridge_communities: false` keep large Telegram channels and broadcast
feeds out of your room list by default. To bridge a specific channel or group
later, run `!tg search <query>` and `!tg open <id>` in the bridge bot DM (or
adjust `network.max_member_count` / `bridge.portal_create_filter` in
`server/data/telegram/config.yaml`).

## 7. WhatsApp bridge

### 7.1 Provisioning secret & `.env`

Generate a provisioning secret:

```sh
openssl rand -hex 32
```

Set `WHATSAPP_PROVISIONING_SECRET` in `server/.env`. If you have not yet
created `server/data/appservices/doublepuppet.yaml` from section 6.2, do that
once first — WhatsApp and Telegram share it.

### 7.2 WhatsApp bridge config & registration

Create the data directories and copy the template config (from the repo root):

```sh
mkdir -p server/data/whatsapp server/data/appservices
cp server/bridges/whatsapp/config.yaml.example server/data/whatsapp/config.yaml
```

Edit `server/data/whatsapp/config.yaml`:

- Replace `meld.example.ts.net` and `@you:meld.example.ts.net` in
  `bridge.permissions` with your `SERVER_NAME` and Matrix user ID
  (`@you:<server_name>`).
- Set `double_puppet.secrets.<SERVER_NAME>` to
  `as_token:<doublepuppet_as_token>` (using the `as_token` from
  `doublepuppet.yaml`).

Generate `registration.yaml` (run from `server/`):

```sh
docker compose run --rm --no-deps --entrypoint /usr/bin/mautrix-whatsapp whatsapp -g -c /data/config.yaml -r /data/registration.yaml
```

Copy `server/data/whatsapp/registration.yaml` to
`server/data/appservices/whatsapp.yaml`.

### 7.3 Restart Tuwunel and start the bridge

Apply the updated stack, reload Caddy for the `/_provision/wa/*` route, and
restart Tuwunel cleanly so it loads `whatsapp.yaml` (and `doublepuppet.yaml`)
from `TUWUNEL_APPSERVICE_DIR` (never force-kill Tuwunel):

```sh
docker compose up -d
docker compose restart tuwunel caddy
```

Verify `docker compose ps` shows `whatsapp` as `healthy` (checked via
`/_matrix/mau/live`).

### 7.4 Verify provisioning endpoint (Matrix auth)

Query the bridge through Caddy using your Matrix `access_token` (no
`shared_secret` is passed by the client):

```sh
curl -s -H "Authorization: Bearer <matrix_access_token>" \
  "https://<machine>.<your-tailnet>.ts.net:8443/_provision/wa/_matrix/provision/v3/whoami?user_id=@you:<server_name>"
```

This should return JSON containing the WhatsApp bridge bot info and current
login state.

### 7.5 Pair via QR & test

1. In Element X, start an unencrypted room with `@whatsappbot:<server_name>`,
   send `!wa login qr`, and scan the QR code from WhatsApp → Linked Devices.
2. Test round-trip messaging: send and receive a WhatsApp message in Element X,
   then send a message from the WhatsApp phone app and confirm it appears as
   your own Matrix user in Element X (double-puppeting).

**Phase 1 defaults:** Full history sync is capped to 90 days (`days_limit: 90`),
media downloads are lazy (`auto_request_media: false`), and WhatsApp Status
updates are disabled (`enable_status_broadcast: false`).

## 8. Push gateway (Sygnal + Firebase FCM v1)

**Optional until Milestone 6:** `sygnal` uses Compose profile `push` so the rest
of the stack runs without a Firebase project. Live Matrix pusher registration
and Android push round-trip testing are wired in Milestone 6.

### 8.1 Create your own free Firebase Spark project

1. In the Firebase Console, create a free Spark project.
2. Add an Android app with package name `org.meld.android` and download
   `google-services.json` (gitignored; used for Milestone 6 Android builds).
3. Generate a service-account private key JSON (**Project Settings → Service
   accounts → Generate new private key**).

### 8.2 Configure Sygnal

Create the data directory, place the service-account JSON (gitignored; never
commit), and copy the template config (from the repo root):

```sh
mkdir -p server/data/sygnal
cp server/sygnal/sygnal.yaml.example server/data/sygnal/sygnal.yaml
```

Save the downloaded service-account key to
`server/data/sygnal/firebase-service-account.json`.

Edit `server/data/sygnal/sygnal.yaml` and replace
`replace-with-firebase-project-id` with your Firebase `project_id`.

### 8.3 Start and verify

From `server/`:

```sh
docker compose --profile push up -d sygnal
docker compose --profile push ps
```

Verify `docker compose --profile push ps` shows `sygnal` as `healthy` (checked
via `GET /health` on internal port 5000).

Once the Android client registers its FCM pusher in Milestone 6, Tuwunel calls
Sygnal internally at `http://sygnal:5000/_matrix/push/v1/notify`. Sygnal is
never exposed through Caddy or Tailscale.

## Optional: TOML configuration

Environment variables are the supported default path and everything in
`docker-compose.yml` uses them. `tuwunel/tuwunel.toml.example` is a reference
showing the equivalent canonical TOML form, for advanced tuning (presence,
sync timeouts, request size limits) beyond what the env vars cover.

To use it, copy it to a gitignored path such as `server/data/tuwunel.toml`, edit,
mount it into the container, and point Tuwunel at it:

```yaml
    environment:
      TUWUNEL_CONFIG: /etc/tuwunel/tuwunel.toml
    volumes:
      - ./data/tuwunel.toml:/etc/tuwunel/tuwunel.toml:ro
```

Do not set both the env var and the TOML key for the same setting, and do not
set both spellings of one key (for example `TUWUNEL_SERVER_NAME` and
`TUWUNEL_GLOBAL__SERVER_NAME`).

## Data, backups and upgrades

- All state (database, media, future bridge sessions) lives in
  `server/data/`, which is gitignored. Back it up by stopping the stack cleanly
  with `docker compose stop` and copying the directory.
- To upgrade Tuwunel, bump the pinned tag, then `docker compose pull` and
  `docker compose up -d`. Give the container its full grace period; a killed
  migration can cost you the database.
- Changing `SERVER_NAME` after the first boot does not migrate anything. It
  starts a new empty server.

## Backups

`server/backup.sh` writes a gzipped tarball of `server/data/` (Tuwunel
database, bridge sessions, appservice registrations, Sygnal config) to
`server/backups/meld-YYYYMMDD-HHMMSS.tar.gz` and deletes archives older than
7 days. Copying a live RocksDB is unsafe, so the script stops `tuwunel`,
`telegram` and `whatsapp` for a few seconds and always starts them again, even
if the backup fails. It prints the archive path and size.

```sh
server/backup.sh
BACKUP_DIR=/path/to/backups KEEP_DAYS=14 server/backup.sh
```

Run it nightly on a Linux VPS with `crontab -e` (04:00 daily, logged):

```text
0 4 * * * /path/to/meld/server/backup.sh >> /path/to/meld/server/backups/backup.log 2>&1
```

On macOS, `crontab -e` works the same way (cron needs Full Disk Access for
`/usr/sbin/cron`), or use a launchd agent in `~/Library/LaunchAgents` with a
`StartCalendarInterval` of 04:00 that runs `server/backup.sh`.

To restore, from `server/`:

```sh
docker compose stop
mv data data.old
tar -xzf backups/meld-YYYYMMDD-HHMMSS.tar.gz
docker compose up -d
```

Delete `data.old` once the stack is healthy.

Archives contain bridge secrets, tokens and message history. They are created
with mode `600`, but they still sit on the same machine as the data. Copy them
off-machine to storage you control; a backup on the same disk is not a backup.

## A note on account bans

Bridging personal messenger accounts into Matrix is against some providers'
terms of service. Account restrictions are possible. The root `README.md`
covers the risk and the intended personal-use scope; read it before pointing
this stack at an account you cannot afford to lose.
