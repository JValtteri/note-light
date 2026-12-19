/** @jest-environment jsdom */
import { afterEach, describe, expect, jest, test } from '@jest/globals';
// Polyfill for jsdom test env where TextDecoder/Response may be missing.
declare const require: (id: string) => any; // eslint-disable-line @typescript-eslint/no-explicit-any
declare const __dirname: string;
const nodeUtil = require("util");
const nodeFs = require("fs") as { readFileSync: (file: string, encoding: string) => string };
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

import { loadNoteListItems, saveLocalNote } from "./local";
import {
    addToNoteIndex,
    clearNoteNotice,
    loadOnlineNote,
    readNoteIndex,
    readNoteNotice,
    readPendingOnlineDeletes,
    saveOnlineNote,
    writeNoteNotice,
    writePendingOnlineDeletes,
    type OnlineCache,
} from "./online";
import { flushPendingWork, hasUnsyncedWork, purgeSession, REVOKED_NOTICE_KEY } from "./session";

const originalFetch = globalThis.fetch;

afterEach(() => {
    globalThis.fetch = originalFetch;
    localStorage.clear();
    jest.restoreAllMocks();
});

function queueFetch(responses: Array<Response | Error>): jest.Mock {
    const mock = jest.fn(async () => {
        const next = responses.shift();
        if (!next) throw new Error("unexpected extra fetch call");
        if (next instanceof Error) throw next;
        return next;
    });
    globalThis.fetch = mock as unknown as typeof fetch;
    return mock;
}

function seedOnline(overrides: Partial<OnlineCache> = {}): void {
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
    addToNoteIndex(record.id);
}

function okNoteResponse(body: unknown): Response {
    return new Response(JSON.stringify(body), { status: 200, headers: { "Content-Type": "application/json" } });
}

function noContentResponse(): Response {
    return new Response(null, { status: 204 });
}

function unauthorizedResponse(): Response {
    return new Response(JSON.stringify({ error: "unauthenticated", message: "Not signed in." }), {
        status: 401,
        headers: { "Content-Type": "application/json" },
    });
}

function localStorageKeys(): string[] {
    const keys: string[] = [];
    for (let i = 0; i < localStorage.length; i++) {
        const key = localStorage.key(i);
        if (key) keys.push(key);
    }
    return keys;
}

describe("purgeSession", () => {
    test("removes C records, their index entries, pending deletes and cached share tokens; keeps L records", () => {
        saveLocalNote("local one", 10);
        saveLocalNote("local two", 20);
        seedOnline({ id: "C100-u1", share_token: "tok-1" });
        seedOnline({ id: "C200-u1", share_token: "tok-2" });
        writePendingOnlineDeletes(["C100-u1", "C200-u1"]);
        expect(readNoteIndex().sort()).toEqual(["C100-u1", "C200-u1", "L10", "L20"]);

        purgeSession();

        // Every L record and index entry survives.
        expect(localStorage.getItem("L10")).not.toBeNull();
        expect(localStorage.getItem("L20")).not.toBeNull();
        expect(readNoteIndex().sort()).toEqual(["L10", "L20"]);
        // No C record, no cached share token, no pending delete queue survives.
        expect(localStorage.getItem("C100-u1")).toBeNull();
        expect(localStorage.getItem("C200-u1")).toBeNull();
        expect(localStorage.getItem("pending-online-deletes")).toBeNull();
        expect(readPendingOnlineDeletes()).toEqual([]);
        expect(localStorageKeys().filter((key) => key.startsWith("C"))).toEqual([]);
        // The unified list shows only the local notes.
        expect(loadNoteListItems().map((note) => note.ID).sort()).toEqual(["L10", "L20"]);
    });

    test("is safe when there is no online state at all", () => {
        saveLocalNote("only local", 30);
        expect(() => purgeSession()).not.toThrow();
        expect(readNoteIndex()).toEqual(["L30"]);
    });
});

