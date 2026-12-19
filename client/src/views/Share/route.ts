/**
 * Ticket 13: the public share page lives at /s/<token>. The token is
 * base64url, so the path segment is used as-is. This matcher is the seam the
 * tests exercise; main.tsx switches on it before mounting the main app.
 */
export function shareTokenFromPath(pathname: string): string | null {
    const match = pathname.match(/^\/s\/([^/]+)\/?$/);
    return match ? match[1] : null;
}