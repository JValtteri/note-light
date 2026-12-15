import { ApiError, createNote, NoteConflictError, updateNote, type NoteDTO } from "./client";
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

export async function saveOnlineNoteToServer(id: string): Promise<SaveOnlineResult> {
    return serializeNotePush(id, async () => {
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
                // Ticket 10 owns rebase/conflict UI. Keep dirty; caller marks state.
                return { ok: false, kind: "conflict", server: error.serverNote };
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
    });
}
