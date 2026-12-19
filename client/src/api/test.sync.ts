/** @jest-environment jsdom */
import { afterEach, describe, expect, jest, test } from '@jest/globals';
// Polyfill for jsdom test env where TextDecoder/Response may be missing.
declare const require: (id: string) => any; // eslint-disable-line @typescript-eslint/no-explicit-any
const nodeUtil = require("util");
const g = globalThis as any; // eslint-disable-line @typescript-eslint/no-explicit-any
if (!g.TextDecoder) g.TextDecoder = nodeUtil.TextDecoder;
if (!g.TextEncoder) g.TextEncoder = nodeUtil.TextEncoder;
if (!g.Response) {
    g.Response = class Response {
        status: number;
        ok: boolean;
        headers: { get: (k: string) => string | null };
        private _body: string;
        constructor(body: unknown, init: { status?: number; headers?: Record<string, string> } = {}) {
            this.status = init.status ?? 200;
            this.ok = this.status >= 200 && this.status < 300;
            const h = init.headers ?? {};
            this.headers = { get: (k: string) => h[k] ?? h[k.toLowerCase()] ?? null };
            this._body = typeof body === "string" ? body : body == null ? "" : JSON.stringify(body);
        }
        async json() { return JSON.parse(this._body); }
    };
}

import type { NoteDTO } from './client';
import { loadNoteById, loadNoteListItems } from './local';
import {
    addToNoteIndex,
    loadOnlineNote,
    noteBadge,
    onlineRecordFromServer,
    readNoteIndex,
    readNoteNotice,
    readPendingOnlineDeletes,
    saveOnlineNote,
    writePendingOnlineDeletes,
    type OnlineCache,
} from './online';
import { reconcileFetchedNote, reconcilePulledNotes, refreshOpenedNote, safePullNotes } from './sync';

const originalFetch = globalThis.fetch;

afterEach(() => {
    globalThis.fetch = originalFetch;
    localStorage.clear();
});

function remote(overrides: Partial<NoteDTO> = {}): NoteDTO {
    return {
        id: "C100-u1",
        text: "server text",
        created_at: 100,
        modified_at: 200,
        revision: 1,
        shared: false,
        share_token: null,
        ...overrides,
    };
}

function dirtyRecord(overrides: Partial<OnlineCache> = {}): OnlineCache {
    return {
        id: "C100-u1",
        text: "local edit",
        created_at: 100,
        modified_at: 150,
        revision: 1,
        base_text: "server text",
        dirty: true,
        conflict: false,
        shared: false,
        share_token: null,
        offline: false,
        ...overrides,
    };
}

