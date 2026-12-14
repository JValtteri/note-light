# 11: Delete, Unlink and orphaned Online notes

**What to build:** A User can delete an Online note or keep it on this device only. Deleting confirms, removes the local record and calls the server; offline, the deletion is queued so the note does not come back. Unlink confirms, deletes the server copy, restores a Local note with the original `L<created>` ID and preserved text and timestamps, and kills any Share link. A remote delete is final: a clean cached copy disappears, while a dirty copy becomes a Local orphan with a one-shot notice. Pending deletes suppress the server note during reconciliation, and if the restored Local ID is occupied, the current timestamp is used.

**Blocked by:** 09 — Online note Sync across devices.

**Status:** ready-for-agent

- [ ] The detail view offers Delete and `Keep on this device only`, each with confirmation explaining the effect.
- [ ] Online delete removes the local record and calls the idempotent delete endpoint; offline it queues in `pending-online-deletes`.
- [ ] Reconciliation clears a pending delete and suppresses that server note from reappearing; unlinked notes keep their Local copy.
- [ ] Unlink deletes the server copy, restores `L<created>` with text and timestamps, updates the index, and the Share link dies server-side.
- [ ] A remote delete removes a clean cached note; a dirty cached note becomes a Local orphan with a one-shot `note-notice`, and a later update never re-creates it.
- [ ] If the restored `L<created>` ID is occupied, the current timestamp is used.
- [ ] The delete and unlink confirmations warn when a Share link will stay live until the operation reaches the server.
- [ ] Tests cover delete, offline queue and suppression, unlink, orphan conversion, ID collision, and 404 handling.
- [ ] New UI strings are added to all three locales.

Notes: the Share-link warning is conditional on the shared flag added in ticket 09; the full sharing UI arrives in tickets 13 and 14.
