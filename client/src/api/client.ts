/*
 * Typed API layer for the account endpoints.
 *
 * Legacy functions in api.ts remain until the tickets that replace their UI.
 */

export interface User {
    id: string;
    username: string;
    role: string;
    created_at: number;
}

export interface SessionResponse {
    user: User;
    expires_at: number;
}

interface ErrorBody {
    error?: string;
    message?: string;
}

export class ApiError extends Error {
    readonly status: number;
    readonly code: string;

    constructor(status: number, code: string, message: string) {
        super(message);
        this.name = "ApiError";
        this.status = status;
        this.code = code;
    }
}

async function errorFromResponse(response: Response): Promise<ApiError> {
    let body: ErrorBody = {};
    try {
        body = await response.json() as ErrorBody;
    } catch {
        // Keep the generic message when the server did not send JSON.
    }
    return new ApiError(
        response.status,
        body.error ?? "unknown_error",
        body.message ?? `HTTP error! Status: ${response.status}`,
    );
}

/**
 * Ticket 12: a 401 from any authenticated call means the session is gone
 * (revoked, expired or deleted). The app registers the handler once at
 * startup: it purges the stale online state, opens the login dialog and shows
 * the one-shot revoked-session notice. Passing null removes it.
 */
export type SessionLossHandler = () => void;

let sessionLossHandler: SessionLossHandler | null = null;

export function setSessionLossHandler(handler: SessionLossHandler | null): void {
    sessionLossHandler = handler;
}

function notifySessionLost(): void {
    if (sessionLossHandler) {
        sessionLossHandler();
    }
}

async function request<T>(path: string, init: RequestInit = {}): Promise<T> {
    const response = await fetch(path, {
        credentials: "same-origin",
        ...init,
    });
    if (!response.ok) {
        throw await errorFromResponse(response);
    }
    if (response.status === 204) {
        return undefined as T;
    }
    return await response.json() as T;
}

/**
 * Ticket 12: request wrapper for the endpoints that carry the session cookie.
 * A 401 first notifies the session-loss handler (purge + open login), then
 * throws the ApiError as usual. All authenticated calls share this behavior.
 */
async function authRequest<T>(path: string, init: RequestInit = {}): Promise<T> {
    const response = await fetch(path, {
        credentials: "same-origin",
        ...init,
    });
    if (!response.ok) {
        if (response.status === 401) {
            notifySessionLost();
        }
        throw await errorFromResponse(response);
    }
    if (response.status === 204) {
        return undefined as T;
    }
    return await response.json() as T;
}

/** Resume the HttpOnly session cookie. Returns null for a quiet 401. */
export async function getSession(): Promise<SessionResponse | null> {
    try {
        return await request<SessionResponse>("/api/auth/session", { method: "GET" });
    } catch (error) {
        if (error instanceof ApiError && error.status === 401) {
            return null;
        }
        throw error;
    }
}

/**
 * Sign in with a Username and password. The server rotates the session and
 * sets the HttpOnly cookie; JavaScript never sees the token.
 */
export async function login(username: string, password: string): Promise<SessionResponse> {
    return await request<SessionResponse>("/api/auth/login", {
        method: "POST",
        headers: {
            "Content-Type": "application/json",
        },
        body: JSON.stringify({ username, password }),
    });
}

/** Delete the current session. The server clears the HttpOnly cookie. */
export async function logout(): Promise<void> {
    await authRequest<void>("/api/auth/logout", { method: "POST" });
}

/** Change the current user's password. Rotates current session and invalidates others. */
export async function changePassword(current_password: string, new_password: string): Promise<void> {
    await authRequest<void>("/api/auth/password", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ current_password, new_password }),
    });
}

/** Delete the current user's account after current-password confirmation. */
export async function deleteAccount(password: string): Promise<void> {
    await authRequest<void>("/api/auth/account/delete", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ password }),
    });
}

/** Create the first Admin. The server sets the HttpOnly session cookie. */
export async function setupAdmin(
    token: string,
    username: string,
    password: string,
): Promise<SessionResponse> {
    return await request<SessionResponse>(`/api/setup/${encodeURIComponent(token)}`, {
        method: "POST",
        headers: {
            "Content-Type": "application/json",
        },
        body: JSON.stringify({ username, password }),
    });
}

export interface Invite {
    id: string;
    created_at: number;
    expires_at: number;
    created_by: string;
}

export interface CreatedInvite {
    token: string;
    expires_at: number;
}

export interface AdminUser {
    id: string;
    username: string;
    role: string;
    created_at: number;
    last_login_at: number | null;
    note_count: number;
    shared_count: number;
    pending_invite_count: number;
}

export interface NoteDTO {
    id: string;
    text: string;
    created_at: number;
    modified_at: number;
    revision: number;
    shared: boolean;
    share_token: string | null;
}

/** Mint a single-use invite link. Admin only; the raw token is returned once. */
export async function mintInvite(): Promise<CreatedInvite> {
    return await authRequest<CreatedInvite>("/api/admin/invites", {
        method: "POST",
    });
}