describe("reconcilePulledNotes", () => {
    test("adds clean remote records and index entries", () => {
        const result = reconcilePulledNotes([remote({ id: "C1-u", text: "A" }), remote({ id: "C2-u", text: "B", created_at: 2, modified_at: 3 })]);

        expect(result.changed).toBe(true);
        expect(readNoteIndex().sort()).toEqual(["C1-u", "C2-u"]);
        expect(loadOnlineNote("C1-u")?.text).toBe("A");
        expect(loadOnlineNote("C2-u")?.dirty).toBe(false);
    });

    test("updates clean records when revision advances", () => {
        saveOnlineNote(onlineRecordFromServer(remote({ text: "old", revision: 1, modified_at: 200 })));
        addToNoteIndex("C100-u1");

        const result = reconcilePulledNotes([remote({ text: "new", revision: 2, modified_at: 300 })]);

        expect(result.changed).toBe(true);
        const record = loadOnlineNote("C100-u1");
        expect(record?.text).toBe("new");
        expect(record?.base_text).toBe("new");
        expect(record?.revision).toBe(2);
        expect(record?.dirty).toBe(false);
    });

    test("rebases dirty records on pull instead of overwriting them (ticket 10)", () => {
        const local = dirtyRecord({ text: "my offline edit", revision: 1, offline: false });
        saveOnlineNote(local);
        addToNoteIndex(local.id);

        const result = reconcilePulledNotes([remote({ text: "server changed", revision: 2, modified_at: 999 })]);

        expect(result.changed).toBe(true);
        const record = loadOnlineNote("C100-u1");
        // Overlapping edits surface as conflict markers in the note text.
        expect(record?.text).toContain("<<<<<<< local");
        expect(record?.text).toContain("my offline edit");
        expect(record?.text).toContain("server changed");
        expect(record?.text).toContain(">>>>>>> server");
        expect(record?.dirty).toBe(true);
        expect(record?.conflict).toBe(true);
        expect(record?.base_text).toBe("server changed");
        expect(record?.revision).toBe(2);
        expect(record?.offline).toBe(false);
    });

    test("clean-merges disjoint dirty edits on pull and keeps the note pending", () => {
        // Local edits the first word; the server edits the middle word.
        const local = dirtyRecord({ text: "ALPHA beta gamma", base_text: "alpha beta gamma", revision: 1 });
        saveOnlineNote(local);
        addToNoteIndex(local.id);

        const result = reconcilePulledNotes([remote({ text: "alpha BETA gamma", revision: 2, modified_at: 999 })]);

        expect(result.changed).toBe(true);
        const record = loadOnlineNote("C100-u1");
        expect(record?.text).toBe("ALPHA BETA gamma");
        expect(record?.dirty).toBe(true);
        expect(record?.conflict).toBe(false);
        expect(record?.base_text).toBe("alpha BETA gamma");
        expect(record?.revision).toBe(2);
    });

    test("removes clean cached records absent remotely", () => {
        saveOnlineNote(onlineRecordFromServer(remote({ id: "Cgone-u" })));
        addToNoteIndex("Cgone-u");
        saveOnlineNote(onlineRecordFromServer(remote({ id: "Ckeep-u" })));
        addToNoteIndex("Ckeep-u");

        const result = reconcilePulledNotes([remote({ id: "Ckeep-u" })]);

        expect(result.changed).toBe(true);
        expect(loadOnlineNote("Cgone-u")).toBeNull();
        expect(readNoteIndex()).toEqual(["Ckeep-u"]);
    });

    test("converts a dirty cached record absent remotely into a Local orphan (ticket 11)", () => {
        saveOnlineNote(dirtyRecord({ id: "Cdirty-u", created_at: 100000, modified_at: 200000, text: "unsent edit" }));
        addToNoteIndex("Cdirty-u");

        const result = reconcilePulledNotes([]);

        expect(result.changed).toBe(true);
        expect(loadOnlineNote("Cdirty-u")).toBeNull();
        expect(readNoteIndex()).toEqual(["L100"]);
        const orphan = loadNoteById("L100");
        expect(orphan.Note).toBe("unsent edit");
        expect(orphan.DtCreated).toBe(100);
        expect(orphan.DtModified).toBe(200);
        expect(readNoteNotice()).toBe("note.orphaned");

        // A later update never re-creates the online record.
        reconcilePulledNotes([]);
        expect(loadOnlineNote("Cdirty-u")).toBeNull();
        expect(readNoteIndex()).toEqual(["L100"]);
    });

    test("round-trips shared/share_token fields through reconciliation", () => {
        reconcilePulledNotes([remote({ shared: true, share_token: "tok-123" })]);
        expect(loadOnlineNote("C100-u1")?.shared).toBe(true);
        expect(loadOnlineNote("C100-u1")?.share_token).toBe("tok-123");

        reconcilePulledNotes([remote({ shared: false, share_token: null, revision: 2, modified_at: 300 })]);
        expect(loadOnlineNote("C100-u1")?.shared).toBe(false);
        expect(loadOnlineNote("C100-u1")?.share_token).toBeNull();
    });
});

