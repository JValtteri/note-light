# Frontend
[![Frontend Tests](https://github.com/JValtteri/note-light/actions/workflows/frontend-tests.yml/badge.svg)](https://github.com/JValtteri/note-light/actions/workflows/frontend-tests.yml)
![Frontend Coverage](https://github.com/JValtteri/note-light/blob/badges/.badges/main/frontend-coverage-badge.svg)

## Index

- [Description](#description)
- [Installing dependencies](#installing-dependencies)
- [Testing](#testing)
    - [Run unit tests](#run-unit-tests)
    - [Run coverage tests](#run-coverage-tests)
    - [Run linter](#run-linter)
- [Running a dev server](#running-a-dev-server)
    - [Without networking](#without-networking)
    - [With networking](#with-networking)
- [Building the frontend](#building-the-frontend)

#### See also:

- [Note-Light](../README.md)
    - **Frontend documentation**
    - [Backend documentation](../server/README.md)

## Description

The frontend uses
- `TypeScript`
- `React`

> Accounts and online/shared notes are designed but not implemented yet; see [the design](../docs/design/accounts-and-sharing.md). The existing test suite does not currently compile (`validEmail` was removed from `utils.ts`), so `npm run test` fails until that is fixed.

As a prerequasite you need to install
- `node` for npm
- `npm` for package management

## Installing dependencies
Once `npm` is installed, you can install everything else with
```
npm install
```

## Setting Up Dev Enviroment

| Action               | Command         |
| --                   | --              |
| Install dependencies | `npm install`   |
| Run unit tests       | `npm run test`  |
| Coverage tests       | `npm run cover` |
| Run linter           | `npm run lint`  |
| Build frontend       | `npm run build` |

## Running a dev server

| Action | Command |
| -- | -- |
| Run without networking | `npm run dev` |
| Run with networking | `npm run host` |

Access dev server at `http://localhost:5173/`

The dev server has been configured in `vite.config.ts` to proxy any API calls to the real backend server. To run the backend server, follow the instructions in [server/README.md](../server)

## Building the frontend

```
npm run build
```
