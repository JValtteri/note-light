import { describe, expect, test } from "@jest/globals";
import {
    addToNoteIndex,
    loadOnlineNote,
    msToSeconds,
    onlineRecordFromServer,
    onlineRecordToNoteResponse,
    parseNoteIndex,
    promoteLocalToOnlineRecord,
    readNoteIndex,
    removeFromNoteIndex,
    removeOnlineNote,
    saveOnlineNote,
    secondsToMs,
    serializeNoteIndex,
} from "./online";

function withMockStorage(run: (store: Map<string, string>) => void): void {
    const store = new Map<string, string>();
    const original = (globalThis as unknown as { localStorage?: unknown }).localStorage;
    (globalThis as unknown as { localStorage: unknown }).localStorage = {
        getItem: (key: string) => (store.has(key) ? store.get(key)! : null),
        setItem: (key: string, value: string) => { store.set(key, value); },
        removeItem: (key: string) => { store.delete(key); },
    };
    try {
        run(store);
    } finally {
        (globalThis as unknown as { localStorage?: unknown }).localStorage = original;
    }
}

describe("note-index helpers", () => {
    test("parse and serialize keep note-index convention", () => {
        expect(parseNoteIndex("")).toEqual([]);
        expect(parseNoteIndex(";L1;C2-x;")).toEqual(["L1", "C2-x"]);
        expect(serializeNoteIndex(["L1", "C2-x"])).toBe("L1;C2-x");
        expect(serializeNoteIndex([])).toBe("");
    });

    test("read/add/remove update mixed index", () => {
        withMockStorage((store) => {
            store.set("note-index", "L1;C2-u");
            expect(readNoteIndex()).toEqual(["L1", "C2-u"]);
            addToNoteIndex("L3");
            expect(readNoteIndex()).toEqual(["L1", "C2-u", "L3"]);
            removeFromNoteIndex("C2-u");
            expect(readNoteIndex()).toEqual(["L1", "L3"]);
        });
    });
});

describe("online cache records", () => {
    test("save/load/remove round trip", () => {
        withMockStorage(() => {
            const record = {
                id: "C100-u1",
                text: "hello",
                created_at: 100,
                modified_at: 200,
                revision: 2,
                base_text: "hello",
                dirty: false,
                conflict: false,
                shared: false,
                share_token: null,
            };
            saveOnlineNote(record);
            expect(loadOnlineNote("C100-u1")).toEqual(record);
            removeOnlineNote("C100-u1");
            expect(loadOnlineNote("C100-u1")).toBeNull();
        });
    });

    test("server note maps to clean cache record", () => {
        const record = onlineRecordFromServer({
            id: "C100-u1",
            text: "server",
            created_at: 100,
            modified_at: 200,
            revision: 3,
            shared: false,
            share_token: null,
        });
        expect(record).toEqual({
            id: "C100-u1",
            text: "server",
            created_at: 100,
            modified_at: 200,
            revision: 3,
            base_text: "server",
            dirty: false,
            conflict: false,
            shared: false,
            share_token: null,
            offline: false,
        });
    });

    test("promotion keeps local text and records server revision", () => {
        const record = promoteLocalToOnlineRecord({
            id: "C100-u1",
            text: "server",
            created_at: 100,
            modified_at: 200,
            revision: 1,
            shared: false,
            share_token: null,
        }, "local text");
        expect(record.base_text).toBe("server");
        expect(record.text).toBe("local text");
        expect(record.dirty).toBe(true);
        expect(record.revision).toBe(1);
    });

    test("maps to NoteResponse using seconds", () => {
        const response = onlineRecordToNoteResponse({
            id: "C1500-u1",
            text: "# Title\nBody",
            created_at: 1500,
            modified_at: 2500,
            revision: 1,
            base_text: "# Title\nBody",
            dirty: false,
            conflict: false,
            shared: false,
            share_token: null,
        });
        expect(response.ID).toBe("C1500-u1");
        expect(response.DtCreated).toBe(1.5);
        expect(response.DtModified).toBe(2.5);
        expect(response.Note).toBe("# Title\nBody");
        expect(response.Title).toBe("Title");
    });

    test("ms/seconds conversion is explicit", () => {
        expect(msToSeconds(1765791234567)).toBe(1765791234.567);
        expect(secondsToMs(1765791234.567)).toBe(1765791234567);
    });
});
