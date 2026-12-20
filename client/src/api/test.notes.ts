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
import {
    addToNoteIndex,
    loadOnlineNote,
    readNoteIndex,
    readPendingOnlineDeletes,
    saveOnlineNote,
    writePendingOnlineDeletes,
    type OnlineCache,
} from './online';
import { loadNoteById } from './local';
import { deleteOnlineNote, flushPendingOnlineDeletes, promoteLocalNoteToServer, saveOnlineNoteToServer, unlinkOnlineNote } from './notes';

const originalFetch = globalThis.fetch;

afterEach(() => {
    globalThis.fetch = originalFetch;
    localStorage.clear();
    jest.restoreAllMocks();
    jest.useRealTimers();
});

function serverNote(overrides: Partial<NoteDTO> = {}): NoteDTO {
    return {
        id: "C100-u1",
        text: "server text",
        created_at: 100,
        modified_at: 200,
        revision: 2,
        shared: false,
        share_token: null,
        ...overrides,
    };
}

function seedRecord(overrides: Partial<OnlineCache> = {}): OnlineCache {
    const record: OnlineCache = {
        id: "C100-u1",
        text: "local text",
        created_at: 100,
        modified_at: 150,
        revision: 1,
        base_text: "base text",
        dirty: true,
        conflict: false,
        shared: false,
        share_token: null,
        offline: false,
        ...overrides,
    };
    saveOnlineNote(record);
    return record;
}

function conflictResponse(note: NoteDTO): Response {
    return new Response(JSON.stringify(note), { status: 409, headers: { "Content-Type": "application/json" } });
}

function okResponse(note: NoteDTO): Response {
    return new Response(JSON.stringify(note), { status: 200, headers: { "Content-Type": "application/json" } });
}

function noContentResponse(): Response {
    return new Response(null, { status: 204 });
}



function notFoundResponse(): Response {
    return new Response(JSON.stringify({ error: "not_found", message: "Note not found." }), {
        status: 404,
        headers: { "Content-Type": "application/json" },
    });
}

function queueFetch(responses: Response[]): jest.Mock {
    const mock = jest.fn(async () => {
        const next = responses.shift();
        if (!next) throw new Error("unexpected extra fetch call");
        return next;
    });
    globalThis.fetch = mock as unknown as typeof fetch;
    return mock;
}

