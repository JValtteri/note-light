import { ApiError, getNote, listNotes, type NoteDTO } from "./client";
import { isConnectivityError } from "./notes";
import { rebaseWithFallback } from "../sync/rebase";
import {
    addToNoteIndex,
    loadOnlineNote,
    onlineRecordFromServer,
    readNoteIndex,
    readPendingOnlineDeletes,
    removeFromNoteIndex,
    removeOnlineNote,
    saveOnlineNote,
    writePendingOnlineDeletes,
    type OnlineCache,
} from "./online";

export type PullResult = {
    changed: boolean;
};

function pendingDeleteSet(): Set<string> {
    return new Set(readPendingOnlineDeletes());
}

function clearPendingDelete(id: string): void {
    const pending = readPendingOnlineDeletes();
    if (!pending.includes(id)) return;
    writePendingOnlineDeletes(pending.filter((value) => value !== id));
}

function upsertCleanRecord(remote: NoteDTO): boolean {
    const existing = loadOnlineNote(remote.id);
    if (!existing) {
        saveOnlineNote(onlineRecordFromServer(remote));
        addToNoteIndex(remote.id);
        return true;
    }
    if (existing.dirty) {
        // Ticket 10: rebase the local text onto the server version with a
        // word-level three-way merge instead of dropping one side. The merged
        // (or marker-conflicted) text stays dirty so the next save pushes it;
        // apply server metadata and clear offline on contact.
        const outcome = rebaseWithFallback(existing.base_text, existing.text, remote.text);
        const next: OnlineCache = {
            ...existing,
            text: outcome.text,
            created_at: remote.created_at,
            modified_at: remote.modified_at,
            revision: remote.revision,
            base_text: remote.text,
            dirty: outcome.kind !== "adopt-server",
            conflict: outcome.kind === "merged" && outcome.conflict,
            shared: remote.shared,
            share_token: remote.share_token ?? null,
            offline: false,
        };
        const same =
            existing.text === next.text &&
            existing.revision === next.revision &&
            existing.dirty === next.dirty &&
            existing.conflict === next.conflict &&
            existing.base_text === next.base_text &&
            existing.shared === next.shared &&
            (existing.share_token ?? null) === (next.share_token ?? null) &&
            existing.offline === false;
        if (same) return false;
        saveOnlineNote(next);
        addToNoteIndex(remote.id);
        return true;
    }
    const same =
        existing.revision === remote.revision &&
        existing.text === remote.text &&
        existing.modified_at === remote.modified_at &&
        existing.shared === remote.shared &&
        (existing.share_token ?? null) === (remote.share_token ?? null) &&
        existing.base_text === remote.text &&
        existing.conflict === false &&
        existing.dirty === false &&
        existing.offline !== true;
    if (same) return false;
    saveOnlineNote({
        ...existing,
        text: remote.text,
        created_at: remote.created_at,
        modified_at: remote.modified_at,
        revision: remote.revision,
        base_text: remote.text,
        dirty: false,
        conflict: false,
        shared: remote.shared,
        share_token: remote.share_token ?? null,
        offline: false,
    });
    addToNoteIndex(remote.id);
    return true;
}

export function reconcilePulledNotes(remoteNotes: NoteDTO[]): PullResult {
    const pending = pendingDeleteSet();
    const remoteIDs = new Set<string>();
    let changed = false;

    for (const remote of remoteNotes) {
        remoteIDs.add(remote.id);
        if (pending.has(remote.id)) {
            // Ticket 11 owns delete queue behavior; suppress resurrection.
            continue;
        }
        if (upsertCleanRecord(remote)) changed = true;
    }

    const index = readNoteIndex();
    for (const id of index) {
        if (!id.startsWith("C")) continue;
        if (remoteIDs.has(id)) continue;
        const local = loadOnlineNote(id);
        if (pending.has(id)) {
            // Ticket 11 owns pending delete completion semantics.
            if (!local || !local.dirty) {
                removeOnlineNote(id);
                removeFromNoteIndex(id);
                clearPendingDelete(id);
                changed = true;
            }
            continue;
        }
        if (!local) {
            // Broken index entry; remove it.
            removeFromNoteIndex(id);
            changed = true;
            continue;
        }
        if (local.dirty) {
            // Ticket 11 owns orphan conversion for dirty notes deleted remotely.
            // Keep dirty local text.
            continue;
        }
        removeOnlineNote(id);
        removeFromNoteIndex(id);
        changed = true;
    }

    return { changed };
}

export async function pullNotesFromServer(): Promise<PullResult> {
    const remote = await listNotes();
    return reconcilePulledNotes(remote);
}

export function reconcileFetchedNote(remote: NoteDTO): PullResult {
    if (pendingDeleteSet().has(remote.id)) {
        return { changed: false };
    }
    return { changed: upsertCleanRecord(remote) };
}

export type OpenNoteResult =
    | { status: "ok"; changed: boolean }
    | { status: "not-found-clean"; changed: boolean }
    | { status: "not-found-dirty"; changed: boolean }
    | { status: "offline" }
    | { status: "error"; error: unknown };

export async function refreshOpenedNote(id: string): Promise<OpenNoteResult> {
    if (!id.startsWith("C")) return { status: "ok", changed: false };
    try {
        const remote = await getNote(id);
        const result = reconcileFetchedNote(remote);
        return { status: "ok", changed: result.changed };
    } catch (error) {
        if (error instanceof ApiError && error.status === 404) {
            const local = loadOnlineNote(id);
            if (!local) {
                removeFromNoteIndex(id);
                return { status: "not-found-clean", changed: true };
            }
            if (local.dirty) {
                // Ticket 11 owns orphan conversion. Keep dirty local text.
                return { status: "not-found-dirty", changed: false };
            }
            removeOnlineNote(id);
            removeFromNoteIndex(id);
            return { status: "not-found-clean", changed: true };
        }
        if (isConnectivityError(error)) {
            return { status: "offline" };
        }
        return { status: "error", error };
    }
}

export async function syncOnStartupIfLoggedIn(isLoggedIn: boolean): Promise<void> {
    if (!isLoggedIn) return;
    try {
        await pullNotesFromServer();
    } catch (error) {
        console.warn("note sync failed", error);
    }
}

// Kept for explicit calls where caller wants to ignore errors.
export async function safePullNotes(): Promise<PullResult | null> {
    try {
        return await pullNotesFromServer();
    } catch (error) {
        console.warn("note sync failed", error);
        return null;
    }
}
