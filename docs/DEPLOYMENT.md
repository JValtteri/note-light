# Deployment, backup and verification

This note complements [docs/design/accounts-and-sharing.md](./design/accounts-and-sharing.md) with the operator-facing deployment and recovery details for the implemented system.

## Compose / runtime layout

- `docker-compose.yml` runs the image as a read-only container (`read_only: true`, all Linux capabilities dropped).
- The only writable application data mount is `./db/:/app/server/db/`. The SQLite database lives there (`DB_FILE_NAME`, default `./db/note-light.db`). Do not mount the old `server/notes/` path.
- `config.json` is mounted read-only. `logo.png` is an optional read-only mount.
- The container listens on port 8080 by default.

## Origin and TLS

Set `ORIGIN_URL` to the public origin users open (scheme + host, and port when needed), for example:

```json
{
  "ORIGIN_URL": "https://notes.example.com",
  "SERVER_PORT": "8080",
  "ENABLE_TLS": false,
  "DB_FILE_NAME": "./db/note-light.db"
}
```

Rules:

- `ORIGIN_URL` must be an absolute `http://` or `https://` URL. The server uses it for setup/recovery links and origin checks.
- Terminate HTTPS at a reverse proxy and set `ORIGIN_URL` to the public `https://` origin, **or** enable TLS in the server (`ENABLE_TLS=true`, `CERT_FILE`, `PRIVATE_KEY_FILE`).
- Session cookies are `HttpOnly`, `SameSite=Lax`, `Path=/`, `Max-Age=MAX_SESSION_AGE`. The `Secure` flag is set when `ENABLE_TLS=true` **or** `ORIGIN_URL` is HTTPS. Without TLS/HTTPS origin the cookie is not `Secure` (acceptable only for local development).
- Mutating API requests require a same-origin `Origin`/`Sec-Fetch-Site` check and JSON content type.

## SQLite backup and restore

The server stores state in a single SQLite database in WAL mode (`foreign_keys=ON`, busy timeout set per connection). Use SQLite's backup mechanism or a stopped container. **Do not copy a live database file.**

Backup (preferred, server may stay running):

```sh
sqlite3 ./db/note-light.db ".backup './db/note-light.db.backup'"
```

Backup (stopped container):

```sh
docker compose down
cp -a ./db ./db-backup-$(date +%F)
docker compose up
```

Restore:

```sh
docker compose down
cp ./db-backup/note-light.db ./db/note-light.db
rm -f ./db/note-light.db-wal ./db/note-light.db-shm
docker compose up
```

After restore, confirm sign-in works and notes load. A restored older backup will not contain sessions/tokens/notes created after that backup.

## Setup and recovery

- Fresh instance with no admin: server logs `Setup: <ORIGIN_URL>/setup/<token>`. The token is single-use, in-memory only, and dies on restart.
- Admin recovery: start with `-recover-admin`. If an admin exists, the server logs a one-hour password-reset link for the oldest admin. If no admin exists, normal startup prints a setup link.

## Manual verification record (ticket 15)

Code-level/automated verification completed in this environment:

- `docker-compose.yml` mounts only `./db/:/app/server/db/` as writable app data and keeps `read_only: true`.
- Session cookie flags are covered by tests: non-TLS/http origin cookie is HttpOnly + SameSite=Lax + Path=/ and **not** Secure (`server/internal/httpapi/httpapi_test.go: TestSetupAndSessionResume`); Secure cookie is set when configured (`TestSecureCookieOption`). Server sets `Secure` when TLS is enabled or `ORIGIN_URL` is HTTPS (`server/internal/server/server.go`).
- `go build ./...` and `go test ./...` pass in `server/`.
- `npm run test`, `npm run build`, and `npm run lint` pass in `client/` (`npm run lint` reports 2 pre-existing warnings, 0 errors).

Manual phone/PWA/offline pass **not executed in this agent environment** (no real mobile browser/PWA install/TLS endpoint). Required before release on a deployed instance:

- Two browsers, one User: promotion, edit, conflict, delete, unlink.
- Share and revoke: create share, open in private window/logged out, revoke, re-share gives new URL.
- Offline/reconnect: edit online note offline, reconnect, confirm sync/conflict behavior.
- Phone PWA: install/add to home screen, sign in, open/edit notes, offline/online transitions, confirm session cookie behavior over HTTPS.
- TLS deployment: confirm `sessionKey` has `Secure` over HTTPS and login/setup flows work behind the real proxy/TLS setup.

## CI

GitHub Actions backend/frontend test workflows are manual (`workflow_dispatch`) and also run on `pull_request`. The Docker image workflow remains on push/release/dispatch as before.
