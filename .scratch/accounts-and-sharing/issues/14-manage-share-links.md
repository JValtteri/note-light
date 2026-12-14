# 14: Revoking and re-creating Share links

**What to build:** A User can manage the Share link on an existing Online note. The editor tickbox state is applied only when Save reaches the server: un-ticking deletes the token and kills the URL, re-ticking mints a new token while the old URL stays dead, and leaving it unchanged keeps the current token. Un-ticking without saving does nothing. Shared edits appear publicly after the save reaches the server. If unsharing or deleting offline, the UI warns that the link stays live until sync. The admin Shares tab lists note ID, owner Username and creation time only, and can revoke a share while leaving the note online.

**Blocked by:** 05 — Admin User directory, roles and deletion; 13 — Share link creation and public page.

**Status:** ready-for-agent

- [ ] Update accepts a tri-state share field: omitted means unchanged, true means create the token if missing and return a new one, false means delete the token.
- [ ] Un-ticking without saving changes nothing; un-ticking and saving kills the URL as soon as the save reaches the server.
- [ ] Re-sharing mints a new token; the previous URL stays dead.
- [ ] Offline unshare or delete shows a warning and leaves the local record marked shared until sync.
- [ ] Edits to a Shared note appear on the public page after the save reaches the server.
- [ ] The admin Shares tab shows only note ID, owner Username and creation time, never the token or text; revoking deletes the share row and leaves the note online.
- [ ] Tests cover tri-state behavior, re-share token lifecycle, revocation, admin metadata, and the offline warning path.
- [ ] New UI strings are added to all three locales.

Notes: deleting a shared note offline is handled by the note lifecycle in ticket 11; this ticket adds the sharing-specific warning and revocation behavior.
