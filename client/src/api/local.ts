import { setTitle } from "../components/common/utils";
import { setLocalStorage, getLocalStorage, clearLocalStorage } from "../utils/local_storage";
import { base64, decode64, posixNow } from "../utils/utils";
import type { NoteListResponse, NoteResponse } from "./api";
import { loadOnlineNote, onlineRecordToNoteResponse, parseNoteIndex, removeFromNoteIndex } from "./online";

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

export function loadLocalNotes(): NoteListResponse {
    const rawIndex = getLocalStorage("note-index");
    if (rawIndex == "") return [];
    const index = parseNoteIndex(rawIndex);
    const notes: NoteListResponse = [];
    for (const noteId of index) {
        if (!noteId) continue;
        try {
            const note = loadNoteById(noteId);
            if (note) notes.push(note);
        } catch (error) {
            console.warn(`Failed to load note ${noteId}`, error);
        }
    }
    return notes;
}

export function loadNoteById(id: string): NoteResponse {
    if (id.startsWith("C")) {
        const record = loadOnlineNote(id);
        if (!record) {
            throw new Error(`No online note: ${id}`);
        }
        return onlineRecordToNoteResponse(record);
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
