import { afterEach, describe, expect, jest, test } from '@jest/globals';

import { ApiError, getSession, listInvites, login, logout, mintAdminReset, mintInvite, redeemPasswordReset, registerWithInvite, revokeInvite, setupAdmin } from './client';

const originalFetch = globalThis.fetch;

afterEach(() => {
    globalThis.fetch = originalFetch;
});

function mockFetch(response: Response): jest.Mock<(input: RequestInfo | URL, init?: RequestInit) => Promise<Response>> {
    const mock = jest.fn<(input: RequestInfo | URL, init?: RequestInit) => Promise<Response>>(async () => response);
    globalThis.fetch = mock as unknown as typeof fetch;
    return mock;
}

describe("getSession", () => {
    test("returns null on a quiet 401", async () => {
        mockFetch(new Response(JSON.stringify({ error: "unauthenticated", message: "Not signed in." }), {
            status: 401,
            headers: { "Content-Type": "application/json" },
        }));

        await expect(getSession()).resolves.toBeNull();
    });

    test("returns the session on success", async () => {
        const body = {
            user: { id: "u1", username: "admin", role: "admin", created_at: 123 },
            expires_at: 456,
        };
        mockFetch(new Response(JSON.stringify(body), {
            status: 200,
            headers: { "Content-Type": "application/json" },
        }));

        await expect(getSession()).resolves.toEqual(body);
    });

    test("does not use the legacy session cookie helpers", async () => {
        const mock = mockFetch(new Response(JSON.stringify({ error: "unauthenticated", message: "Not signed in." }), {
            status: 401,
            headers: { "Content-Type": "application/json" },
        }));

        await getSession();
        expect(mock).toHaveBeenCalledWith("/api/auth/session", expect.objectContaining({
            credentials: "same-origin",
            method: "GET",
        }));
    });
});

describe("login", () => {
    test("posts credentials and returns the rotated session", async () => {
        const body = {
            user: { id: "u1", username: "Åsa", role: "user", created_at: 123 },
            expires_at: 456,
        };
        const mock = mockFetch(new Response(JSON.stringify(body), {
            status: 200,
            headers: { "Content-Type": "application/json" },
        }));

        await expect(login("Åsa", "secret")).resolves.toEqual(body);
        expect(mock).toHaveBeenCalledWith("/api/auth/login", expect.objectContaining({
            method: "POST",
            credentials: "same-origin",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({ username: "Åsa", password: "secret" }),
        }));
    });

    test("throws the generic 401 ApiError", async () => {
        mockFetch(new Response(JSON.stringify({
            error: "invalid_credentials",
            message: "Invalid username or password.",
        }), {
            status: 401,
            headers: { "Content-Type": "application/json" },
        }));

        let thrown: unknown;
        try {
            await login("nobody", "wrong");
        } catch (error) {
            thrown = error;
        }

        expect(thrown).toBeInstanceOf(ApiError);
        const apiError = thrown as ApiError;
        expect(apiError.status).toBe(401);
        expect(apiError.code).toBe("invalid_credentials");
        expect(apiError.message).toBe("Invalid username or password.");
    });
});

describe("logout", () => {
    test("posts to the logout endpoint and resolves on 204", async () => {
        const mock = mockFetch(new Response(null, { status: 204 }));

        await expect(logout()).resolves.toBeUndefined();
        expect(mock).toHaveBeenCalledWith("/api/auth/logout", expect.objectContaining({
            method: "POST",
            credentials: "same-origin",
        }));
    });
});

describe("setupAdmin", () => {
    test("posts JSON and returns the created session", async () => {
        const body = {
            user: { id: "u1", username: "admin", role: "admin", created_at: 123 },
            expires_at: 456,
        };
        const mock = mockFetch(new Response(JSON.stringify(body), {
            status: 201,
            headers: { "Content-Type": "application/json" },
        }));

        const result = await setupAdmin("a/b", "admin", "secret");
        expect(result).toEqual(body);

        expect(mock).toHaveBeenCalledWith("/api/setup/a%2Fb", expect.objectContaining({
            method: "POST",
            credentials: "same-origin",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({ username: "admin", password: "secret" }),
        }));
    });

    test("throws an ApiError with status and code", async () => {
        mockFetch(new Response(JSON.stringify({ error: "username_taken", message: "That username is already taken." }), {
            status: 409,
            headers: { "Content-Type": "application/json" },
        }));

        let thrown: unknown;
        try {
            await setupAdmin("token", "admin", "secret");
        } catch (error) {
            thrown = error;
        }

        expect(thrown).toBeInstanceOf(ApiError);
        const apiError = thrown as ApiError;
        expect(apiError.status).toBe(409);
        expect(apiError.code).toBe("username_taken");
        expect(apiError.message).toBe("That username is already taken.");
    });
});

