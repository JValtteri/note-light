# 15: Deployment, SQLite backup and docs

**What to build:** Make the finished system deployable and recoverable. Align the compose setup with the SQLite bind mount and read-only root, document safe SQLite backup and restore plus `ORIGIN_URL`, verify TLS cookie flags, update the READMEs, setup script and ATTRIBUTION for the new dependencies, and run a manual phone/PWA/offline pass. Optionally enable the manual CI workflows on pull requests.

**Blocked by:** 12 — Session loss and logout purge; 14 — Revoking and re-creating Share links.

**Status:** ready-for-agent

- [ ] Compose mounts only the writable `./db/` directory at the SQLite location; the read-only root filesystem stays in place.
- [ ] Docs cover SQLite backup and restore using the backup mechanism or a stopped container, plus `ORIGIN_URL` and TLS.
- [ ] Session cookie flags are verified with and without TLS.
- [ ] Root, client and server READMEs match implemented behavior and link to the design document; the setup script is correct.
- [ ] ATTRIBUTION lists the new dependencies, including the SQLite driver, Argon2id and the merge/diff3 library.
- [ ] Manual pass covers two browsers on one User, promotion, edit, conflict, delete, unlink, share and revoke, offline/reconnect, and phone PWA behavior.
- [ ] The optional CI workflows are enabled for pull requests without breaking existing checks.
