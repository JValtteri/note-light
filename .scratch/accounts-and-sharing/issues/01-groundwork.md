# 01: Groundwork: green baseline and dead-code removal

**What to build:** Make the repo's build and test baseline trustworthy before feature work, and remove misleading dead code. This is a prefactor, not a user-facing feature: fix the broken client test import so the suite compiles, align the dev proxy with the backend, remove the obsolete backend/UI/config references, and correct deployment instructions that describe behavior the server does not have.

**Blocked by:** None (can start immediately).

**Status:** ready-for-agent

- [ ] `go build ./...` and `go test ./...` pass.
- [ ] Client `npm run test` compiles and passes; the obsolete email validation tests are removed or replaced, and jsdom is available where a test needs it.
- [ ] The Vite dev proxy targets the backend's default port.
- [ ] The commented-out handler block, dead fingerprint code, references to nonexistent `state`/`crypt` packages, the `server/notes/` concept, `staff`-only code, and obsolete config fields (`FIRST_PASSWORD_LENGTH`, `SESSION_KEY_LENGTH`, `EXTRA_STRICT_SESSIONS`, `RATE_LIMIT_PER_MINUTE_EVENT`) are removed; the remaining config tests pass.
- [ ] `docker-compose.yml` mounts `./db/` once at the SQLite location and keeps the read-only root filesystem.
- [ ] `setup.sh` tells the operator to open the setup link printed in the server log, not to expect a generated admin password.
- [ ] The READMEs still state that accounts, online notes and sharing are unimplemented and link to the design document.

Notes: do not remove legacy client API functions that the current UI still calls; their owning slices replace them. Keep the utils and rate-limiter tests green.