describe("saveOnlineNoteToServer rebase on 409", () => {
    test("sends tri-state share field only when provided", async () => {
        seedRecord({ text: "hello", base_text: "hello", revision: 1, dirty: true });
        const mock = queueFetch([
            okResponse(serverNote({ text: "hello", revision: 2, shared: true, share_token: "tok" })),
            okResponse(serverNote({ text: "hello", revision: 3, shared: false, share_token: null })),
        ]);

        await saveOnlineNoteToServer("C100-u1", true);
        await (async () => {
            // seed again for second call
            const r = loadOnlineNote("C100-u1");
            if (r) saveOnlineNote({ ...r, dirty: true, text: "hello2", base_text: "hello" });
        })();
        await saveOnlineNoteToServer("C100-u1", false);

        const firstBody = JSON.parse((mock.mock.calls[0] as unknown as [RequestInfo, RequestInit])[1].body as string);
        const secondBody = JSON.parse((mock.mock.calls[1] as unknown as [RequestInfo, RequestInit])[1].body as string);
        expect(firstBody.share).toBe(true);
        expect(secondBody.share).toBe(false);
        expect(firstBody.base_revision).toBe(1);
    });

    test("omits share field when unchanged (undefined)", async () => {
        seedRecord({ text: "hello", base_text: "hello", revision: 1, dirty: true });
        const mock = queueFetch([
            okResponse(serverNote({ text: "hello", revision: 2 })),
        ]);

        await saveOnlineNoteToServer("C100-u1");

        const body = JSON.parse((mock.mock.calls[0] as unknown as [RequestInfo, RequestInit])[1].body as string);
        expect("share" in body).toBe(false);
    });

    test("clean merge replaces the local text and pushes automatically", async () => {
        seedRecord({ text: "hello earth foo", base_text: "hello world foo", revision: 1 });
        const mock = queueFetch([
            conflictResponse(serverNote({ text: "hello world foo bar", revision: 2 })),
            okResponse(serverNote({ text: "hello earth foo bar", revision: 3 })),
        ]);

        const result = await saveOnlineNoteToServer("C100-u1");

        expect(result.ok).toBe(true);
        expect(mock).toHaveBeenCalledTimes(2);
        const record = loadOnlineNote("C100-u1");
        expect(record?.text).toBe("hello earth foo bar");
        expect(record?.revision).toBe(3);
        expect(record?.dirty).toBe(false);
        expect(record?.conflict).toBe(false);
        // The retry pushed the merged text against the server revision from the 409.
        const secondBody = JSON.parse((mock.mock.calls[1] as unknown as [RequestInfo, RequestInit])[1].body as string);
        expect(secondBody.base_revision).toBe(2);
        expect(secondBody.text).toBe("hello earth foo bar");
    });

    test("overlapping edits produce markers, set conflict, and do not push", async () => {
        seedRecord({ text: "local text", base_text: "base text", revision: 1 });
        const mock = queueFetch([conflictResponse(serverNote({ text: "server text", revision: 2 }))]);

        const result = await saveOnlineNoteToServer("C100-u1");

        expect(result.ok).toBe(false);
        expect(result.ok === false && result.kind).toBe("conflict");
        expect(mock).toHaveBeenCalledTimes(1);
        const record = loadOnlineNote("C100-u1");
        expect(record?.text).toContain("<<<<<<< local");
        expect(record?.text).toContain(">>>>>>> server");
        expect(record?.dirty).toBe(true);
        expect(record?.conflict).toBe(true);
        expect(record?.base_text).toBe("server text");
        expect(record?.revision).toBe(2);
    });

    test("local equals base adopts the server text without pushing", async () => {
        seedRecord({ text: "same text", base_text: "same text", revision: 1 });
        const mock = queueFetch([conflictResponse(serverNote({ text: "new server text", revision: 2 }))]);

        const result = await saveOnlineNoteToServer("C100-u1");

        expect(result.ok).toBe(true);
        expect(mock).toHaveBeenCalledTimes(1);
        const record = loadOnlineNote("C100-u1");
        expect(record?.text).toBe("new server text");
        expect(record?.revision).toBe(2);
        expect(record?.dirty).toBe(false);
    });

    test("server equals base retries the push against the current revision", async () => {
        seedRecord({ text: "my local text", base_text: "server text", revision: 1 });
        const mock = queueFetch([
            conflictResponse(serverNote({ text: "server text", revision: 2 })),
            okResponse(serverNote({ text: "my local text", revision: 3 })),
        ]);

        const result = await saveOnlineNoteToServer("C100-u1");

        expect(result.ok).toBe(true);
        expect(mock).toHaveBeenCalledTimes(2);
        const secondBody = JSON.parse((mock.mock.calls[1] as unknown as [RequestInfo, RequestInit])[1].body as string);
        expect(secondBody.base_revision).toBe(2);
        expect(secondBody.text).toBe("my local text");
    });

    test("repeated 409s exhaust the retry budget and leave the note dirty + offline", async () => {
        seedRecord({ text: "my local text", base_text: "server text", revision: 1 });
        const mock = queueFetch([
            conflictResponse(serverNote({ text: "server text", revision: 2 })),
            conflictResponse(serverNote({ text: "server text", revision: 2 })),
            conflictResponse(serverNote({ text: "server text", revision: 2 })),
            conflictResponse(serverNote({ text: "server text", revision: 2 })),
        ]);

        const result = await saveOnlineNoteToServer("C100-u1");

        expect(result.ok).toBe(false);
        expect(result.ok === false && result.kind).toBe("offline");
        expect(mock).toHaveBeenCalledTimes(4);
        const record = loadOnlineNote("C100-u1");
        expect(record?.dirty).toBe(true);
        expect(record?.offline).toBe(true);
    });

    test("offline unshare keeps the local record marked shared (link stays live until sync)", async () => {
        seedRecord({ text: "hello", base_text: "hello", revision: 1, dirty: true, shared: true, share_token: "tok" });
        globalThis.fetch = jest.fn(async () => { throw new TypeError("network down"); }) as unknown as typeof fetch;

        const result = await saveOnlineNoteToServer("C100-u1", false);

        expect(result.ok).toBe(false);
        expect(result.ok === false && result.kind).toBe("offline");
        const record = loadOnlineNote("C100-u1");
        expect(record?.dirty).toBe(true);
        expect(record?.offline).toBe(true);
        // Share link stays live until the save reaches the server.
        expect(record?.shared).toBe(true);
        expect(record?.share_token).toBe("tok");
    });

    test("concurrent saves for one note are serialized", async () => {
        seedRecord({ text: "same text", base_text: "same text", revision: 1 });
        let inFlight = 0;
        let maxInFlight = 0;
        const mock = jest.fn(async () => {
            inFlight++;
            maxInFlight = Math.max(maxInFlight, inFlight);
            await new Promise((resolve) => setTimeout(resolve, 5));
            inFlight--;
            return okResponse(serverNote({ text: "same text", revision: 2 }));
        });
        globalThis.fetch = mock as unknown as typeof fetch;

        const [first, second] = await Promise.all([
            saveOnlineNoteToServer("C100-u1"),
            saveOnlineNoteToServer("C100-u1"),
        ]);

        expect(first.ok).toBe(true);
        expect(second.ok).toBe(true);
        expect(maxInFlight).toBe(1);
    });
});

