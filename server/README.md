# Backend Server
[![Backend Tests](https://github.com/JValtteri/note-light/actions/workflows/backend-tests.yml/badge.svg)](https://github.com/JValtteri/note-light/actions/workflows/backend-tests.yml)
![Backend Coverage](https://github.com/JValtteri/note-light/blob/badges/.badges/main/backend-coverage-badge.svg)

> Implements the accounts/online-notes/sharing design in [docs/design/accounts-and-sharing.md](../docs/design/accounts-and-sharing.md). This README describes the server as implemented (first-admin setup, invite-only accounts, HttpOnly sessions, online notes, sync/conflict handling endpoints, and shared public links).

## Index

- [Requirements](#requirements)
- [Setup](#setup)
    - [Configure](#configure)
        - [Example config.json](#example-configjson)
- [Run tests](#run-tests)
- [Running dev server](#running-a-dev-server)
- [Build the server](#build-the-server)
- [Run the server](#run-the-server)
- [Accounts and admin](#accounts-and-admin)
- [Data persistence](#data-persistence)

#### See also:

- [note-light](../README.md)
    - [Frontend documentation](../client/README.md)
    - **Backend documentation**


## Requirements

- [**Go**](https://go.dev/) 1.24 or newer

## Setup

### Configure

Configuration is done with `config.json` file. A sample file `config.json.example` is provided.
A valid `config.json` is required to start the server, but no one key is mandatory. Listed defaults are used for any missing keys. Technically the minimum valid config is `{}`.

#### Example config.json

```json
{
    "ORIGIN_URL": "http://localhost:8080",
    "SERVER_PORT": "8080",
    "ENABLE_TLS": false,
    "CERT_FILE": "cert.pem",
    "PRIVATE_KEY_FILE": "privkey.pem",
    "DB_FILE_NAME": "./db/note-light.db"
}
```
If a value is not present in config.json the server uses default value. Default values should be sufficient for most cases

| Key | default | description |
| :--: | :--: | -- |
| `ORIGIN_URL` | `"http://localhost:8080"` | Public base URL, used for the setup link printed in the log. Include the scheme. |
| `SERVER_PORT` | `"8080"` | port the server is listening on |
| `ENABLE_TLS` | `"false"` | Should the server use HTTPS |
| `CERT_FILE` | `"cert.pem"` | Certificate file for use with HTTPS (optional) |
| `PRIVATE_KEY_FILE` | `"privkey.pem"` | Private key file for use with HTTPS (optional) |
| `SOURCE_DIR` | `"../client/dist"` | Directory where the frontend files are stored |
| `DB_FILE_NAME` | `"./db/note-light.db"` | SQLite database file. Its directory must be writable. |
| `MIN_USERNAME_LENGTH` / `MAX_USERNAME_LENGTH` | `3` / `32` | Username length limits after Unicode NFC normalization |
| `MIN_PASSWORD_LENGTH` / `MAX_PASSWORD_LENGTH` | `4` / `120` | Password length limits |
| `MAX_SESSION_AGE` | `2592000` (30 d) | Maximum session cookie lifetime in seconds |
| `INVITE_TTL_HOURS` | `168` | Invite lifetime |
| `RESET_TTL_MINUTES` | `60` | Password-reset link lifetime |

##### Advanced Server Settings

You should not need to modify these settings.

| Key | default | description |
| :--: | :--: | -- |
| `HASH_MEMORY` | `19456` | Argon2id memory in KiB (OWASP minimum) |
| `HASH_ITERATIONS` | `2` | Argon2id iterations (OWASP minimum) |
| `HASH_PARALLELISM` | `1` | Argon2id parallelism |
| `MAX_THREADS` | `0` | Maximum allowed concurrent threads. Zero = automatic |
| `RATE_LIMIT_PER_MINUTE` | `60` | Maximum allowed requests/minute per client. Auth/setup endpoints use half this rate |
| `RATE_LIMIT_BURST` | `5` |  Maximum allowed burst (on top of base limit) |
| `RATE_LIMIT_RESET_MINUTES` | `60` |  Interval to clear reset limiters (to purge old clients and reset counters) |
| `RATE_LIMIT_ALERT` | `300`  |  Exceeding this number of blocked requests triggers an alert in log with offending IP address and blocked request count at last limit reset |
| `REQUEST_SIZE_LIMIT` | `30720` | Maximum allowed request size in bytes. This is to protect from excessively large requests |
| `TRUST_PROXY` | `false` | Trust `X-Forwarded-For` when rate limiting. Only enable behind a proxy you control |

The server refuses to start when `ORIGIN_URL` is not an absolute `http(s)` URL, the database directory is not writable, the username/password limits are inverted or zero, or the Argon2id parameters are below the OWASP floor.

###### Times are expressed in seconds unless stated otherwise

## Run tests

This command will
- run tests
- output a coverage report
- open a detailed coverage report as a web page
```
go test -coverprofile cover.out && go tool cover -html=cover.out
```

## Running a dev server

You can run a dev server without building by using this command.
```
go run .
```
The [frontend](../client) dev server is configured to use this backend server for API calls. Follow the instructions in the frontend [README.md](../client)

## Build the server

Run this command in the `server` folder
```
go build
```

## Run the server

Run the binary created in the previous step
```
./server
```

## Accounts and admin

Accounts are invite-only; the first Admin is created through a one-time setup link. The full model is described in [the design](../docs/design/accounts-and-sharing.md).

On startup, if no admin exists, the server logs:

```
Setup: <ORIGIN_URL>/setup/<token>
```

Open that link and choose the first Admin's username and password. The token is held in memory only, works once and dies when the server restarts. If an admin already exists, no setup link is printed. Setup creates a new admin even when regular users exist; it does not promote an existing user.

For recovery, start the server with `-recover-admin`: if an admin exists it prints a one-hour password-reset link for the oldest admin; if no admin exists it falls back to normal startup (setup link).

The setup/auth endpoints are rate-limited and mutating requests require a same-origin `Origin`/`Sec-Fetch-Site` check plus JSON content type. Successful auth sets the `sessionKey` cookie: `HttpOnly`, `SameSite=Lax`, `Path=/`, `Secure` when `ENABLE_TLS=true` or `ORIGIN_URL` is HTTPS, with `MAX_SESSION_AGE` as `Max-Age`. The client resumes the session through `GET /api/auth/session` and never reads the cookie itself.

Implemented API areas: setup, login/logout/session, password change/reset, account deletion, admin users/invites/shares, owner-scoped notes, and public shared-note reads. Unknown `/api/*` paths return JSON 404 (never the SPA).

## Data persistence

Server state lives in a single SQLite database at `DB_FILE_NAME` (default `./db/note-light.db`) under the writable `./db/` bind mount. The database uses WAL mode, `foreign_keys=ON` and a busy timeout on every connection. `PRAGMA user_version` tracks schema migrations, which run at startup.

Back up with SQLite's backup mechanism or a stopped container, not a live file copy:

```sh
sqlite3 ./db/note-light.db ".backup './db/note-light.db.backup'"
# or: docker compose down && cp -a ./db ./db-backup-$(date +%F) && docker compose up
```

To restore, stop the server/container, replace `note-light.db` (and remove any stale `-wal`/`-shm` files), then start it again. Mount only `./db/` as writable; keep the container root read-only.
