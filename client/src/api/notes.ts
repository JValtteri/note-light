import { ApiError, createNote, NoteConflictError, updateNote, type NoteDTO } from "./client";
import { rebaseWithFallback } from "../sync/rebase";
import {
    loadOnlineNote,
    promoteLocalToOnlineRecord,
    saveOnlineNote,
    type OnlineCache,
} from "./online";

const pushLocks = new Map<string, Promise<void>>();

export type PromotionResult =
    | { ok: true; record: OnlineCache }
    | { ok: false; error: ApiError | Error };

export type SaveOnlineResult =
    | { ok: true; record: OnlineCache }
    | { ok: false; kind: "conflict"; server: NoteDTO }
    | { ok: false; kind: "offline" | "error"; error: ApiError | Error };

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
): Promise<PromotionResult> {
    try {
        const server = await createNote(localText, createdAtMs);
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

export async function saveOnlineNoteToServer(id: string): Promise<SaveOnlineResult> {
    return serializeNotePush(id, async () => {
        for (let attempt = 0; ; attempt++) {
            const record = loadOnlineNote(id);
            if (!record) {
                return { ok: false, kind: "error", error: new Error(`No online note: ${id}`) };
            }
            try {
                const server = await updateNote(id, record.text, record.revision);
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
                        saveOnlineNote({ ...current, offline: true });
                    }
                    return { ok: false, kind: "offline", error: toError(error) };
                }
                return { ok: false, kind: "error", error: toError(error) };
            }
        }
    });
}