describe("deleteOnlineNote", () => {
    test("online delete removes the local record and calls the idempotent DELETE endpoint", async () => {
        seedRecord();
        addToNoteIndex("C100-u1");
        const mock = queueFetch([noContentResponse()]);

        const result = await deleteOnlineNote("C100-u1");

        expect(result.ok).toBe(true);
        expect(result.ok && result.queued).toBe(false);
        expect(mock).toHaveBeenCalledWith("/api/notes/C100-u1", expect.objectContaining({ method: "DELETE" }));
        expect(loadOnlineNote("C100-u1")).toBeNull();
        expect(readNoteIndex()).toEqual([]);
        expect(readPendingOnlineDeletes()).toEqual([]);
    });

    test("offline delete queues the id so the note does not come back", async () => {
        seedRecord();
        addToNoteIndex("C100-u1");
        globalThis.fetch = jest.fn(async () => { throw new TypeError("network down"); }) as unknown as typeof fetch;

        const result = await deleteOnlineNote("C100-u1");

        expect(result.ok).toBe(true);
        expect(result.ok && result.queued).toBe(true);
        expect(loadOnlineNote("C100-u1")).toBeNull();
        expect(readNoteIndex()).toEqual([]);
        expect(readPendingOnlineDeletes()).toEqual(["C100-u1"]);
    });

    test("delete treats a 404 as already deleted and clears the queue entry", async () => {
        seedRecord();
        addToNoteIndex("C100-u1");
        queueFetch([notFoundResponse()]);

        const result = await deleteOnlineNote("C100-u1");

        expect(result.ok).toBe(true);
        expect(result.ok && result.queued).toBe(false);
        expect(loadOnlineNote("C100-u1")).toBeNull();
        expect(readPendingOnlineDeletes()).toEqual([]);
    });

    test("delete keeps the id queued when the server rejects with 500", async () => {
        seedRecord();
        addToNoteIndex("C100-u1");
        queueFetch([new Response(JSON.stringify({ error: "boom", message: "boom" }), { status: 500, headers: { "Content-Type": "application/json" } })]);

        const result = await deleteOnlineNote("C100-u1");

        expect(result.ok).toBe(true);
        expect(result.ok && result.queued).toBe(true);
        expect(readPendingOnlineDeletes()).toEqual(["C100-u1"]);
    });

    test("delete refuses a non-online id without calling the server", async () => {
        const mock = queueFetch([]);

        const result = await deleteOnlineNote("L100");

        expect(result.ok).toBe(false);
        expect(mock).not.toHaveBeenCalled();
    });
});