describe("pending online deletes (ticket 11)", () => {
    test("suppresses a pending delete while the server still lists the note", () => {
        writePendingOnlineDeletes(["C100-u1"]);
        // A stale local copy must not survive reconciliation either.
        saveOnlineNote(onlineRecordFromServer(remote({ id: "C100-u1" })));
        addToNoteIndex("C100-u1");

        const result = reconcilePulledNotes([remote({ id: "C100-u1", text: "server text" })]);

        expect(result.changed).toBe(true);
        expect(loadOnlineNote("C100-u1")).toBeNull();
        expect(readNoteIndex()).toEqual([]);
        // The queue entry survives until the delete reaches the server.
        expect(readPendingOnlineDeletes()).toEqual(["C100-u1"]);
    });

    test("completes a pending delete whose note is absent remotely", () => {
        saveOnlineNote(onlineRecordFromServer(remote({ id: "C100-u1" })));
        addToNoteIndex("C100-u1");
        writePendingOnlineDeletes(["C100-u1"]);

        const result = reconcilePulledNotes([]);

        expect(result.changed).toBe(true);
        expect(loadOnlineNote("C100-u1")).toBeNull();
        expect(readNoteIndex()).toEqual([]);
        expect(readPendingOnlineDeletes()).toEqual([]);
    });

    test("a pending dirty record absent remotely is deleted, not orphaned", () => {
        // The delete intent is explicit: the queued delete wins over orphaning.
        saveOnlineNote(dirtyRecord({ id: "C100-u1" }));
        addToNoteIndex("C100-u1");
        writePendingOnlineDeletes(["C100-u1"]);

        const result = reconcilePulledNotes([]);

        expect(result.changed).toBe(true);
        expect(loadOnlineNote("C100-u1")).toBeNull();
        expect(readNoteIndex()).toEqual([]);
        expect(readPendingOnlineDeletes()).toEqual([]);
        expect(readNoteNotice()).toBe("");
    });
});

describe("refreshOpenedNote", () => {
    test("fetches note and applies reconciliation for clean record", async () => {
        saveOnlineNote(onlineRecordFromServer(remote({ revision: 1, text: "old" })));
        addToNoteIndex("C100-u1");
        globalThis.fetch = jest.fn(async () => new Response(JSON.stringify(remote({ revision: 2, text: "fresh", modified_at: 300 })), {
            status: 200,
            headers: { "Content-Type": "application/json" },
        })) as unknown as typeof fetch;

        const result = await refreshOpenedNote("C100-u1");

        expect(result.status).toBe("ok");
        expect(loadOnlineNote("C100-u1")?.text).toBe("fresh");
        expect(globalThis.fetch).toHaveBeenCalledWith("/api/notes/C100-u1", expect.objectContaining({ method: "GET" }));
    });

    test("reconcileFetchedNote upserts a fetched remote note", () => {
        const result = reconcileFetchedNote(remote({ id: "C55-u", text: "hi" }));
        expect(result.changed).toBe(true);
        expect(loadOnlineNote("C55-u")?.shared).toBe(false);
    });

    test("404 removes a clean cached note", async () => {
        saveOnlineNote(onlineRecordFromServer(remote()));
        addToNoteIndex("C100-u1");
        globalThis.fetch = jest.fn(async () => new Response(JSON.stringify({ error: "not_found", message: "x" }), {
            status: 404,
            headers: { "Content-Type": "application/json" },
        })) as unknown as typeof fetch;

        const result = await refreshOpenedNote("C100-u1");

        expect(result.status).toBe("not-found-clean");
        expect(loadOnlineNote("C100-u1")).toBeNull();
        expect(readNoteIndex()).toEqual([]);
    });

    test("404 on a dirty cached note converts it to a Local orphan (ticket 11)", async () => {
        saveOnlineNote(dirtyRecord({ created_at: 100000, modified_at: 200000 }));
        addToNoteIndex("C100-u1");
        globalThis.fetch = jest.fn(async () => new Response(JSON.stringify({ error: "not_found", message: "x" }), {
            status: 404,
            headers: { "Content-Type": "application/json" },
        })) as unknown as typeof fetch;

        const result = await refreshOpenedNote("C100-u1");

        expect(result.status).toBe("orphaned");
        expect(result.status === "orphaned" && result.localId).toBe("L100");
        expect(loadOnlineNote("C100-u1")).toBeNull();
        expect(readNoteIndex()).toEqual(["L100"]);
        expect(loadNoteById("L100").Note).toBe("local edit");
        expect(readNoteNotice()).toBe("note.orphaned");
    });

    test("connectivity failure is reported as offline without mutating record", async () => {
        saveOnlineNote(onlineRecordFromServer(remote()));
        addToNoteIndex("C100-u1");
        globalThis.fetch = jest.fn(async () => { throw new TypeError("network down"); }) as unknown as typeof fetch;

        const result = await refreshOpenedNote("C100-u1");

        expect(result.status).toBe("offline");
        expect(loadOnlineNote("C100-u1")?.text).toBe("server text");
    });

    test("does not fetch local notes", async () => {
        globalThis.fetch = jest.fn() as unknown as typeof fetch;
        const result = await refreshOpenedNote("L123");
        expect(result.status).toBe("ok");
        expect(globalThis.fetch).not.toHaveBeenCalled();
    });
});

