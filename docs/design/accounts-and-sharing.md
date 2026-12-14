# Accounts, online notes and sharing

Status: accepted design, not implemented
Date: 2026-12-14

This document is the implementation handoff for adding invite-only accounts, server-saved notes and public share links to Note Light. Vocabulary is defined in [`GLOSSARY.md`](../../GLOSSARY.md); the decisions are recorded in [`docs/adr/`](../adr/).

## Contents

1. [Summary](#1-summary)
2. [Goals and non-goals](#2-goals-and-non-goals)
3. [Note model](#3-note-model)
4. [Sync](#4-sync)
5. [Accounts](#5-accounts)
6. [Sharing](#6-sharing)
7. [Server design](#7-server-design)
8. [Client design](#8-client-design)
9. [Migration and compatibility](#9-migration-and-compatibility)
10. [Phased implementation plan](#10-phased-implementation-plan)
11. [Testing strategy](#11-testing-strategy)
12. [Deferred decisions](#12-deferred-decisions)

## 1. Summary

- Accounts are invite-only username/password **Users**. There is no email.
- Every note is a **Local note** by default. A signed-in User may **promote** it once; from then on it is an **Online note** and every save syncs.
- Concurrent edits are reconciled by a word-level three-way rebase. Overlapping edits become a **Conflict** shown in the text.
- A **Shared note** is an Online note with a revocable, unguessable public URL. Anyone with the link can read it; no account is needed.
- Server state lives in SQLite (WAL) under the existing `./db/` bind mount.
- The client stays a single-page React app; four path prefixes (`/s/`, `/invite/`, `/reset/`, `/setup/`) get dedicated views without adding a router.

## 2. Goals and non-goals

### Goals

- Log in from the phone-first app without ruining local-first note taking.
- Save a note to the server deliberately, then keep devices in sync.
- Share a note read-only with someone who has no account.
- Administer a small self-hosted instance without email infrastructure.

### Non-goals (v1)

- Real-time collaboration, websockets or background polling.
- Note history, trash, undo, version browsing.
- Bulk upload of existing local notes.
- Self-service registration or password reset.
- Expiring shares, share passwords, multiple links per note.
- Admin access to other users' note text.
- End-to-end encryption, per-user quotas, horizontal scaling.
- OAuth, passkeys, 2FA, editable display names.

## 3. Note model

### 3.1 Identity

| Thing | Format | Assigned by |
| --- | --- | --- |
| Local note | `L<posix-seconds>` e.g. `L1765791234.567` | Browser (existing logic) |
| Online note | `C<unix-ms>-<user-id>` e.g. `C1765791234567-x7Q2...` | Server on promotion |
| User | 128-bit random, base64url without padding (22 chars) | Server |
| Share token | 256-bit random, base64url (43 chars) | Server |
| Invite / reset / setup token | 256-bit random, base64url (43 chars) | Server |

- The online ID uses the note's original creation time in milliseconds, so promoting an old local note does not make it look new. If that ID already exists for the user, bump by one millisecond and retry.
- Local note IDs are unchanged; this preserves all existing browser data.
- The online ID embeds the user ID, but note access is still scoped by the session. Guessing an ID grants nothing.
- Share tokens are unrelated to note IDs.

### 3.2 States

| State | Meaning | Badge |
| --- | --- | --- |
| Local note | Only in this browser; no server copy | none |
| Online note | Local copy + server copy, revisions in sync | `Online` |
| Online note, dirty | Local edits not yet accepted by the server | `Pending` |
| Online note, offline | Last sync attempt failed for connectivity | `Offline` |
| Online note, conflict | Rebase produced overlapping edits | `Conflict` |
| Shared note | Online note with an active share token | `Shared` |

Badge precedence in the bottom-right corner of the list card:

```
Conflict > Offline > Pending > Shared > Online
```

A Local note has no badge. A Shared note with unsynced edits shows its sync state (`Pending`, `Offline` or `Conflict`), not `Shared`; the link still exists.

### 3.3 Transitions

| Action | From | To | Server effect |
| --- | --- | --- | --- |
| New note + `Save` | — | Local | none |
| `Save on server` | Local | Online | `POST /api/notes`; server assigns `C…` |
| `Save on server` with Share ticked | Local | Shared | create + share in one request |
| `Save` (online note) | Online / Shared | unchanged | `PUT /api/notes/{id}` with text + revision |
| Save with Share ticked | Online | Shared | create token |
| Save with Share un-ticked | Shared | Online | delete token on that Save |
| Delete | Online / Shared | gone | `DELETE /api/notes/{id}`; link dies |
| Keep on this device only | Online / Shared | Local | `DELETE` server copy; restore `L<created>`; link dies |
| Remote delete, local clean | Online / Shared | gone | next pull removes it |
| Remote delete, local dirty | Online / Shared | Local | becomes an orphan Local note, no re-create |
| Logout or 401 | Online / Shared | purged | cached online notes and pending ops removed |

Rules:

- A signed-out user never sees `Save on server`, and cannot share.
- Promotion is explicit and per note. Logging in does not upload anything.
- Once online, every `Save` writes the local copy and pushes. There is no per-save server choice.
- `Save on server` requires connectivity because the server assigns the ID; otherwise the note stays Local and the user sees an error.
- Returning to Local is explicit, never automatic.
- The server effects above happen when a request reaches the server. Offline actions are queued or fail as described in §4.5; logout with unsynced offline changes requires confirmation before the cache is purged.

## 4. Sync

### 4.1 Local storage

| Key | Content |
| --- | --- |
| `note-index` | `;`-separated list of all note IDs (`L…` and `C…`), unchanged convention |
| `L<created>` | `created;modified;base64(text)` — unchanged |
| `C<…>` | JSON record described below |
| `pending-online-deletes` | JSON array of online IDs waiting for `DELETE` confirmation |
| `note-notice` | One-shot orphan/conflict notice shown after a sync |

Online record:

```ts
interface OnlineCache {
  id: string;              // C<ms>-<userID>
  text: string;            // current local text
  created_at: number;      // unix ms
  modified_at: number;     // unix ms
  revision: number;        // server revision the local text is based on
  base_text: string;       // server text at `revision`
  dirty: boolean;          // text differs from base_text
  conflict: boolean;       // conflict markers present, not yet resolved
  shared: boolean;
  share_token: string | null;
}
```

- `base_text` is the three-way merge base. It doubles cached text storage only for online notes, which is acceptable for short notes.
- There are no pending creates: an offline promotion simply fails.
- Pending deletes suppress a server note from reappearing during reconciliation.

### 4.2 Triggers

No timers and no websockets. Sync runs on:

1. app start,
2. window focus / visibility change to visible,
3. browser `online` event,
4. after a successful local save of an online note,
5. opening any note (fetch that note).

A failed request caused by connectivity sets `Offline`; the next trigger retries. A 401 purges online cache, pending ops and share tokens, then opens login.

### 4.3 Reconciliation

Pull list (`GET /api/notes` returns every note including text and revision):

1. For each remote note absent locally → add a clean cache record.
2. For each remote note present and clean with a newer revision → replace text/revision/base.
3. For each remote note present and dirty → rebase (below).
4. For each cached online note absent remotely:
   - if in `pending-online-deletes` → clear the pending entry; if the note was unlinked, keep the Local copy; otherwise keep it deleted;
   - if dirty → convert to a Local note (orphan), preserve text and timestamps, restore `L<created>`, set a one-shot notice;
   - if clean → remove the cache record.
5. Update `shared`, `share_token`, `modified_at` from the server.

Opening a note additionally fetches `GET /api/notes/{id}`:
- 200 → same rules as above for that note; in particular, a dirty note is rebased immediately, so a clean merge pushes and a conflict shows its markers as soon as the note opens;
- 404 and dirty → orphan;
- 404 and clean → remove.

Pushes are serialized per note to avoid racing themselves.

### 4.4 Three-way rebase

Inputs: `base_text` (server text at `base_revision`), local `text`, server current text at revision `R`.

1. If local equals base → adopt server text and revision.
2. If server equals base → push local text with `base_revision`.
3. Otherwise tokenize all three into words plus trailing whitespace and run a word-level diff3.
4. **Clean merge** → replace local text with merged text, push with `base_revision = R`. If the server moved again, repeat (max 3 attempts, then leave dirty + `Offline`).
5. **Overlapping edits** → keep merged text with markers, set `base_text = server text`, `revision = R`, `dirty = true`, `conflict = true`, and do **not** push. The user edits and saves; saving retries the push against `R`.

Marker format:

```
<<<<<<< local
...
=======
...
>>>>>>> server
```

- Pushing conflict markers is allowed if the user saves them, but the client warns when unresolved markers are still present.
- If the merge library throws, fall back to keeping the local text as a Local note and adopting the server version for the online record, so nothing is lost.
- No conflict copies are created.

### 4.5 Delete, unlink, orphan

- **Delete** (online): confirmation, remove local record, `DELETE /api/notes/{id}`. Offline, the deletion is queued. If the note is shared, warn that the public link stays live until the delete reaches the server.
- **Keep on this device only** (unlink): confirmation, `DELETE` the server copy, restore the local ID `L<created>`, keep text and timestamps. Other devices drop their copies, or orphan them if dirty. Offline, the same warning applies to a live share link.
- **Remote delete**: final. An update returns 404 and never recreates. A dirty cached copy becomes a Local orphan with a one-shot notice ("Deleted on another device — kept a local copy"). It restores `L<created>`; if that ID is somehow occupied, it uses the current timestamp.
- No server tombstones: the full note list is enough to detect deletions.

## 5. Accounts

### 5.1 Identity rules

- Username: 3–32 characters after Unicode NFC normalization.
- Allowed: Unicode letters (`\p{L}`), ASCII digits (`0-9`), `.`, `_`, `-`, `@`. Whitespace, control characters, slashes and emoji are rejected.
- Stored as typed (NFC). Uniqueness and login compare under Unicode case folding (`Åsa` and `åsa` are the same account).
- Password: 4–120 characters, any characters, no complexity rules.
- Passwords are hashed with Argon2id using the configured memory/iterations/parallelism.
- Login failures are generic ("invalid username or password") to avoid account enumeration. Registration with a valid invite may report "username taken".
- Unicode confusable usernames are accepted as a residual risk of invite-only, small-instance operation.

### 5.2 Roles

| Role | Can |
| --- | --- |
| `admin` | everything a user can, plus user list, role changes, user deletion, invite minting/revocation, password reset links, share metadata and share revocation |
| `user` | own notes, own shares, own password, own account deletion |
| Guest (no account) | Local notes only |

There is no `staff` role; the inherited role ladder is reduced to these two. Admins never gain access to other users' note text: note endpoints are always owner-scoped, and the admin share list exposes only note ID, owner username and creation time.

### 5.3 Sessions

- Cookie `sessionKey`, HttpOnly, `SameSite=Lax`, `Path=/`, `Max-Age` = `MAX_SESSION_AGE` (30 days).
- `Secure` when TLS is enabled or `ORIGIN_URL` is HTTPS.
- Token: 256-bit random; only SHA-256(token) is stored.
- Login always rotates the session. Logout deletes it.
- Password change invalidates all other sessions and rotates the current one; password reset and account deletion invalidate all of that user's sessions.
- Expired sessions are pruned at startup and on login.
- Mutating requests require a same-origin `Origin`/`Sec-Fetch-Site` check; requests with a body must use JSON content type. `SameSite=Lax` is the second layer.

### 5.4 Bootstrap and recovery

- On startup, if no `admin` exists, generate a 256-bit setup token held only in memory, and log:
  `Setup: <ORIGIN_URL>/setup/<token>`
- The setup page (`/setup/<token>`) creates an admin account (username + password). The token is single-use and dies on restart. A username collision aborts without consuming the token.
- If admins exist, no setup token is generated.
- If regular users exist but no admin does, setup still creates a **new** admin; it does not promote an existing user.
- `-recover-admin` on startup:
  - if an admin exists, mint a one-hour password-reset token for the oldest admin and log its URL;
  - if no admin exists, behave as a normal startup (setup link).
- Deleting or demoting the last admin is allowed. The instance remains adminless until the next restart, which prints a setup link. The server logs a warning but does not print a link mid-run.
- Setup submission is rate-limited like login.

### 5.5 Invites

- Admin mints an invite: 256-bit token, stored hashed, expires after 7 days, single-use, revocable.
- The link is shown **once** at creation: `<origin>/invite/<token>`. If lost, revoke and mint another.
- Redemption (`/invite/<token>`): username + password. In one transaction the invite is checked (unused, unexpired), the user is created with role `user`, and `used_at` is set. A username collision aborts without consuming the invite.
- Redemption logs the new user in.
- Admin list shows pending invites (created, expiry, creator) but never the token.
- Rate-limit redemption like login.

### 5.6 Password reset

- Admin mints a one-hour, single-use reset link for a user: `<origin>/reset/<token>`. Shown once; stored hashed.
- The reset page sets a new password and invalidates all of that user's sessions. It does not log the user in. A validation failure does not consume the token.
- Reset redemption is rate-limited like login.
- There is no self-service "forgot password".

### 5.7 Account deletion

- Self-deletion requires the current password; admin deletion requires confirmation.
- The user row is hard-deleted. Foreign keys cascade to notes, shares, sessions, password resets and invites created by that user.
- Shared links die immediately. Other devices get 401 on the next request and purge their online cache.
- Deleting the last admin is allowed (see recovery).

### 5.8 Client account UI

- Enable the login button; the login dialog handles login only.
- Remove the "New account" checkbox and inline sign-up from the login dialog; registration happens at `/invite/<token>`.
- `/setup/<token>` creates an admin when the instance has none.
- `/reset/<token>` sets a new password.
- `/invite/<token>` shows the invite registration form.
- Admin panel tabs: Users, Invites, Shares. Users show username, role, creation date, note count, reset/delete/role actions. Shares show note ID, owner and creation time, with revoke.
- Self-service account view: change password, delete account.

## 6. Sharing

### 6.1 Model

- Sharing is a property of an Online note: at most one share per note.
- The tickbox lives in the note editor. Its state is applied when `Save` is pressed; un-ticking and saving revokes when that save reaches the server. Un-ticking without saving does nothing.
- On a Local note the tickbox is still visible. Ticking it makes the primary action `Save on server`, which creates and shares in one request; a plain local `Save` cannot share.
- Enabling sharing mints a 256-bit token and returns it (and on list/get thereafter) so the owner can copy the link from any device.
- Disabling deletes the token as soon as that save reaches the server; the URL then returns 404.
- Re-enabling mints a **new** token; the old URL stays dead.
- Edits to a Shared note appear on the public page after the save reaches the server.
- Shares do not expire. Deleting the note or the owner kills the link.
- If the owner is offline, un-sharing cannot take effect: the save fails, the local record stays `shared`, and the UI warns. Deleting a shared note offline likewise warns that the link stays live until sync.

### 6.2 Public page

- URL: `/s/<token>`.
- The server serves the SPA for that prefix; the client detects the path before mounting the main app, fetches `GET /api/public/notes/<token>` and renders read-only markdown with the existing `marked` + `DOMPurify` renderer.
- Shows the note text and last-modified date. Never the owner, note ID, creation date or other notes.
- Page title is the existing derived title.
- No login, no app chrome, no edit controls.
- `X-Robots-Tag: noindex, nofollow`, `Referrer-Policy: no-referrer`, `Cache-Control: no-store`.
- Public fetch uses `credentials: omit`; the endpoint ignores cookies.
- Rate-limited per IP.
- Invalid, revoked or deleted token → a branded "note not found" page.

### 6.3 Admin moderation

- Admin share list is metadata only: note ID, owner username, created time. It never includes the token or the note text.
- Revoking deletes the share row; the note stays online.

## 7. Server design

### 7.1 Keep, change, remove

The current backend is a gutted copy of another project. Treat it as raw material.

| Keep | Change | Remove |
| --- | --- | --- |
| config loader (JSON → struct with defaults), TLS start, static file serving, request-size limit, rate limiter implementation, `utils` helpers and tests, `internal/` layout, CI shape | routes and handlers, DB filename, config fields and validated lengths, error format, static handler (add SPA prefixes), rate limiter wiring, logging | the commented handler block, dead `fingerprint.go`, references to nonexistent `state`/`crypt` packages, the `server/notes/` concept, the `staff` role and any staff-only middleware, `FIRST_PASSWORD_LENGTH`, `SESSION_KEY_LENGTH`, `EXTRA_STRICT_SESSIONS`, `RATE_LIMIT_PER_MINUTE_EVENT`, stale tests for removed behavior |

The old `/api/user/*` and `/api/admin/*` clients and comment blocks are not a contract. The client is updated to the API below.

### 7.2 Package layout

```
server/
  main.go                    flags, logo, startup
  internal/
    config/                  config struct, validation, defaults
    store/                   SQLite open, migrations, queries
    auth/                    users, sessions, passwords, invites, resets, setup/recovery
    notes/                   note service, ID generation, revision CAS
    shares/                  share tokens, public lookup
    httpapi/                 mux, middleware, handlers, origin/CSRF checks
    ratelimiter/             existing limiter, wired to routes
    utils/                   existing helpers
```

Handlers stay thin; domain packages own transactions. `store` does not import domain packages.

### 7.3 Configuration

| Key | Default | Notes |
| --- | --- | --- |
| `ORIGIN_URL` | `http://localhost:8080` | Public base URL, used for setup/recovery links printed in logs. Include scheme. |
| `SERVER_PORT` | `8080` | |
| `ENABLE_TLS`, `CERT_FILE`, `PRIVATE_KEY_FILE` | false, `cert.pem`, `privkey.pem` | |
| `SOURCE_DIR` | `../client/dist` | |
| `DB_FILE_NAME` | `./db/note-light.db` | SQLite file inside the writable `./db/` mount |
| `MIN_USERNAME_LENGTH` / `MAX_USERNAME_LENGTH` | `3` / `32` | |
| `MIN_PASSWORD_LENGTH` / `MAX_PASSWORD_LENGTH` | `4` / `120` | |
| `MAX_SESSION_AGE` | `2592000` | seconds |
| `HASH_MEMORY`, `HASH_ITERATIONS`, `HASH_PARALLELISM` | `19*1024`, `2`, `1` | Argon2id; OWASP minimum |
| `INVITE_TTL_HOURS` | `168` | 7 days |
| `RESET_TTL_MINUTES` | `60` | |
| `RATE_LIMIT_PER_MINUTE`, `RATE_LIMIT_BURST`, `RATE_LIMIT_RESET_MINUTES`, `RATE_LIMIT_ALERT` | `60`, `5`, `60`, `300` | general; auth endpoints use half the rate |
| `REQUEST_SIZE_LIMIT` | `30720` | bytes |
| `TRUST_PROXY` | `false` | trust `X-Forwarded-For` for rate limiting |
| `MAX_THREADS` | `0` | unchanged |

Validated at startup: username/password limits sane, `ORIGIN_URL` parseable, DB directory writable, Argon2 parameters above a floor. Remove the fields listed in §7.1.

### 7.4 Schema (v1)

```sql
PRAGMA journal_mode = WAL;
PRAGMA foreign_keys = ON;

CREATE TABLE users (
  id              TEXT PRIMARY KEY,              -- 16 random bytes, base64url
  username        TEXT NOT NULL,                 -- NFC, as typed
  username_folded TEXT NOT NULL UNIQUE,          -- NFC + Unicode casefold
  password_hash   TEXT NOT NULL,                 -- Argon2id encoded
  role            TEXT NOT NULL CHECK (role IN ('admin', 'user')),
  created_at      INTEGER NOT NULL               -- unix ms
);

CREATE TABLE sessions (
  token_hash BLOB PRIMARY KEY,                   -- SHA-256(cookie token)
  user_id    TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  created_at INTEGER NOT NULL,
  expires_at INTEGER NOT NULL
);
CREATE INDEX sessions_user ON sessions(user_id);

CREATE TABLE notes (
  id          TEXT PRIMARY KEY,                  -- C<ms>-<userID>
  user_id     TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  text        TEXT NOT NULL,
  created_at  INTEGER NOT NULL,
  modified_at INTEGER NOT NULL,
  revision    INTEGER NOT NULL                   -- starts at 1
);
CREATE INDEX notes_user ON notes(user_id, modified_at DESC);

CREATE TABLE shares (
  note_id    TEXT PRIMARY KEY REFERENCES notes(id) ON DELETE CASCADE,
  token      TEXT NOT NULL UNIQUE,               -- raw 43 chars; recoverable by owner
  created_at INTEGER NOT NULL
);

CREATE TABLE invites (
  id         TEXT PRIMARY KEY,                   -- random, for admin list
  token_hash BLOB NOT NULL UNIQUE,
  created_by TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  created_at INTEGER NOT NULL,
  expires_at INTEGER NOT NULL,
  used_at    INTEGER
);

CREATE TABLE password_resets (
  token_hash BLOB PRIMARY KEY,
  user_id    TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  created_at INTEGER NOT NULL,
  expires_at INTEGER NOT NULL,
  used_at    INTEGER
);
```

- `PRAGMA user_version` holds the schema version; migrations run sequentially at startup in a transaction.
- WAL mode is persistent; set `foreign_keys = ON` and a `busy_timeout` on every connection.
- Use `BEGIN IMMEDIATE` for read-modify-write transactions: note update, invite redemption, password reset.
- Setup and recovery tokens live in memory only; they die on restart.
- `shares.token` is raw by design; all other bearer tokens are stored hashed.

### 7.5 API

Conventions:

- JSON, `snake_case` fields, timestamps in Unix **milliseconds**.
- Session cookie auth; no bearer tokens in v1.
- Error body: `{ "error": "code", "message": "human readable" }`.
- Status: 400 validation, 401 unauthenticated, 403 forbidden/CSRF, 404 missing, 409 revision conflict, 410 expired/used token, 413 too large, 429 rate limited.
- Auth endpoints rate-limited at half the general rate. Public share reads rate-limited per IP.

#### Auth

| Method | Path | Body | Success |
| --- | --- | --- | --- |
| `POST` | `/api/auth/login` | `{username,password}` | 200 `{user, expires_at}` + cookie |
| `POST` | `/api/auth/logout` | — | 204 |
| `GET` | `/api/auth/session` | — | 200 `{user, expires_at}` or 401 |
| `POST` | `/api/auth/register/{invite}` | `{username,password}` | 201 `{user, expires_at}` + cookie |
| `POST` | `/api/auth/password` | `{current_password,new_password}` | 204 + rotated cookie |
| `POST` | `/api/auth/reset/{token}` | `{new_password}` | 204 |
| `POST` | `/api/auth/account/delete` | `{password}` | 204 |
| `POST` | `/api/setup/{token}` | `{username,password}` | 201 admin + cookie |

`user` is `{id, username, role, created_at}`.

#### Notes

| Method | Path | Body | Success |
| --- | --- | --- | --- |
| `GET` | `/api/notes` | — | 200 `[note]` |
| `GET` | `/api/notes/{id}` | — | 200 `note` or 404 |
| `POST` | `/api/notes` | `{text, created_at, share}` | 201 `note` |
| `PUT` | `/api/notes/{id}` | `{text, base_revision, share?}` | 200 `note`; 409 `note`; 404 |
| `DELETE` | `/api/notes/{id}` | — | 204 (idempotent) |

`note`:

```json
{
  "id": "C1765791234567-x7Q2...",
  "text": "...",
  "created_at": 1765791234567,
  "modified_at": 1765791239999,
  "revision": 7,
  "shared": true,
  "share_token": "..." 
}
```

- `share_token` is `null` when not shared. It is returned to the owner on list/get/create/update.
- `POST /api/notes` ignores any client ID, assigns `C<ms>-<userID>` from `created_at`, sets `modified_at` to now and `revision` to 1. `share: true` creates a token.
- `PUT` is compare-and-swap on `revision`. `share` is tri-state: omitted = unchanged, `true` = create if missing (return new token), `false` = delete.
- `PUT` never creates. Missing note is 404.
- `text` is limited by `REQUEST_SIZE_LIMIT`.

#### Admin

| Method | Path | Body | Success |
| --- | --- | --- | --- |
| `GET` | `/api/admin/users` | — | 200 `[{id,username,role,created_at,note_count,shared_count}]` |
| `PUT` | `/api/admin/users/{id}/role` | `{role}` | 200 |
| `DELETE` | `/api/admin/users/{id}` | — | 204 |
| `POST` | `/api/admin/users/{id}/reset` | — | 201 `{token, expires_at}` |
| `GET` | `/api/admin/invites` | — | 200 `[{id,created_at,expires_at,created_by}]` |
| `POST` | `/api/admin/invites` | — | 201 `{token, expires_at}` |
| `DELETE` | `/api/admin/invites/{id}` | — | 204 |
| `GET` | `/api/admin/shares` | — | 200 `[{note_id,username,created_at}]` |
| `DELETE` | `/api/admin/shares/{note_id}` | — | 204 |

- Tokens are returned once; the client builds `<origin>/invite/<token>` and `<origin>/reset/<token>`.
- Admins cannot call note endpoints for other users.

#### Public

| Method | Path | Success |
| --- | --- | --- |
| `GET` | `/api/public/notes/{token}` | 200 `{text, modified_at}` or 404 |

No ID, owner, title or timestamps other than `modified_at`.

### 7.6 Static serving and SPA routes

The server serves `client/dist` as today, plus a fallback to `index.html` for:

```
/s/...       public share view
/invite/...  invite registration
/reset/...   password reset
/setup/...   first-admin setup
```

Unknown `/api/*` paths still 404 (never the SPA). All other paths keep normal static behavior.

### 7.7 Security notes

- Argon2id with encoded salt and parameters; constant-time comparisons where applicable.
- Session, invite and reset tokens are high-entropy; invite/reset stored hashed.
- Setup/recovery tokens are printed to logs by design, single-use, and short-lived (until restart / 1 hour).
- No token, password or note text in logs.
- CSRF: same-origin `Origin`/`Sec-Fetch-Site` check on mutating methods plus `SameSite=Lax`.
- Public page: noindex, no-referrer, no-store, rate-limited.
- Admin cannot read note text; note queries always include `user_id`.
- The database file must live on the writable bind mount; the container root stays read-only.
- TLS is recommended; without it, session cookies are not `Secure`.
- Backups must use SQLite's backup mechanism or a stopped container, not a live file copy.

## 8. Client design

### 8.1 API layer

- Replace `client/src/api/api.ts` with the endpoints above; typed `ApiError` carrying status and code.
- A 401 from any authenticated call purges online cache and opens login.
- Session resume always calls `GET /api/auth/session`; the client no longer reads or writes the session cookie (it becomes HttpOnly).
- `client/src/utils/cookie.ts` stops being used for the session and can be removed once nothing else needs it.
- Public fetch uses `credentials: "omit"`.

### 8.2 Local storage

As in §4.1. Keep the existing local note format and index convention so old browsers upgrade without migration. New online records are JSON. When a Local note is promoted, remove the `L…` key and index entry, add the `C…` key, and keep the editor open on the new note.

On logout or 401:
- flush pending edits and pending deletes if possible;
- otherwise warn about unsynced changes (logout only; a 401 purges automatically);
- remove all `C…` records, their index entries, `pending-online-deletes`, and cached share tokens;
- keep all `L…` records.

### 8.3 UI

- **Title bar**: enable login; show username and admin badge; logout.
- **Login dialog**: login only; remove the sign-up checkbox. Link to "have an invite?" text.
- **Note list**: local and online notes together, sorted by modified; badge bottom-right per §3.2; refresh after login/logout.
- **Detail view**: show `Online`/`Shared`, copy-link button, `Keep on this device only`, delete. Local notes show `Save on server` when signed in.
- **Editor**: `Save` always; `Save on server` for Local notes when signed in (hidden when signed out); share tickbox; conflict markers are ordinary text; warn if markers remain.
- **Admin panel**: Users / Invites / Shares tabs as in §5.8.
- **Views**: `/s/…`, `/invite/…`, `/reset/…`, `/setup/…` render dedicated views; no router library, just a top-level pathname switch before the main app.
- **Notices**: one-shot popups for orphaned notes, revoked sessions, conflict and offline states.

### 8.4 Merge module

- New module (e.g. `client/src/sync/merge.ts`) using a word-level diff3 implementation (`node-diff3` or equivalent, token arrays).
- Tokenization keeps whitespace with the preceding token so merges preserve formatting.
- Unit tests pin: disjoint edits, appends to the same line, same-word edits (conflict), deletions on one side, whitespace-only changes, empty note.

### 8.5 State handling

- Keep the existing signal-based state; add sync state (`pending`, `offline`, `conflict`) per note.
- Trigger pulls on the events in §4.2.
- Serialize pushes per note; keep a global "syncing" indicator optional.
- After login/logout, force a list refresh (today it does not).

## 9. Migration and compatibility

- **Server**: fresh database; no legacy data exists. `user_version` starts at 1.
- **Client local notes**: existing `L<timestamp>` keys and `note-index` are read unchanged. No bulk conversion, no upload.
- **Old session cookie**: the new server does not recognise it; `GET /api/auth/session` returns 401 and expires the cookie. No error popup on first load.
- **Broken frontend tests**: `client/src/utils/test.utils.ts` imports a removed `validEmail`; fix before relying on `npm run test`. The jest environment is `node`; merge tests fit, component tests need `jsdom`.
- **Dev proxy**: `vite.config.ts` proxies `/api` to port 3000 while the server defaults to 8080; align it during implementation.
- **Disabled UI**: the login button and mobile/desktop logout buttons are hard-disabled; enable them.
- **Editor save behavior**: `NoteEditor.tsx` currently calls `handleSaveNote(user.value.loggedIn)`, so a signed-in user's `Save` already writes to the server. Invert this: `Save` is always local, and a separate `Save on server` action is shown only for Local notes when signed in.
- **Note list branching**: `App.tsx` currently renders either local or server notes based on `loggedIn`; it must render one unified list from the local index, with online records refreshed from the server.
- **Dead/misleading backend**: remove the commented handler block, unused fingerprint, and nonexistent package references; correct the README claims called out in this section and in §7.1.
- **Compose**: remove the duplicate `./db/:/app/server/notes/` mount; keep only `/app/server/db/`. The `read_only` root stays.
- **Setup script**: its message about a generated admin password is wrong; replace with "open the setup link printed in the server log".
- **Docs**: the root, client and server READMEs previously promised an auto-created admin, `db.gob` state and `server/notes/`. They now state that accounts and online notes are unimplemented and link to this document.

## 10. Phased implementation plan

### Phase 0 — Groundwork

- Fix the broken client test import; make `npm run test` compile.
- Align the Vite proxy with the backend port.
- Remove dead backend code and stale comments; keep the utils/rate limiter/config tests green.
- Keep the README status notes accurate; they link here and state that accounts and online notes are unimplemented.

Done when: `go build ./...`, `go test ./...` pass; client tests compile; docs match reality.

### Phase 1 — Accounts

- SQLite store, migrations, config validation, Argon2id, sessions, CSRF/origin middleware, rate limiter wiring.
- Setup link, `-recover-admin`, invites, login/logout/session, password change/reset, user admin, account deletion.
- Client: enable login, remove inline sign-up, add `/invite`, `/reset`, `/setup`, admin panel, self-service password/delete.
- Update setup script message and Docker docs.

Done when: an admin can bootstrap, mint an invite, a user can register/login/reset, roles and deletions work, and sessions are HttpOnly.

### Phase 2 — Online notes and sync

- Note service, ID generation, revision CAS, note endpoints, owner scoping.
- Client: online cache record, promotion, sync triggers, reconciliation, word-level rebase, conflict markers, delete/unlink/orphan, badges, both notes in one list.
- Tests: merge fixtures, sync reconciliation, 409/404 paths, logout purge.

Done when: two browsers of one account converge, conflicts are lossless, remote deletes cannot resurrect, signed-out users see only local notes.

### Phase 3 — Sharing

- Share table, toggle on create/update, public endpoint, SPA route, headers, rate limit.
- Client: tickbox, copy link, public view, unshare-on-save, admin share metadata/revoke.
- Tests: token lifecycle, revocation, public response contains no identity, admin cannot read text.

Done when: a link opened in a private window shows the note, un-sharing kills it immediately, re-sharing yields a new URL, and the public page leaks no owner.

### Phase 4 — Deployment and hardening

- Compose: remove the notes mount, keep `./db/`; document SQLite backups and `ORIGIN_URL`.
- Update root README, server README, setup script, ATTRIBUTION for new dependencies.
- Manual pass on phone/PWA behaviour, offline/online, TLS cookie flags.
- Optional: enable the manual CI workflows on pull requests.

## 11. Testing strategy

**Go unit tests**
- username NFC/casefold and allowed-character validation;
- note ID format and collision bump;
- Argon2id encode/verify;
- invite single-use, expiry, revocation, username-collision rollback;
- reset single-use and session invalidation;
- session hashing/expiry;
- revision CAS (success, 409, 404);
- share create/revoke/re-share;
- user deletion cascades.

**Go integration tests** (`httptest` + temp SQLite)
- setup → invite → register → login → note CRUD → share → public read → revoke;
- admin cannot fetch another user's note;
- public response has no ID, owner or created date;
- rate limiting and request-size limits;
- last-admin deletion leaves no admin, restart produces setup again (unit-level).

**Client tests**
- merge module fixtures;
- local storage record/index/purge;
- reconciliation: remote add/update/delete, dirty orphan, pending delete suppression, 409 rebase, 404 orphan;
- badge precedence;
- API error mapping (401 purge, 409 merge, 404 orphan).

**Manual**
- two browsers on one account: promotion, edit, conflict, delete, unlink;
- phone PWA offline: dirty note, reconnect, badge states;
- share link in a private window and logged out; revoke; re-share;
- admin cannot see note text; invite/reset/setup flows;
- SQLite backup and container restart.

## 12. Deferred decisions

These are intentionally out of v1 and do not block implementation:

- share expiry, share passwords, multiple links per note, public galleries;
- note history, trash, undo, conflict-copy UI;
- offline promotion and bulk upload;
- polling/websockets/real-time presence;
- email (verification, reset, notifications);
- OAuth/passkeys/2FA, display names, avatars;
- per-user quotas, search/tags/folders;
- E2EE, at-rest encryption, multi-instance deployment;
- admin access to note contents;
- trusted-proxy configuration beyond a boolean;
- link-preview metadata for shares.