describe("flushPendingOnlineDeletes", () => {
    test("flushes queued deletes in order and clears the queue", async () => {
        writePendingOnlineDeletes(["C1-u", "C2-u"]);
        const mock = queueFetch([noContentResponse(), noContentResponse()]);

        await flushPendingOnlineDeletes();

        expect(mock.mock.calls.map((call) => (call as unknown as [string, RequestInit])[0]))
            .toEqual(["/api/notes/C1-u", "/api/notes/C2-u"]);
        expect(readPendingOnlineDeletes()).toEqual([]);
    });

    test("flush stops at the first connectivity failure and keeps the rest queued", async () => {
        writePendingOnlineDeletes(["C1-u", "C2-u"]);
        let calls = 0;
        globalThis.fetch = jest.fn(async () => {
            calls++;
            if (calls === 1) return noContentResponse();
            throw new TypeError("network down");
        }) as unknown as typeof fetch;

        await flushPendingOnlineDeletes();

        expect(calls).toBe(2);
        expect(readPendingOnlineDeletes()).toEqual(["C2-u"]);
    });

    test("flush treats a 404 as deleted", async () => {
        writePendingOnlineDeletes(["C1-u"]);
        queueFetch([notFoundResponse()]);

        await flushPendingOnlineDeletes();

        expect(readPendingOnlineDeletes()).toEqual([]);
    });
});

describe("unlinkOnlineNote", () => {
    test("unlink deletes the server copy and restores the L<created> local note", async () => {
        seedRecord({
            id: "C1765791234000-u1",
            text: "keep me",
            created_at: 1765791234000,
            modified_at: 1765791235000,
            dirty: false,
        });
        addToNoteIndex("C1765791234000-u1");
        const mock = queueFetch([noContentResponse()]);

        const result = await unlinkOnlineNote("C1765791234000-u1");

        expect(result.ok).toBe(true);
        expect(result.ok && result.localId).toBe("L1765791234");
        expect(result.ok && result.queued).toBe(false);
        expect(mock).toHaveBeenCalledWith("/api/notes/C1765791234000-u1", expect.objectContaining({ method: "DELETE" }));
        expect(loadOnlineNote("C1765791234000-u1")).toBeNull();
        expect(readNoteIndex()).toEqual(["L1765791234"]);
        const restored = loadNoteById("L1765791234");
        expect(restored.Note).toBe("keep me");
        expect(restored.DtCreated).toBe(1765791234);
        expect(restored.DtModified).toBe(1765791235);
    });

    test("unlink falls back to the current timestamp when the restored L id is occupied", async () => {
        seedRecord({ id: "C100-u1", text: "collision", created_at: 100000, modified_at: 200000 });
        addToNoteIndex("C100-u1");
        localStorage.setItem("L100", "100;200;Zm9v");
        jest.useFakeTimers();
        jest.setSystemTime(1700000000000);
        const mock = queueFetch([noContentResponse()]);

        const result = await unlinkOnlineNote("C100-u1");

        expect(result.ok).toBe(true);
        expect(result.ok && result.localId).toBe("L1700000000");
        expect(loadOnlineNote("C100-u1")).toBeNull();
        expect(readNoteIndex()).toContain("L1700000000");
        expect(loadNoteById("L1700000000").Note).toBe("collision");
        // The occupied L100 note is untouched.
        expect(loadNoteById("L100").Note).toBe("foo");
        expect(mock).toHaveBeenCalledTimes(1);
    });

    test("unlink while offline restores the local copy and queues the server delete", async () => {
        seedRecord({ id: "C100-u1", text: "offline unlink", created_at: 100000, modified_at: 200000 });
        addToNoteIndex("C100-u1");
        globalThis.fetch = jest.fn(async () => { throw new TypeError("network down"); }) as unknown as typeof fetch;

        const result = await unlinkOnlineNote("C100-u1");

        expect(result.ok).toBe(true);
        expect(result.ok && result.queued).toBe(true);
        expect(result.ok && result.localId).toBe("L100");
        expect(loadOnlineNote("C100-u1")).toBeNull();
        expect(readNoteIndex()).toEqual(["L100"]);
        expect(loadNoteById("L100").Note).toBe("offline unlink");
        expect(readPendingOnlineDeletes()).toEqual(["C100-u1"]);
    });

    test("unlink treats a 404 as the server copy already gone", async () => {
        seedRecord({ id: "C100-u1", text: "gone server side", created_at: 100000, modified_at: 200000 });
        addToNoteIndex("C100-u1");
        queueFetch([notFoundResponse()]);

        const result = await unlinkOnlineNote("C100-u1");

        expect(result.ok).toBe(true);
        expect(result.ok && result.queued).toBe(false);
        expect(result.ok && result.localId).toBe("L100");
        expect(readNoteIndex()).toEqual(["L100"]);
        expect(readPendingOnlineDeletes()).toEqual([]);
    });

    test("unlink of a missing note fails without calling the server", async () => {
        const mock = queueFetch([]);

        const result = await unlinkOnlineNote("C100-u1");

        expect(result.ok).toBe(false);
        expect(mock).not.toHaveBeenCalled();
    });
});

