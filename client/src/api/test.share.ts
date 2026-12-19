import { afterEach, describe, expect, jest, test } from '@jest/globals';

import { ApiError, fetchPublicNote } from './client';
import { shareTokenFromPath } from '../views/Share/route';

const originalFetch = globalThis.fetch;

afterEach(() => {
    globalThis.fetch = originalFetch;
});

function mockFetch(response: Response): jest.Mock<(input: RequestInfo | URL, init?: RequestInit) => Promise<Response>> {
    const mock = jest.fn<(input: RequestInfo | URL, init?: RequestInit) => Promise<Response>>(async () => response);
    globalThis.fetch = mock as unknown as typeof fetch;
    return mock;
}

describe("fetchPublicNote", () => {
    test("returns the public note body", async () => {
        mockFetch(new Response(JSON.stringify({ text: "public words", modified_at: 123 }), {
            status: 200,
            headers: { "Content-Type": "application/json" },
        }));

        await expect(fetchPublicNote("tok")).resolves.toEqual({ text: "public words", modified_at: 123 });
    });

    test("never sends cookies", async () => {
        const mock = mockFetch(new Response(JSON.stringify({ text: "", modified_at: 0 }), {
            status: 200,
            headers: { "Content-Type": "application/json" },
        }));

        await fetchPublicNote("tok");
        expect(mock).toHaveBeenCalledWith("/api/public/notes/tok", expect.objectContaining({
            credentials: "omit",
            method: "GET",
        }));
    });

    test("throws ApiError 404 for an unknown, revoked or deleted token", async () => {
        mockFetch(new Response(JSON.stringify({ error: "not_found", message: "Note not found." }), {
            status: 404,
            headers: { "Content-Type": "application/json" },
        }));

        const error = await fetchPublicNote("nope").catch((error: unknown) => error);
        expect(error).toBeInstanceOf(ApiError);
        expect((error as ApiError).status).toBe(404);
        expect((error as ApiError).code).toBe("not_found");
    });
});

describe("shareTokenFromPath", () => {
    test("extracts the token from /s/<token>", () => {
        expect(shareTokenFromPath("/s/abc123")).toBe("abc123");
    });

    test("ignores a trailing slash", () => {
        expect(shareTokenFromPath("/s/abc123/")).toBe("abc123");
    });

    test("rejects /s/ without a token", () => {
        expect(shareTokenFromPath("/s/")).toBeNull();
        expect(shareTokenFromPath("/s")).toBeNull();
    });

    test("rejects nested paths", () => {
        expect(shareTokenFromPath("/s/a/b")).toBeNull();
    });

    test("rejects other token prefixes and app paths", () => {
        expect(shareTokenFromPath("/invite/x")).toBeNull();
        expect(shareTokenFromPath("/setup/x")).toBeNull();
        expect(shareTokenFromPath("/reset/x")).toBeNull();
        expect(shareTokenFromPath("/")).toBeNull();
        expect(shareTokenFromPath("/some/page")).toBeNull();
    });
});