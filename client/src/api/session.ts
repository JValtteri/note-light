/*
 * Ticket 12: the session-loss safety net.
 *
 * A session loss must never destroy Local notes. The purge removes every
 * piece of online (C…) state — the cached records (which is also where the
 * cached share tokens live), their index entries and the pending-online-deletes
 * queue — while keeping every local (L…) record and index entry.
 */

import { clearOnlineCache, clearPendingOnlineDeletes } from "./local";
import { flushPendingOnlineDeletes, saveOnlineNoteToServer } from "./notes";
import { loadOnlineNote, readNoteIndex, readPendingOnlineDeletes } from "./online";

/**
 * Ticket 12: translation key stored in the one-shot `note-notice` slot when a
 * 401 reveals the session is gone (revoked, expired or deleted). Shown once,
 * then cleared.
 */
export const REVOKED_NOTICE_KEY = "session.revoked";

/**
 * Remove all stale online state after a session loss: every `C…` key and its
 * index entry (this also drops the cached share tokens, which only exist
 * inside online records) and the `pending-online-deletes` queue. Every `L…`
 * record and its index entry is kept — session loss must never destroy Local
 * notes.
 */
export function purgeSession(): void {
    clearOnlineCache();
    clearPendingOnlineDeletes();
}

/**
 * True when a cached Online note still holds unsynced local text or an online
 * delete is queued. This is what decides whether logout must warn the User
 * before purging.
 */
export function hasUnsyncedWork(): boolean {
    for (const id of readNoteIndex()) {
        if (!id.startsWith("C")) continue;
        const record = loadOnlineNote(id);
        if (record?.dirty) return true;
    }
    return readPendingOnlineDeletes().length > 0;
}

/**
 * Attempt to flush pending edits and pending deletes while the session is
 * still valid: push every dirty Online note to the server, then retry the
 * queued online deletes. Returns true when unsynced work remains afterwards
 * (e.g. the server is unreachable), so the caller can warn the User before
 * purging. Pushes and delete retries never throw; they fail soft.
 */
export async function flushPendingWork(): Promise<boolean> {
    for (const id of readNoteIndex()) {
        if (!id.startsWith("C")) continue;
        const record = loadOnlineNote(id);
        if (!record || !record.dirty) continue;
        await saveOnlineNoteToServer(id);
    }
    await flushPendingOnlineDeletes();
    return hasUnsyncedWork();
}
