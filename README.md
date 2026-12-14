# Note-Light

[![Docker Image Build](https://github.com/JValtteri/note-light/actions/workflows/build-docker-image.yml/badge.svg)](https://github.com/JValtteri/note-light/actions/workflows/build-docker-image.yml)

> **Not feature complete**

Fast, light weight notetaking web-app.

Local notes for quick personal notes, when you really need to write something down quickly.

### Intended primary use case is to use on a smart phone and "install" it, to use like an app.

- On Android this is done with Google Chrome and selecting [**add to home screen**](https://support.google.com/chrome/answer/9658361?hl=en&co=GENIE.Platform%3DAndroid).
- On iPhone [**follow this guide**](https://support.apple.com/guide/iphone/open-as-web-app-iphea86e5236/ios)

## Planned features

- [x] Local note
- [x] Multiple local notes
- [ ] Online notes (invite-only accounts)
- [ ] Shared notes with a share link

The design for the unchecked features is in [docs/design/accounts-and-sharing.md](./docs/design/accounts-and-sharing.md). First-admin setup and SQLite persistence are implemented; online notes and sharing are **not implemented yet**.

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
curl -fsSL "https://raw.githubusercontent.com/JValtteri/note-light/refs/heads/main/setup.sh" | sh
```

### Manual install

> These instructions lag behind development. It's recommended to use the setup script.

```
note-light
 ├─ docker-compose.yml
 ├─ config.json
 ├─ db         (auto-generated; SQLite)
 ├─ logo.png   (optional)
 └─ images     (optional)
    └─ ...
```

> The `db` directory holds the SQLite database (users and sessions today; notes once online notes are implemented).

**NOTE** container uses user `note` UID `10011`. Make sure the file permissions are appropriate.

1. Copy [docker-compose.yml](./docker-compose.yml).
1. Copy [config.json.example](./server/config.json.example) and rename it to `config.json`.
1. Configure it as described in the [backend documentation](./server/README.md#configure).
1. Check [docker-compose.yml](./docker-compose.yml) as necessary:
    - image version
    - mount settings
    - port
1. Run `docker compose up`
1. Read the log output for any issues
1. Press `D` to detach from server console

You can check the logs at any time with
```sh
docker logs note-light
```

## How to Use

You can use the app without logging in. In that case notes are **Local notes**, saved in browser local storage and available on the same device and browser.

**Warning!** Local notes may be deleted if you reinstall your browser, delete browser data or change devices. Local notes are not intended for long-term storage of important data.

First-admin setup and SQLite persistence are implemented. Online notes, sharing, login and invites are designed but not implemented yet; see [the design](./docs/design/accounts-and-sharing.md). Until then the app is local-only.

## How to Administer

On a fresh instance the server prints a one-time setup link: `Setup: <ORIGIN_URL>/setup/<token>`. Open it to create the first `admin` account. The link is held in memory only, works once and dies on restart. Login, invites, password reset and online notes are not implemented yet; their planned model is described in [the design](./docs/design/accounts-and-sharing.md).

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
