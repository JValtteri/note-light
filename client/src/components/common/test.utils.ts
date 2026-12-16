import { afterEach, describe, expect, jest, test } from '@jest/globals';
import { signal } from '@preact/signals-react';

import { resumeSession } from './utils';

const originalFetch = globalThis.fetch;

afterEach(() => {
    globalThis.fetch = originalFetch;
});

function mockResponse(status: number, body: unknown) {
    globalThis.fetch = jest.fn(async () => new Response(JSON.stringify(body), {
        status,
        headers: { "Content-Type": "application/json" },
    })) as unknown as typeof fetch;
}

describe("resumeSession", () => {
    test("applies the session and requests a note list refresh", async () => {
        mockResponse(200, {
            user: { id: "u1", username: "Admin", role: "admin", created_at: 1 },
            expires_at: 2,
        });

        const user = signal({ id: "", username: "", loggedIn: false, role: "" });
        const showLogin = signal(true);
        const requestedUpdate = signal(true);

        await resumeSession(undefined, undefined, user, showLogin, requestedUpdate);

        expect(user.value).toEqual({ id: "u1", username: "Admin", loggedIn: true, role: "admin" });
        expect(showLogin.value).toBe(false);
        expect(requestedUpdate.value).toBe(false);
    });

    test("keeps a quiet 401 and does not refresh", async () => {
        mockResponse(401, { error: "unauthenticated", message: "Not signed in." });

        const user = signal({ id: "", username: "", loggedIn: false, role: "" });
        const requestedUpdate = signal(true);

        await resumeSession(undefined, undefined, user, undefined, requestedUpdate);

        expect(user.value).toEqual({ id: "", username: "", loggedIn: false, role: "" });
        expect(requestedUpdate.value).toBe(true);
    });
});
