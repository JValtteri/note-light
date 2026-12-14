# 08: Promotion: Save on server

**What to build:** A signed-in User can turn a Local note into an Online note with `Save on server`. The server assigns the Online ID from the note's original creation time, stores the text and timestamps with a revision, and scopes every access to the owner. From then on, every `Save` writes the local copy and pushes with revision compare-and-swap. Promotion requires connectivity: if it fails, the note stays Local and the User sees an error. The client keeps an online cache record with the last synced text and revision. Signed-out users never see `Save on server`.

**Blocked by:** 03 — Password sign-in and sign-out.

**Status:** ready-for-agent

- [ ] The notes API supports list, get, create, update and delete, with JSON `snake_case` fields, millisecond timestamps, and the design's error format and status codes.
- [ ] Create ignores any client-supplied ID, assigns `C<ms>-<userID>` from `created_at`, bumps by one millisecond on collision, sets `modified_at` to now and `revision` to 1.
- [ ] Update is compare-and-swap on `revision`; a 409 returns the server note; a 404 never recreates the note; every query is owner-scoped.
- [ ] Note text respects the request-size limit; pushes are serialized per note.
- [ ] The client stores an online cache record with ID, text, timestamps, revision, base text, dirty flag, conflict flag, shared flag and share token.
- [ ] Promotion removes the `L…` key and index entry, adds the `C…` record and index entry, and keeps the editor open on the promoted note.
- [ ] The editor's `Save` is always local; `Save on server` appears only for Local notes when signed in; online notes push on `Save`.
- [ ] API errors are typed with status and code; tests cover ID format and collision, CAS success/409/404, owner scoping, and failed offline promotion.
- [ ] New UI strings are added to all three locales.

Notes: the base text doubles cached storage for online notes, which the design accepts. Ticket 09 adds multi-device pull and badges; this ticket makes a single online note work end to end.
