# Sharing is a revocable capability URL on online notes

Status: accepted

Only a server-backed note can be shared. On a **Local note** the share tickbox only takes effect together with `Save on server`, which creates and shares the note in one step; a plain local save cannot share. Sharing creates a 256-bit random token and makes the note readable at `/s/<token>` by anyone who has the link, without an account. The public page shows the note text and last-modified time, never the owner, is marked `noindex`, sends no referrer, and is rate-limited.

The share tickbox lives in the editor, but it only takes effect on **Save**: un-ticking and saving deletes the token as soon as that save reaches the server, so the old URL dies; un-ticking without saving changes nothing. Sharing again mints a new token rather than resurrecting the old one. Edits to a **Shared note** are visible on the public page as soon as they are saved. Shares do not expire; revocation is explicit.

Share tokens are stored recoverably, unlike invite and reset tokens. The owner must be able to open any signed-in device and copy the link, and logout purges cached online notes. Hashing the share token would make the link show-once-per-device or require regeneration. A database leak that reveals share tokens already reveals the note text they point to, so hashing adds almost nothing there; invite and reset tokens are different because they grant account access.

## Considered options

- **Public gallery or discoverable shares** — rejected: sharing is a capability, not publication.
- **Hash share tokens like invite/reset tokens** — rejected: it breaks copying the link from a second device and after logout.
- **Expiring shares** — rejected for v1; an unguessable link with explicit revocation is enough.
- **Server-rendered public HTML** — rejected: the client already has the markdown renderer and styles; one renderer avoids drift.

## Consequences

- Anyone with the URL can read the note indefinitely until it is un-shared or deleted.
- A database dump exposes active share links, but it already exposes the notes themselves.
- The public view is a JavaScript-rendered SPA route, so link-preview bots see only the page title.