/** List pending invites. Admin only; tokens are never included. */
export async function listInvites(): Promise<Invite[]> {
    return await authRequest<Invite[]>("/api/admin/invites", {
        method: "GET",
    });
}

/** Revoke a pending invite. Admin only. */
export async function revokeInvite(id: string): Promise<void> {
    await authRequest<void>(`/api/admin/invites/${encodeURIComponent(id)}`, {
        method: "DELETE",
    });
}

/** List users for the admin directory. Admin only. */
export async function listUsers(): Promise<AdminUser[]> {
    return await authRequest<AdminUser[]>("/api/admin/users", { method: "GET" });
}

/** Delete a user. Admin only; cannot delete self. */
export async function deleteAdminUser(id: string): Promise<void> {
    await authRequest<void>(`/api/admin/users/${encodeURIComponent(id)}`, { method: "DELETE" });
}

/** Change a user's role. Admin only. */
export async function changeAdminUserRole(id: string, role: "admin" | "user"): Promise<AdminUser> {
    return await authRequest<AdminUser>(`/api/admin/users/${encodeURIComponent(id)}/role`, {
        method: "PUT",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ role }),
    });
}

export interface CreatedPasswordReset {
    token: string;
    expires_at: number;
}

/** Mint a one-hour single-use password reset link for a user. Admin only; the raw token is shown once. */
export async function mintAdminReset(userId: string): Promise<CreatedPasswordReset> {
    return await authRequest<CreatedPasswordReset>(`/api/admin/users/${encodeURIComponent(userId)}/reset`, {
        method: "POST",
    });
}

/** Admin share metadata. Never includes the token or note text. */
export interface AdminShare {
    note_id: string;
    username: string;
    created_at: number;
}

/** List shared-note metadata for the admin Shares tab. Admin only. */
export async function listAdminShares(): Promise<AdminShare[]> {
    return await authRequest<AdminShare[]>("/api/admin/shares", { method: "GET" });
}

/** Revoke a share link while leaving the note online. Admin only. */
export async function revokeAdminShare(noteId: string): Promise<void> {
    await authRequest<void>(`/api/admin/shares/${encodeURIComponent(noteId)}`, { method: "DELETE" });
}

/** Redeem a password reset token by setting a new password. Does not sign the user in. */
export async function redeemPasswordReset(token: string, newPassword: string): Promise<void> {
    await request<void>(`/api/auth/reset/${encodeURIComponent(token)}`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ new_password: newPassword }),
    });
}

/** Redeem an invite and create a User account. Signs the new User in. */
export async function registerWithInvite(
    token: string,
    username: string,
    password: string,
): Promise<SessionResponse> {
    return await request<SessionResponse>(`/api/auth/register/${encodeURIComponent(token)}`, {
        method: "POST",
        headers: {
            "Content-Type": "application/json",
        },
        body: JSON.stringify({ username, password }),
    });
}

export async function listNotes(): Promise<NoteDTO[]> {
    return await authRequest<NoteDTO[]>("/api/notes", { method: "GET" });
}

export async function getNote(id: string): Promise<NoteDTO> {
    return await authRequest<NoteDTO>(`/api/notes/${encodeURIComponent(id)}`, { method: "GET" });
}

export async function createNote(
    text: string,
    created_at: number,
    share?: boolean,
): Promise<NoteDTO> {
    return await authRequest<NoteDTO>("/api/notes", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ text, created_at, ...(share === undefined ? {} : { share }) }),
    });
}

export class NoteConflictError extends ApiError {
    readonly serverNote: NoteDTO;
    constructor(serverNote: NoteDTO) {
        super(409, "conflict", "Note was changed on the server.");
        this.name = "NoteConflictError";
        this.serverNote = serverNote;
    }
}

export async function updateNote(
    id: string,
    text: string,
    base_revision: number,
    share?: boolean,
): Promise<NoteDTO> {
    const response = await fetch(`/api/notes/${encodeURIComponent(id)}`, {
        method: "PUT",
        credentials: "same-origin",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
            text,
            base_revision,
            ...(share === undefined ? {} : { share }),
        }),
    });
    if (response.status === 401) {
        // Ticket 12: session loss — purge stale online state, open login.
        notifySessionLost();
    }
    if (response.status === 409) {
        const serverNote = await response.json() as NoteDTO;
        throw new NoteConflictError(serverNote);
    }
    if (!response.ok) {
        throw await errorFromResponse(response);
    }
    return await response.json() as NoteDTO;
}

export async function deleteNoteOnline(id: string): Promise<void> {
    await authRequest<void>(`/api/notes/${encodeURIComponent(id)}`, { method: "DELETE" });
}

/** The public, owner-free shape of a shared note. */
export interface PublicNote {
    text: string;
    modified_at: number; // unix ms
}

/**
 * Fetch a shared note by its public token. The endpoint ignores cookies and
 * the fetch never sends them: the token alone is the credential.
 */
export async function fetchPublicNote(token: string): Promise<PublicNote> {
    const response = await fetch(`/api/public/notes/${encodeURIComponent(token)}`, {
        method: "GET",
        credentials: "omit",
    });
    if (!response.ok) {
        throw await errorFromResponse(response);
    }
    return await response.json() as PublicNote;
}