describe("share propagation", () => {
    test("promoteLocalNoteToServer sends share:true with the create", async () => {
        const mock = queueFetch([okResponse(serverNote({ shared: true, share_token: "tok" }))]);

        const result = await promoteLocalNoteToServer("L100", "shared words", 100000, true);

        expect(result.ok).toBe(true);
        const body = JSON.parse((mock.mock.calls[0] as unknown as [RequestInfo, RequestInit])[1].body as string);
        expect(body.share).toBe(true);
        expect(result.ok && result.record.shared).toBe(true);
        expect(result.ok && result.record.share_token).toBe("tok");
    });

    test("promoteLocalNoteToServer without share omits the field", async () => {
        const mock = queueFetch([okResponse(serverNote())]);

        const result = await promoteLocalNoteToServer("L100", "plain words", 100000);

        expect(result.ok).toBe(true);
        const body = JSON.parse((mock.mock.calls[0] as unknown as [RequestInfo, RequestInit])[1].body as string);
        expect(body.share).toBeUndefined();
    });

    test("saveOnlineNoteToServer sends the tickbox share state and caches it", async () => {
        seedRecord({ shared: false, share_token: null });
        const mock = queueFetch([okResponse(serverNote({ shared: true, share_token: "tok" }))]);

        const result = await saveOnlineNoteToServer("C100-u1", true);

        expect(result.ok).toBe(true);
        const body = JSON.parse((mock.mock.calls[0] as unknown as [RequestInfo, RequestInit])[1].body as string);
        expect(body.share).toBe(true);
        expect(loadOnlineNote("C100-u1")?.shared).toBe(true);
        expect(loadOnlineNote("C100-u1")?.share_token).toBe("tok");
    });

    test("saveOnlineNoteToServer without a share argument leaves sharing untouched", async () => {
        seedRecord({ shared: true, share_token: "tok" });
        const mock = queueFetch([okResponse(serverNote({ shared: true, share_token: "tok" }))]);

        const result = await saveOnlineNoteToServer("C100-u1");

        expect(result.ok).toBe(true);
        const body = JSON.parse((mock.mock.calls[0] as unknown as [RequestInfo, RequestInit])[1].body as string);
        expect(body.share).toBeUndefined();
        expect(loadOnlineNote("C100-u1")?.shared).toBe(true);
    });
});

