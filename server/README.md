# Backend Server
[![Backend Tests](https://github.com/JValtteri/note-light/actions/workflows/backend-tests.yml/badge.svg)](https://github.com/JValtteri/note-light/actions/workflows/backend-tests.yml)
![Backend Coverage](https://github.com/JValtteri/note-light/blob/badges/.badges/main/backend-coverage-badge.svg)

> **Current status:** the API handlers are not implemented. The server only serves the static frontend. Accounts, online notes and sharing are designed in [docs/design/accounts-and-sharing.md](../docs/design/accounts-and-sharing.md); this README describes the code as it exists today.

## Index

- [Requirements](#requirements)
- [Setup](#setup)
    - [Configure](#configure)
        - [Example config.json](#example-configjson)
- [Run tests](#run-tests)
- [Running dev server](#running-a-dev-server)
- [Build the server](#build-the-server)
- [Run the server](#run-the-server)
- [Accounts and admin (planned)](#accounts-and-admin-planned)
- [Data persistence (planned)](#data-persistence-planned)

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
    "ORIGIN_URL": "localhost",
    "SERVER_PORT": "8000",
    "ENABLE_TLS": false,
    "CERT_FILE": "cert.pem",
    "PRIVATE_KEY_FILE": "privkey.pem"
}
```
If a value is not present in config.json the server uses default value. Default values should be sufficient for most cases

| Key | default | description |
| :--: | :--: | -- |
| `ORIGIN_URL` | `"localhost"` |  |
| `SERVER_PORT` | `"8080"` | port the server is listening on |
| `ENABLE_TLS` | `"false"` | Should the server use HTTPS |
| `CERT_FILE` | `"cert.pem"` | Certificate file for use with HTTPS (optional) |
| `PRIVATE_KEY_FILE` | `"privkey.pem"` | Private key file for use with HTTPS (optional) |
| `SOURCE_DIR` | `"../client/dist"` | Directory where the frontend files are stored |
| `DB_FILE_NAME` | `"./db/db.gob"` | Reserved for the future database file. The server persists nothing today; the design replaces this with SQLite. |
| `MIN_USERNAME_LENGTH` | `4` | Minimum allowed username length (design changes this to 3) |
| `MIN_PASSWORD_LENGTH` | `8` | Minimum allowed password length (design changes this to 4) |
| `MAX_SESSION_AGE` | `2592000` (30 d) | Maximum session cookie lifetime |
| `EXTRA_STRICT_SESSIONS` | `false` | Detect session key forgery. High resource useage |

##### Advanced Server Settings

You should not need to modify these settings.

| Key | default | description |
| :--: | :--: | -- |
| `MAX_THREADS` | `0` | Maximum allowed concurrent threads. Zero = automatic |
| `RATE_LIMIT_PER_MINUTE` | `60` | Maximum allowed requests/minute per client  |
| `RATE_LIMIT_PER_MINUTE_EVENT` | `120` | Maximum allowed requests/minute per client (event info requests) |
| `RATE_LIMIT_BURST` | `5` |  Maximum allowed burst (on top of base limit) |
| `RATE_LIMIT_RESET_MINUTES` | `60` |  Interval to clear reset limiters (to purge old clients and reset counters) |
| `RATE_LIMIT_ALERT` | `300`  |  Exceeding this number of blocked requests triggers an alert in log with offending IP address and blocked request count at last limit reset |
| `REQUEST_SIZE_LIMIT` | `30720` | Maximum allowed request size in bytes. This is to protect from excessively large requests |

There are even more advanced settings that have not been documented here. You can find them in the source [config.go](./internal/config/config.go). There's a reason they are not documented. You shouldn't modify them.

###### Times are expressed in seconds unless stated otherwise

> The accounts/sync design changes several defaults listed above (username and password minimums, the database file, invite/reset TTLs) and removes unused fields. The table reflects the current code; see the [design](../docs/design/accounts-and-sharing.md) for the target configuration.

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

## Accounts and admin (planned)

**Accounts are not implemented.** The server does not create an admin account or issue credentials. The planned model is described in [the design](../docs/design/accounts-and-sharing.md):

- accounts are invite-only, created by redeeming a one-time link minted by an admin;
- when no admin exists, the server prints a one-time setup link on startup;
- `-recover-admin` prints a one-time password-reset link for an existing admin;
- deleting the last admin leaves the instance adminless until the next restart, which prints a fresh setup link.

Until that is implemented, the server only serves the frontend.

## Data persistence (planned)

**The server does not persist state today.** The old `db.gob` snapshot and `server/notes/` directory were never implemented.

The design uses a single SQLite database in WAL mode at `DB_FILE_NAME` (default `./db/note-light.db`), backed by the `./db/` bind mount. Back up with SQLite's backup mechanism or a stopped container, not a live file copy.
