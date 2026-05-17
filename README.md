![](./client/public/logo.png)

# Note-Light

[![Docker Image Build](https://github.com/JValtteri/note-light/actions/workflows/build-docker-image.yml/badge.svg)](https://github.com/JValtteri/note-light/actions/workflows/build-docker-image.yml)

> **Not feature complete**

Fast, light weight notetaking web-app.

Local notes for quick personal notes, when you really need to write something down quickly.

### Intended primary use case is to use on a smart phone and "install" it, to use like an app.

- On Android this is done with Google Chrome and selecting [**add to home screen**](https://support.google.com/chrome/answer/9658361?hl=en&co=GENIE.Platform%3DAndroid).
- On iPhone [**follow this guide**](https://support.apple.com/guide/iphone/open-as-web-app-iphea86e5236/ios)

## Features

- [x] Local notes (saved in browser local storage)
- [x] Multiple local notes
- [x] Invite-only accounts and first-admin setup
- [x] Online notes with sync across devices
- [x] Shared notes with a revocable public share link

Design and vocabulary: [docs/design/accounts-and-sharing.md](./docs/design/accounts-and-sharing.md) and [GLOSSARY.md](./GLOSSARY.md).

## How to setup dev enviroment

|       | [Frontend](./client/README.md) | [Backend](./server/README.md) |
| ----- | :-------------------: | :----: |
| Lang  | TypeScript <br> React |   Go   |
| vers. | >=5.8.3 <br> >=19.1.1 | >=1.24 |

|           |                                    |
| --------- | :--------------------------------: |
| Frontend  | See [Frontend](./client/README.md) |
| Backend   | See [Backend](./server/README.md)  |

## How to Deploy With Docker

Run auto-setup
```
curl -fsSL "https://raw.githubusercontent.com/JValtteri/note-light/refs/heads/main/setup.sh" | bash
```

### Manual install

```
note-light
 ├─ docker-compose.yml
 ├─ config.json
 ├─ db         (auto-generated; SQLite database lives here)
 ├─ logo.png   (optional)
 └─ images     (optional)
    └─ ...
```

> The `db/` directory holds the SQLite database (`note-light.db`). It is the only writable application data that must survive container replacement.

**NOTE** container uses user `note` UID `10011`. Make sure the file permissions are appropriate.

1. Copy [docker-compose.yml](./docker-compose.yml).
1. Copy [config.json.example](./server/config.json.example) and rename it to `config.json`.
1. Configure it as described in the [backend documentation](./server/README.md#configure). Set `ORIGIN_URL` to the public `http(s)` origin users will open.
1. Check [docker-compose.yml](./docker-compose.yml) as necessary:
    - image version
    - port
    - keep `./db/:/app/server/db/` as the only writable data mount
    - keep the read-only root filesystem (`read_only: true`)
1. Run `docker compose up`
1. Read the log output for any issues. On a fresh instance it prints `Setup: <ORIGIN_URL>/setup/<token>`.
1. Press `D` to detach from server console

You can check the logs at any time with
```sh
docker logs note-light
```

### TLS and origin

- `ORIGIN_URL` must be the public origin (scheme + host, and port when needed), for example `https://notes.example.com`. The server uses it for setup/recovery links and to decide whether the session cookie can be marked `Secure` when TLS is terminated outside the container.
- Enable TLS either by terminating HTTPS in front of Note Light and setting `ORIGIN_URL` to an `https://` URL, or by setting `ENABLE_TLS=true` with `CERT_FILE`/`PRIVATE_KEY_FILE`.
- Session cookies are always `HttpOnly`, `SameSite=Lax`, `Path=/`. They are `Secure` when `ENABLE_TLS=true` or `ORIGIN_URL` is HTTPS. Do not use plain HTTP except for local development.

### SQLite backup and restore

The database is a single SQLite file at `./db/note-light.db` (WAL mode). Back up using SQLite's backup mechanism or a stopped container; **do not copy a live database file** while the server is running.

Safe backup options:

```sh
# Preferred: SQLite backup API (creates a consistent copy)
sqlite3 ./db/note-light.db ".backup './db/note-light.db.backup'"

# Or stop the container, then copy the whole db directory
docker compose down
cp -a ./db ./db-backup-$(date +%F)
docker compose up
```

Restore:

```sh
docker compose down
# Replace the database file (and any -wal/-shm files) with the backup
cp ./db-backup/note-light.db ./db/note-light.db
rm -f ./db/note-light.db-wal ./db/note-light.db-shm
docker compose up
```

After restoring, verify the admin can sign in and notes load. If you restore an older backup, sessions/tokens created after that backup will not exist.

More detail: [docs/DEPLOYMENT.md](./docs/DEPLOYMENT.md).

## How to Use

You can use the app without logging in. In that case notes are **Local notes**, saved in browser local storage and available on the same device and browser.

**Warning!** Local notes may be deleted if you reinstall your browser, delete browser data or change devices. Local notes are not intended for long-term storage of important data.

Signed-in users can promote a Local note to an **Online note** (`Save on server`). Once a note is online, saves sync to the server. Online notes can be shared with a revocable public link. Signing out or losing the session purges cached online notes from the browser; Local notes remain.

See [the design](./docs/design/accounts-and-sharing.md) for the full model (sync, conflicts, sharing, recovery).

## How to Administer

On a fresh instance the server prints a one-time setup link: `Setup: <ORIGIN_URL>/setup/<token>`. Open it to create the first `admin` account. The link is held in memory only, works once and dies on restart.

Admins can invite users, reset passwords, manage roles/users, and revoke shared links from the admin panel. See [the design](./docs/design/accounts-and-sharing.md) for the account and sharing model.

The commands below are the current server operations.

| Action | Command |
| -- | -- |
| Start server | `docker compose up` |
| Stop server | `docker compose down` |
| View logs | `docker logs [container_name]` |

#### To update the server
You should run the following commands:
```sh
docker logs [container_name]    # to view the logs before they are wiped
docker compose down             # stop the server
docker compose pull             # download the update
docker compose up               # start the server
```

## License

[See LICENSE](./LICENSE)
