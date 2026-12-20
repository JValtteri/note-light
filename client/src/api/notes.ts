import { ApiError, createNote, deleteNoteOnline, NoteConflictError, updateNote, type NoteDTO } from "./client";
import { rebaseWithFallback } from "../sync/rebase";
import {
    loadOnlineNote,
    promoteLocalToOnlineRecord,
    readPendingOnlineDeletes,
    removeOnlineNote,
    removeFromNoteIndex,
    saveOnlineNote,
    writePendingOnlineDeletes,
    type OnlineCache,
} from "./online";
import { restoreLocalNoteFromOnlineRecord } from "./local";

const pushLocks = new Map<string, Promise<void>>();

export type PromotionResult =
    | { ok: true; record: OnlineCache }
    | { ok: false; error: ApiError | Error };

export type SaveOnlineResult =
    | { ok: true; record: OnlineCache }
    | { ok: false; kind: "conflict"; server: NoteDTO }
    | { ok: false; kind: "offline" | "error"; error: ApiError | Error };

export type DeleteOnlineResult =
    | { ok: true; queued: boolean }
    | { ok: false; error: ApiError | Error };

export type UnlinkResult =
    | { ok: true; localId: string; queued: boolean }
    | { ok: false; error: ApiError | Error };

export function isConnectivityError(error: unknown): boolean {
    if (error instanceof ApiError) {
        return error.status === 0;
    }
    return error instanceof TypeError;
}

function toError(error: unknown): ApiError | Error {
    if (error instanceof Error) return error;
    return new Error(String(error));
}

export async function serializeNotePush<T>(id: string, op: () => Promise<T>): Promise<T> {
    const previous = pushLocks.get(id) ?? Promise.resolve();
    let release!: () => void;
    const current = new Promise<void>((resolve) => { release = resolve; });
    const queued = previous.then(() => current);
    pushLocks.set(id, queued);
    await previous.catch(() => undefined);
    try {
        return await op();
    } finally {
        release();
        if (pushLocks.get(id) === queued) {
            pushLocks.delete(id);
        }
    }
}

export async function promoteLocalNoteToServer(
    localId: string,
    localText: string,
    createdAtMs: number,
    share?: boolean,
): Promise<PromotionResult> {
    try {
        const server = await createNote(localText, createdAtMs, share);
        const record = promoteLocalToOnlineRecord(server, localText);
        return { ok: true, record };
    } catch (error) {
        return { ok: false, error: toError(error) };
    }
}

// Ticket 10: a 409 push race is reconciled with a word-level three-way rebase
// against the server version. Clean merges replace the local text and retry the
// push; the retry budget bounds a persistently moving server.
const MAX_REBASE_ATTEMPTS = 3;

export async function saveOnlineNoteToServer(id: string, share?: boolean): Promise<SaveOnlineResult> {
    return serializeNotePush(id, async () => {
        for (let attempt = 0; ; attempt++) {
            const record = loadOnlineNote(id);
            if (!record) {
                return { ok: false, kind: "error", error: new Error(`No online note: ${id}`) };
            }
            try {
                const server = await updateNote(id, record.text, record.revision, share);
                const next: OnlineCache = {
                    ...record,
                    text: server.text,
                    modified_at: server.modified_at,
                    revision: server.revision,
                    base_text: server.text,
                    dirty: false,
                    conflict: false,
                    shared: server.shared,
                    share_token: server.share_token ?? null,
                    offline: false,
                };
                saveOnlineNote(next);
                return { ok: true, record: next };
            } catch (error) {
                if (error instanceof NoteConflictError) {
                    // Word-level three-way rebase: base is what we last synced
                    // from the server, local is the cached text, server is the
                    // version the 409 carried.
                    const outcome = rebaseWithFallback(record.base_text, record.text, error.serverNote.text);
                    if (outcome.kind === "adopt-server") {
                        // Local text was unchanged from base: the server version wins.
                        const next: OnlineCache = {
                            ...record,
                            text: error.serverNote.text,
                            modified_at: error.serverNote.modified_at,
                            revision: error.serverNote.revision,
                            base_text: error.serverNote.text,
                            dirty: false,
                            conflict: false,
                            shared: error.serverNote.shared,
                            share_token: error.serverNote.share_token ?? null,
                            offline: false,
                        };
                        saveOnlineNote(next);
                        return { ok: true, record: next };
                    }
                    if (outcome.kind === "merged" && outcome.conflict) {
                        // Overlapping edits: keep the merged text with markers as
                        // ordinary editable text; the user resolves it, then saves.
                        const next: OnlineCache = {
                            ...record,
                            text: outcome.text,
                            modified_at: error.serverNote.modified_at,
                            revision: error.serverNote.revision,
                            base_text: error.serverNote.text,
                            dirty: true,
                            conflict: true,
                            shared: error.serverNote.shared,
                            share_token: error.serverNote.share_token ?? null,
                            offline: false,
                        };
                        saveOnlineNote(next);
                        return { ok: false, kind: "conflict", server: error.serverNote };
                    }
                    // push-local or clean merged: retry the push against the
                    // server revision carried by the 409.
                    saveOnlineNote({
                        ...record,
                        text: outcome.text,
                        revision: error.serverNote.revision,
                        base_text: error.serverNote.text,
                        dirty: true,
                        conflict: false,
                        offline: false,
                    });
                    if (attempt >= MAX_REBASE_ATTEMPTS) {
                        // Retry budget exhausted: leave the note dirty + offline.
                        const exhausted = loadOnlineNote(id);
                        if (exhausted) {
                            saveOnlineNote({ ...exhausted, dirty: true, offline: true });
                        }
                        return { ok: false, kind: "offline", error: error };
                    }
                    continue;
                }
                if (isConnectivityError(error)) {
                    const current = loadOnlineNote(id);
                    if (current) {
                        // Offline unshare: the link stays live until the save reaches
                        // the server, so keep the local record marked shared.
                        if (share === false) {
                            saveOnlineNote({ ...current, offline: true, shared: true });
                        } else {
                            saveOnlineNote({ ...current, offline: true });
                        }
                    }
                    return { ok: false, kind: "offline", error: toError(error) };
                }
                return { ok: false, kind: "error", error: toError(error) };
            }
        }
    });
}