describe("mintInvite", () => {
    test("posts to admin invites and returns the one-time token", async () => {
        const body = { token: "abc", expires_at: 456 };
        const mock = mockFetch(new Response(JSON.stringify(body), {
            status: 201,
            headers: { "Content-Type": "application/json" },
        }));

        await expect(mintInvite()).resolves.toEqual(body);
        expect(mock).toHaveBeenCalledWith("/api/admin/invites", expect.objectContaining({
            method: "POST",
            credentials: "same-origin",
        }));
    });
});

describe("listInvites", () => {
    test("loads pending invites", async () => {
        const body = [{ id: "i1", created_at: 1, expires_at: 2, created_by: "Admin" }];
        const mock = mockFetch(new Response(JSON.stringify(body), {
            status: 200,
            headers: { "Content-Type": "application/json" },
        }));

        await expect(listInvites()).resolves.toEqual(body);
        expect(mock).toHaveBeenCalledWith("/api/admin/invites", expect.objectContaining({
            method: "GET",
            credentials: "same-origin",
        }));
    });
});

describe("revokeInvite", () => {
    test("deletes the invite by id", async () => {
        const mock = mockFetch(new Response(null, { status: 204 }));

        await expect(revokeInvite("a/b")).resolves.toBeUndefined();
        expect(mock).toHaveBeenCalledWith("/api/admin/invites/a%2Fb", expect.objectContaining({
            method: "DELETE",
            credentials: "same-origin",
        }));
    });
});

describe("registerWithInvite", () => {
    test("posts credentials to the invite route", async () => {
        const body = { user: { id: "u2", username: "New", role: "user", created_at: 1 }, expires_at: 2 };
        const mock = mockFetch(new Response(JSON.stringify(body), {
            status: 201,
            headers: { "Content-Type": "application/json" },
        }));

        await expect(registerWithInvite("tok/en", "New", "secret")).resolves.toEqual(body);
        expect(mock).toHaveBeenCalledWith("/api/auth/register/tok%2Fen", expect.objectContaining({
            method: "POST",
            credentials: "same-origin",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({ username: "New", password: "secret" }),
        }));
    });
});

describe("mintAdminReset", () => {
    test("posts to the admin reset endpoint and returns the one-time token", async () => {
        const body = { token: "abc", expires_at: 456 };
        const mock = mockFetch(new Response(JSON.stringify(body), {
            status: 201,
            headers: { "Content-Type": "application/json" },
        }));

        await expect(mintAdminReset("u1")).resolves.toEqual(body);
        expect(mock).toHaveBeenCalledWith("/api/admin/users/u1/reset", expect.objectContaining({
            method: "POST",
            credentials: "same-origin",
        }));
    });

    test("throws an ApiError carrying the server error code", async () => {
        mockFetch(new Response(JSON.stringify({ error: "not_found", message: "User not found." }), {
            status: 404,
            headers: { "Content-Type": "application/json" },
        }));

        let thrown: unknown;
        try {
            await mintAdminReset("nope");
        } catch (error) {
            thrown = error;
        }

        expect(thrown).toBeInstanceOf(ApiError);
        const apiError = thrown as ApiError;
        expect(apiError.status).toBe(404);
        expect(apiError.code).toBe("not_found");
    });
});

describe("redeemPasswordReset", () => {
    test("posts the new password to the reset route and resolves on 204", async () => {
        const mock = mockFetch(new Response(null, { status: 204 }));

        await expect(redeemPasswordReset("tok", "newsecret")).resolves.toBeUndefined();
        expect(mock).toHaveBeenCalledWith("/api/auth/reset/tok", expect.objectContaining({
            method: "POST",
            credentials: "same-origin",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({ new_password: "newsecret" }),
        }));
    });

    test("throws an ApiError with the 410 reset code", async () => {
        mockFetch(new Response(JSON.stringify({ error: "reset_expired", message: "This password reset link has expired." }), {
            status: 410,
            headers: { "Content-Type": "application/json" },
        }));

        let thrown: unknown;
        try {
            await redeemPasswordReset("tok", "newsecret");
        } catch (error) {
            thrown = error;
        }

        expect(thrown).toBeInstanceOf(ApiError);
        const apiError = thrown as ApiError;
        expect(apiError.status).toBe(410);
        expect(apiError.code).toBe("reset_expired");
    });
});
