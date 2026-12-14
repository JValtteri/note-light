# 09: Online note Sync across devices

**What to build:** The note list becomes one unified list of Local and Online notes sorted by modified time. Sync pulls the server's note list on app start, window focus or visibility change, the browser `online` event, and when a note is opened. Clean remote notes are added or updated; clean cached online notes that are absent remotely are removed. Badges show `Online`, `Pending` and `Offline` with the agreed precedence. Login and logout force a list refresh.

**Blocked by:** 08 — Promotion: Save on server.

**Status:** ready-for-agent

- [ ] The client runs pull on exactly the design's triggers: app start, focus/visibility, `online`, after a successful online-note save, and on opening a note.
- [ ] Pull adds clean remote records, updates clean records whose revision advanced, and removes clean cached records that are absent remotely.
- [ ] Opening a note fetches it and applies the same reconciliation; a 404 on a clean note removes it, while a dirty note is left for ticket 11.
- [ ] The list reads from the local index, mixes `L…` and `C…` notes, sorts by modified, and no longer branches on whether the User is signed in.
- [ ] Badge precedence is `Conflict > Offline > Pending > Shared > Online`; this ticket makes `Online`, `Pending` and `Offline` visible, leaving `Shared` and `Conflict` to later tickets.
- [ ] Shared and share-token fields round-trip through list/get even before the sharing UI exists.
- [ ] Login and logout refresh the list.
- [ ] Tests cover reconciliation add/update/remove, trigger wiring, badge precedence, and unified ordering.
- [ ] New UI strings are added to all three locales.

Notes: pending creates do not exist; an offline promotion simply fails. Dirty-note conflicts and deletions are handled by tickets 10 and 11.
