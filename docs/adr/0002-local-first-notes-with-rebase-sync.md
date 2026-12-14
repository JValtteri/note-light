# Local-first notes with explicit promotion and rebase sync

Status: accepted

Every note starts as a **Local note** stored only in the browser. A signed-in **User** may promote it once with **Save on server**; the server assigns an online ID and from then on every save writes the local copy and pushes to the server. Promotion is never automatic: logging in does not upload existing local notes, and a signed-out user sees no `Save on server` action.

Concurrent edits to an **Online note** are reconciled with a word-level three-way rebase. The client stores the last synced text and revision; on a failed optimistic-concurrency check it merges local changes onto the server version. Non-overlapping changes merge and push automatically; overlapping changes stop as a **Conflict**, leaving local markers that the user resolves and saves. There is no conflict-copy feature and no merge screen.

Create and update are separate server operations. An update of a note that no longer exists returns "not found" and never recreates it; a dirty cached copy becomes a **Local note** again. This asymmetry makes deletion final and removes the need for server-side tombstones: clients reconcile deletions by diffing the server's note list against their cached online notes.

Sync is event-driven — app start, window focus, reconnect, after save, and on opening a note — with no polling and no websockets.

## Considered options

- **Auto-upload every note while signed in** — rejected: it makes "local by default" meaningless and silently moves private notes to the server.
- **Copy on upload** — rejected: duplicates drift apart.
- **Last-write-wins** — rejected: it can silently destroy user-authored text.
- **CRDT or operational transform** — rejected as disproportionate for plain-text notes.
- **Polling or websockets** — rejected: a note app does not need second-level convergence, and both add always-on traffic.

## Consequences

- Clients must persist the last synced text and revision per online note, roughly doubling cached text storage for dirty notes.
- Promotion requires connectivity because the server owns online IDs.
- Conflict resolution happens inside the note text with visible markers rather than in a separate UI.
- A long-offline device converges only when one of the sync triggers fires.
