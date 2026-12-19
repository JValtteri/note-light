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
import { loadOnlineNote, saveOnlineNote, type OnlineCache } from './online';
import { saveOnlineNoteToServer } from './notes';

const originalFetch = globalThis.fetch;

afterEach(() => {
    globalThis.fetch = originalFetch;
    localStorage.clear();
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

