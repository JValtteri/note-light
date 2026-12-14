# 02: First Admin via Setup link

**What to build:** On a fresh instance with no Admin, the server logs a single-use Setup link. Visiting it lets the operator create the first Admin with a Username and password, establishes an HttpOnly session, and lands signed in; reloading the page resumes that session. The server stores Users and sessions in SQLite under the writable `./db/` mount using the design's v1 schema and sequential migrations. The Setup token is memory-only, single-use, and dies on restart. It is not generated when an Admin already exists, and a Username collision aborts without consuming it.

**Blocked by:** 01 — Groundwork: green baseline and dead-code removal.

**Status:** ready-for-agent

- [ ] SQLite opens in WAL mode with `foreign_keys=ON` and a busy timeout on every connection; the v1 schema and migrations from the design are applied and `user_version` is managed.
- [ ] Config validation checks `ORIGIN_URL` parseability, DB directory writability, sane Username/password limits, and an Argon2id parameter floor; the obsolete fields listed in the design are gone.
- [ ] Usernames are validated per the design (NFC, allowed characters, 3–32, casefold uniqueness); passwords are 4–120 characters; passwords are stored as encoded Argon2id hashes.
- [ ] The Setup token is 256-bit, held only in memory, single-use, not generated when an Admin exists, and not consumed by a rejected Username collision.
- [ ] Session tokens are 256-bit and only their SHA-256 hash is stored. The `sessionKey` cookie is HttpOnly, `SameSite=Lax`, `Path=/`, `Secure` when TLS is enabled or `ORIGIN_URL` is HTTPS, with the configured Max-Age.
- [ ] Mutating setup/auth requests require a same-origin `Origin`/`Sec-Fetch-Site` check, JSON content type, and the request-size limit; setup and auth endpoints are rate-limited at half the general rate.
- [ ] `POST /api/setup/{token}` creates the Admin, sets the session cookie, and returns the User; `GET /api/auth/session` returns the current User or 401; an old/invalid cookie produces a quiet 401 on load.
- [ ] `/setup/<token>` is served as an SPA route with a working setup view; unknown `/api/*` paths still 404 instead of returning the SPA.
- [ ] Tests cover Username validation, Argon2id encode/verify, Setup single-use and collision behavior, session hashing/expiry, and origin/content-type rejection.

Notes: the full v1 schema is created here so later slices do not need migration churn. Do not add login/logout yet; ticket 03 owns them.