export function queuePendingOnlineDelete(id: string): void {
    const pending = readPendingOnlineDeletes();
    if (!pending.includes(id)) {
        pending.push(id);
        writePendingOnlineDeletes(pending);
    }
}

export function dequeuePendingOnlineDelete(id: string): void {
    const pending = readPendingOnlineDeletes();
    if (!pending.includes(id)) return;
    writePendingOnlineDeletes(pending.filter((value) => value !== id));
}

/**
 * Ticket 11: delete an Online note. The local record and index entry go first
 * so the note leaves the list immediately; the id is queued in
 * `pending-online-deletes` and the idempotent DELETE endpoint is called. On
 * success (or a 404, meaning the server copy is already gone) the queue entry
 * is cleared; on any other failure the entry stays queued and reconciliation
 * suppresses the server note until the delete reaches the server.
 */
export async function deleteOnlineNote(id: string): Promise<DeleteOnlineResult> {
    if (!id.startsWith("C")) {
        return { ok: false, error: new Error(`Not an online note: ${id}`) };
    }
    removeOnlineNote(id);
    removeFromNoteIndex(id);
    queuePendingOnlineDelete(id);
    try {
        await deleteNoteOnline(id);
        dequeuePendingOnlineDelete(id);
        return { ok: true, queued: false };
    } catch (error) {
        if (error instanceof ApiError && error.status === 404) {
            // Idempotent delete: the server copy is already gone.
            dequeuePendingOnlineDelete(id);
            return { ok: true, queued: false };
        }
        // Offline or server failure: the queued delete is flushed on the next
        // successful pull, so the note does not come back.
        return { ok: true, queued: true };
    }
}

/**
 * Ticket 11: unlink an Online note — keep it on this device only. The server
 * copy is deleted (idempotently); the note is restored as a Local note with
 * the original `L<created>` id and preserved text and timestamps. When the
 * server delete cannot reach the server, the id is queued so the server copy
 * still dies on the next successful pull.
 */
export async function unlinkOnlineNote(id: string): Promise<UnlinkResult> {
    if (!id.startsWith("C")) {
        return { ok: false, error: new Error(`Not an online note: ${id}`) };
    }
    const record = loadOnlineNote(id);
    if (!record) {
        return { ok: false, error: new Error(`No online note: ${id}`) };
    }
    let queued = false;
    try {
        await deleteNoteOnline(id);
        dequeuePendingOnlineDelete(id);
    } catch (error) {
        if (!(error instanceof ApiError && error.status === 404)) {
            queuePendingOnlineDelete(id);
            queued = true;
        }
    }
    // The Local copy always survives an unlink, with original timestamps.
    const localId = restoreLocalNoteFromOnlineRecord(record);
    removeOnlineNote(id);
    removeFromNoteIndex(id);
    return { ok: true, localId, queued };
}

/**
 * Ticket 11: retry queued Online-note deletes (offline delete queue). Called
 * after a successful pull proves connectivity. Stops at the first connectivity
 * failure and keeps the remaining entries queued for the next trigger.
 */
export async function flushPendingOnlineDeletes(): Promise<void> {
    for (const id of readPendingOnlineDeletes()) {
        try {
            await deleteNoteOnline(id);
            dequeuePendingOnlineDelete(id);
        } catch (error) {
            if (error instanceof ApiError && error.status === 404) {
                dequeuePendingOnlineDelete(id);
                continue;
            }
            if (isConnectivityError(error)) {
                // Connectivity is down: keep the queue for the next trigger.
                return;
            }
            // Other server errors keep the entry queued; try the next one.
        }
    }
}
