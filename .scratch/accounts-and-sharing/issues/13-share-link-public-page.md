# 13: Share link creation and public page

**What to build:** A User can share a note through an unguessable capability URL. On a Local note, ticking Share makes the primary action `Save on server`, which creates the Online note and its Share link in one request; a plain local Save cannot share. The owner can copy the link. Opening `/s/<token>` renders the note read-only with the existing markdown renderer and shows only the text and last-modified time. Invalid, revoked and deleted tokens show a branded not-found page. The public endpoint ignores cookies, is rate-limited per IP, and responses are marked `noindex`, `no-referrer` and `no-store`. The public page has no app chrome, owner, note ID or creation date. Add the `Shared` badge.

**Blocked by:** 09 — Online note Sync across devices.

**Status:** ready-for-agent

- [ ] Share tokens are 256-bit, stored raw so the owner can copy the link from any device, and there is at most one per note.
- [ ] Creating an Online note with the share flag returns the token; list and get return `shared` and `share_token` to the owner only.
- [ ] The public endpoint returns only text and modified time, or 404; it ignores cookies and is rate-limited per IP.
- [ ] `/s/<token>` is served as an SPA route with the read-only renderer, the derived note title, and a branded not-found page.
- [ ] Public responses carry `X-Robots-Tag: noindex, nofollow`, `Referrer-Policy: no-referrer` and `Cache-Control: no-store`; the public fetch uses `credentials: omit`.
- [ ] The share tickbox is visible on Local notes; ticking it changes the primary action to `Save on server`; a plain Save stays local.
- [ ] The `Shared` badge appears with the agreed precedence.
- [ ] Tests cover token creation, the public response leaking no identity, 404 for invalid/revoked/deleted tokens, headers, and rate limiting.
- [ ] New UI strings are added to all three locales.

Notes: this ticket creates shares during promotion. Toggling sharing on an existing Online note, revocation, re-sharing and admin moderation are ticket 14.
