# 12: Session loss and logout purge

**What to build:** Session loss must not destroy Local notes. Logout flushes pending edits and pending deletes when possible; otherwise it warns about unsynced changes before purging. On logout or any 401 the client removes all `C…` records and their index entries, `pending-online-deletes` and cached share tokens, while keeping every `L…` record. A 401 purges automatically, opens login, and shows a revoked-session notice. Stale online records never survive a session loss.

**Blocked by:** 11 — Delete, Unlink and orphaned Online notes.

**Status:** ready-for-agent

- [ ] The API layer maps a 401 from any authenticated call to purge plus open login; all authenticated calls share that behavior.
- [ ] Logout attempts to flush pending edits and deletes; if unsynced work remains, a confirmation warns the User before the purge.
- [ ] The purge removes `C…` keys and index entries, pending online deletes and cached share tokens, and keeps all `L…` keys and index entries.
- [ ] A revoked-session notice is shown once; an ordinary first load with no session stays quiet.
- [ ] Tests cover purge boundaries, flush versus warn, and 401 handling.
- [ ] New UI strings are added to all three locales.

Notes: this is the local-first safety net for logout and revoked sessions; the server-side session invalidation behavior already comes from tickets 02 to 07.