describe("hasUnsyncedWork", () => {
    test("is false with no online state", () => {
        expect(hasUnsyncedWork()).toBe(false);
    });

    test("is true when a cached online note is dirty", () => {
        seedOnline({ dirty: true });
        expect(hasUnsyncedWork()).toBe(true);
    });

    test("is false when every cached online note is clean", () => {
        seedOnline({ dirty: false });
        expect(hasUnsyncedWork()).toBe(false);
    });

    test("is true when a pending online delete is queued", () => {
        writePendingOnlineDeletes(["C100-u1"]);
        expect(hasUnsyncedWork()).toBe(true);
    });
});

describe("flushPendingWork", () => {
    test("does nothing when there is no unsynced work", async () => {
        const mock = queueFetch([]);
        await expect(flushPendingWork()).resolves.toBe(false);
        expect(mock).not.toHaveBeenCalled();
    });

    test("pushes dirty edits while the server is reachable and reports no unsynced work", async () => {
        seedOnline({ dirty: true, text: "my edit", base_text: "base text", revision: 1 });
        queueFetch([okNoteResponse({
            id: "C100-u1",
            text: "my edit",
            created_at: 100,
            modified_at: 300,
            revision: 2,
            shared: false,
            share_token: null,
        })]);

        await expect(flushPendingWork()).resolves.toBe(false);
        const record = loadOnlineNote("C100-u1");
        expect(record?.dirty).toBe(false);
        expect(record?.revision).toBe(2);
    });

    test("reports unsynced work when pushing dirty edits fails on connectivity", async () => {
        seedOnline({ dirty: true });
        queueFetch([new TypeError("Failed to fetch")]);

        await expect(flushPendingWork()).resolves.toBe(true);
        expect(loadOnlineNote("C100-u1")?.dirty).toBe(true);
    });

    test("flushes queued deletes while the server is reachable", async () => {
        seedOnline({ dirty: false });
        writePendingOnlineDeletes(["C100-u1"]);
        queueFetch([noContentResponse()]);

        await expect(flushPendingWork()).resolves.toBe(false);
        expect(readPendingOnlineDeletes()).toEqual([]);
    });

    test("keeps queued deletes when connectivity is down", async () => {
        writePendingOnlineDeletes(["C100-u1"]);
        queueFetch([new TypeError("Failed to fetch")]);

        await expect(flushPendingWork()).resolves.toBe(true);
        expect(readPendingOnlineDeletes()).toEqual(["C100-u1"]);
    });

    test("reports unsynced work when the session is revoked mid-flush", async () => {
        // A 401 during the flush means the session is gone: the queued delete
        // and the dirty edit cannot reach the server, so unsynced work
        // remains and the caller must warn before purging.
        seedOnline({ dirty: true });
        writePendingOnlineDeletes(["C100-u1"]);
        queueFetch([unauthorizedResponse(), unauthorizedResponse()]);

        await expect(flushPendingWork()).resolves.toBe(true);
    });
});

describe("one-shot revoked-session notice", () => {
    test("the notice slot holds the revoked key once, then is empty after clearing", () => {
        expect(readNoteNotice()).toBe("");
        writeNoteNotice(REVOKED_NOTICE_KEY);
        expect(readNoteNotice()).toBe(REVOKED_NOTICE_KEY);
        clearNoteNotice();
        expect(readNoteNotice()).toBe("");
    });

    test("purgeSession leaves the notice slot untouched", () => {
        seedOnline({ dirty: true });
        writeNoteNotice(REVOKED_NOTICE_KEY);
        purgeSession();
        expect(readNoteNotice()).toBe(REVOKED_NOTICE_KEY);
    });

    test("the notice and warning keys resolve in all three locales", () => {
        for (const language of ["en", "fi", "sv"]) {
            const translations = JSON.parse(
                nodeFs.readFileSync(`${__dirname}/../locales/${language}.json`, "utf8"),
            ) as Record<string, Record<string, string>>;
            const revoked = translations["session"]?.["revoked"];
            const logoutWarning = translations["warning"]?.["logout-unsynced"];
            expect(typeof revoked).toBe("string");
            expect((revoked ?? "").length).toBeGreaterThan(0);
            expect(typeof logoutWarning).toBe("string");
            expect((logoutWarning ?? "").length).toBeGreaterThan(0);
        }
    });
});