describe("safePullNotes", () => {
    test("pulls list endpoint and reconciles", async () => {
        globalThis.fetch = jest.fn(async () => new Response(JSON.stringify([remote({ id: "C9-u", text: "pulled" })]), {
            status: 200,
            headers: { "Content-Type": "application/json" },
        })) as unknown as typeof fetch;

        const result = await safePullNotes();

        expect(result?.changed).toBe(true);
        expect(loadOnlineNote("C9-u")?.text).toBe("pulled");
        expect(globalThis.fetch).toHaveBeenCalledWith("/api/notes", expect.objectContaining({ method: "GET" }));
    });
});

describe("unified ordering / badge mapping seam", () => {
    test("list mixes L and C notes and badge precedence favors conflict/offline/pending", () => {
        localStorage.setItem("note-index", "L1;C1;C2;C3");
        localStorage.setItem("L1", "1;5;bG9jYWw=");

        saveOnlineNote({ ...onlineRecordFromServer(remote({ id: "C1", text: "one", modified_at: 1000 })), conflict: true, dirty: true, shared: true });
        saveOnlineNote({ ...onlineRecordFromServer(remote({ id: "C2", text: "two", modified_at: 2000 })), dirty: true, offline: true });
        saveOnlineNote({ ...onlineRecordFromServer(remote({ id: "C3", text: "three", modified_at: 3000 })), shared: true, share_token: "tok" });

        const items = loadNoteListItems();
        expect(items.map((n) => n.ID).sort()).toEqual(["C1", "C2", "C3", "L1"]);
        expect(items.find((n) => n.ID === "C1")?.badge).toBe("conflict");
        expect(items.find((n) => n.ID === "C2")?.badge).toBe("offline");
        expect(items.find((n) => n.ID === "C3")?.badge).toBe("shared");
        expect(items.find((n) => n.ID === "L1")?.badge).toBeUndefined();
    });
});

describe("noteBadge precedence", () => {
    test("conflict > offline > pending > shared > online", () => {
        expect(noteBadge({ conflict: true, offline: true, dirty: true, shared: true })).toBe("conflict");
        expect(noteBadge({ conflict: false, offline: true, dirty: true, shared: true })).toBe("offline");
        expect(noteBadge({ conflict: false, offline: false, dirty: true, shared: true })).toBe("pending");
        expect(noteBadge({ conflict: false, offline: false, dirty: false, shared: true })).toBe("shared");
        expect(noteBadge({ conflict: false, offline: false, dirty: false, shared: false })).toBe("online");
    });
});
