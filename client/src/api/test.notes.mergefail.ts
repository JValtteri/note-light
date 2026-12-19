/** @jest-environment jsdom */
// The mock must be registered before the modules under test are required; ts-jest
// emits statements in source order, so jest.mock comes first.
import { jest } from '@jest/globals';

jest.mock('../sync/merge', () => ({
    CONFLICT_LOCAL_MARKER: "<<<<<<< local",
    CONFLICT_SEPARATOR: "=======",
    CONFLICT_SERVER_MARKER: ">>>>>>> server",
    tokenizeWords: (text: string) => text.split(/\s+/).filter((token) => token.length > 0),
    threeWayMerge: () => { throw new Error("merge exploded"); },
    hasUnresolvedConflictMarkers: () => false,
}));

import { afterEach, describe, expect, test } from '@jest/globals';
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

import { loadNoteById } from './local';
import { loadOnlineNote, readNoteIndex, saveOnlineNote } from './online';
import { saveOnlineNoteToServer } from './notes';

const originalFetch = globalThis.fetch;

afterEach(() => {
    globalThis.fetch = originalFetch;
    localStorage.clear();
});

describe("merge failure fallback (push path)", () => {
    test("a thrown merge keeps the local text as a Local note and adopts the server version", async () => {
        saveOnlineNote({
            id: "C100-u1",
            text: "precious local text",
            created_at: 100,
            modified_at: 150,
            revision: 1,
            base_text: "base text",
            dirty: true,
            conflict: false,
            shared: false,
            share_token: null,
            offline: false,
        });
        globalThis.fetch = (async () => new Response(JSON.stringify({
            id: "C100-u1",
            text: "server text",
            created_at: 100,
            modified_at: 200,
            revision: 2,
            shared: false,
            share_token: null,
        }), { status: 409, headers: { "Content-Type": "application/json" } })) as unknown as typeof fetch;

        const result = await saveOnlineNoteToServer("C100-u1");

        expect(result.ok).toBe(true);
        const record = loadOnlineNote("C100-u1");
        expect(record?.text).toBe("server text");
        expect(record?.revision).toBe(2);
        expect(record?.dirty).toBe(false);
        expect(record?.conflict).toBe(false);
        // The local text survived as a Local note.
        const ids = readNoteIndex().filter((id) => id.startsWith("L"));
        expect(ids).toHaveLength(1);
        expect(loadNoteById(ids[0]).Note).toBe("precious local text");
    });
});