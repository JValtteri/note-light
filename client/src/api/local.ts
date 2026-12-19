import { setTitle } from "../components/common/utils";
import { setLocalStorage, getLocalStorage, clearLocalStorage } from "../utils/local_storage";
import { base64, decode64, posixNow } from "../utils/utils";
import type { NoteListResponse, NoteResponse } from "./api";
import {
    loadOnlineNote,
    noteBadge,
    onlineRecordToNoteResponse,
    parseNoteIndex,
    removeFromNoteIndex,
    type NoteBadge,
    type OnlineCache,
} from "./online";

export type NoteListItem = NoteResponse & {
    badge?: NoteBadge;
};

export function saveLocalNote(text: string, createdDt: number): string {
    const id = `L${createdDt}`;
    setLocalStorage(id, `${createdDt};${posixNow()};${base64(text)}`);
    const noteIndex = getLocalStorage("note-index");
    const ids = parseNoteIndex(noteIndex);
    if (!ids.includes(id)) {
        ids.push(id);
        setLocalStorage(`note-index`, ids.join(";"));
    }
    return id;
}

export function editLocalNote(text: string, createdDt: number, id: string): void {
    setLocalStorage(id, `${createdDt};${posixNow()};${base64(text)}`);
}

export function loadNoteListItems(): NoteListItem[] {
    const rawIndex = getLocalStorage("note-index");
    if (rawIndex == "") return [];
    const index = parseNoteIndex(rawIndex);
    const notes: NoteListItem[] = [];
    for (const noteId of index) {
        if (!noteId) continue;
        try {
            const note = loadNoteListItemById(noteId);
            if (note) notes.push(note);
        } catch (error) {
            console.warn(`Failed to load note ${noteId}`, error);
        }
    }
    return notes;
}

export function loadLocalNotes(): NoteListResponse {
    return loadNoteListItems();
}

export function loadNoteById(id: string): NoteResponse {
    return loadNoteListItemById(id);
}

export function loadNoteListItemById(id: string): NoteListItem {
    if (id.startsWith("C")) {
        const record = loadOnlineNote(id);
        if (!record) {
            throw new Error(`No online note: ${id}`);
        }
        return {
            ...onlineRecordToNoteResponse(record),
            badge: noteBadge(record),
        };
    }
    return loadLocalNote(id);
}

export function loadLocalNote(id: string): NoteResponse {
    const rawNote = getLocalStorage(`${id}`);
    if (!rawNote) {
        throw new Error(`No local note: ${id}`);
    }

    const noteData = rawNote.split(";", 3);
    const created = Number(noteData[0]);
    const modified = Number(noteData[1]);
    const text = decode64(noteData[2]);

    return {
        ID:                 id.startsWith("L") ? id : `L${created}`,
        Title:              setTitle(text),
        Note:               text,
        DtCreated:          created,
        DtModified:         modified
    } as NoteResponse;
}

export function deleteLocalNote(id: string): void {
    clearLocalStorage(`${id}`);
    removeFromNoteIndex(id);
}

export function removeLocalRecord(id: string): void {
    clearLocalStorage(id);
    removeFromNoteIndex(id);
}

/**
 * Remove all cached online notes (C...) and their index entries. Keeps local
 * (L...) notes. Used when the signed-in User is no longer valid (self-deletion).
 */
export function clearOnlineCache(): void {
    const ids = parseNoteIndex(getLocalStorage("note-index"));
    const remaining: string[] = [];
    for (const id of ids) {
        if (id.startsWith("C")) {
            clearLocalStorage(id);
        } else if (id) {
            remaining.push(id);
        }
    }
    setLocalStorage("note-index", remaining.join(";"));
}

export function clearPendingOnlineDeletes(): void {
    clearLocalStorage("pending-online-deletes");
}

/** True when a local note (or its index entry) already uses the given id. */
export function localNoteIdOccupied(id: string): boolean {
    if (getLocalStorage(id) !== "") return true;
    return parseNoteIndex(getLocalStorage("note-index")).includes(id);
}

/**
 * Ticket 11: restore an Online note as a Local note, preserving text and
 * timestamps. The id is `L<created>` (created = created_at in seconds); when
 * that id is occupied the current timestamp is used instead. Adds the note to
 * the index and returns its Local id.
 */
export function restoreLocalNoteFromOnlineRecord(record: OnlineCache): string {
    const createdDt = record.created_at / 1000;
    const modifiedDt = record.modified_at / 1000;
    let id = `L${createdDt}`;
    if (localNoteIdOccupied(id)) {
        id = `L${posixNow()}`;
    }
    setLocalStorage(id, `${createdDt};${modifiedDt};${base64(record.text)}`);
    const ids = parseNoteIndex(getLocalStorage("note-index"));
    if (!ids.includes(id)) {
        ids.push(id);
        setLocalStorage("note-index", ids.join(";"));
    }
    return id;
}

