import { getLocalStorage, setLocalStorage, clearLocalStorage } from "../utils/local_storage";
import type { NoteDTO } from "./client";
import type { NoteResponse } from "./api";
import { setTitle } from "../components/common/utils";

export interface OnlineCache {
    id: string;
    text: string;
    created_at: number; // unix ms
    modified_at: number; // unix ms
    revision: number;
    base_text: string;
    dirty: boolean;
    conflict: boolean;
    shared: boolean;
    share_token: string | null;
    offline?: boolean;
}

export type NoteBadge = "conflict" | "offline" | "pending" | "shared" | "online";

export function noteBadge(record: Pick<OnlineCache, "conflict" | "dirty" | "shared" | "offline">): NoteBadge {
    if (record.conflict) return "conflict";
    if (record.offline) return "offline";
    if (record.dirty) return "pending";
    if (record.shared) return "shared";
    return "online";
}

export const NOTE_INDEX_KEY = "note-index";
const PENDING_ONLINE_DELETES_KEY = "pending-online-deletes";
const NOTE_NOTICE_KEY = "note-notice";

/**
 * Ticket 11: translation key stored in the one-shot `note-notice` slot when a
 * dirty cached Online note is converted to a Local orphan after a remote delete.
 */
export const ORPHAN_NOTICE_KEY = "note.orphaned";

export function parseNoteIndex(raw: string): string[] {
    if (!raw) return [];
    return raw.split(";").filter((id) => id.length > 0);
}

export function serializeNoteIndex(ids: string[]): string {
    if (ids.length === 0) return "";
    return ids.join(";");
}

export function readNoteIndex(): string[] {
    return parseNoteIndex(getLocalStorage(NOTE_INDEX_KEY));
}

export function writeNoteIndex(ids: string[]): void {
    setLocalStorage(NOTE_INDEX_KEY, serializeNoteIndex(ids));
}

export function addToNoteIndex(id: string): void {
    const ids = readNoteIndex();
    if (!ids.includes(id)) {
        ids.push(id);
        writeNoteIndex(ids);
    }
}

export function removeFromNoteIndex(id: string): void {
    writeNoteIndex(readNoteIndex().filter((value) => value !== id));
}

export function onlineKey(id: string): string {
    return id;
}

export function loadOnlineNote(id: string): OnlineCache | null {
    const raw = getLocalStorage(onlineKey(id));
    if (!raw) return null;
    try {
        const parsed = JSON.parse(raw) as OnlineCache;
        if (!parsed || parsed.id !== id) return null;
        return parsed;
    } catch {
        return null;
    }
}

export function saveOnlineNote(record: OnlineCache): void {
    setLocalStorage(onlineKey(record.id), JSON.stringify(record));
}

export function removeOnlineNote(id: string): void {
    clearLocalStorage(onlineKey(id));
}

export function onlineRecordFromServer(note: NoteDTO, baseText?: string): OnlineCache {
    return {
        id: note.id,
        text: note.text,
        created_at: note.created_at,
        modified_at: note.modified_at,
        revision: note.revision,
        base_text: baseText ?? note.text,
        dirty: false,
        conflict: false,
        shared: note.shared,
        share_token: note.share_token ?? null,
        offline: false,
    };
}

export function onlineRecordToNoteResponse(record: OnlineCache): NoteResponse {
    return {
        ID: record.id,
        Title: setTitle(record.text),
        Note: record.text,
        DtCreated: msToSeconds(record.created_at),
        DtModified: msToSeconds(record.modified_at),
    };
}

export function msToSeconds(ms: number): number {
    return ms / 1000;
}

export function secondsToMs(seconds: number): number {
    return Math.round(seconds * 1000);
}

export function promoteLocalToOnlineRecord(
    server: NoteDTO,
    localText: string,
): OnlineCache {
    return {
        id: server.id,
        text: localText,
        created_at: server.created_at,
        modified_at: server.modified_at,
        revision: server.revision,
        base_text: server.text,
        dirty: localText !== server.text,
        conflict: false,
        shared: server.shared,
        share_token: server.share_token ?? null,
        offline: false,
    };
}

export function readPendingOnlineDeletes(): string[] {
    const raw = getLocalStorage(PENDING_ONLINE_DELETES_KEY);
    if (!raw) return [];
    try {
        const parsed = JSON.parse(raw);
        if (!Array.isArray(parsed)) return [];
        return parsed.filter((v): v is string => typeof v === "string");
    } catch {
        return [];
    }
}

export function writePendingOnlineDeletes(ids: string[]): void {
    if (ids.length === 0) {
        clearLocalStorage(PENDING_ONLINE_DELETES_KEY);
        return;
    }
    setLocalStorage(PENDING_ONLINE_DELETES_KEY, JSON.stringify(ids));
}

export function readNoteNotice(): string {
    return getLocalStorage(NOTE_NOTICE_KEY);
}

export function writeNoteNotice(value: string): void {
    setLocalStorage(NOTE_NOTICE_KEY, value);
}

export function clearNoteNotice(): void {
    clearLocalStorage(NOTE_NOTICE_KEY);
}
