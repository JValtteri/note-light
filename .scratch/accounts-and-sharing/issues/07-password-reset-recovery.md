# 07: Password reset links and admin recovery

**What to build:** An Admin can mint a one-hour single-use Password reset link for a User, shown once. Opening `/reset/<token>` lets the User set a new password; success invalidates all of that User's sessions and does not sign them in, and a validation failure does not consume the token. Starting the server with `-recover-admin` mints a one-hour reset link for the oldest Admin when one exists; when no Admin exists it behaves like a normal startup and prints a Setup link. There is no self-service "forgot password".

**Blocked by:** 06 — Self-service password change and User deletion.

**Status:** ready-for-agent

- [ ] Reset tokens are 256-bit, stored hashed, expire after one hour, and are single-use; the admin UI never exposes a stored token.
- [ ] The reset endpoint validates the new password, updates the hash, invalidates all of that User's sessions, and does not log the User in; a failed validation leaves the token usable.
- [ ] Reset redemption is rate-limited like login.
- [ ] `/reset/<token>` is served as an SPA route with invalid, expired and used states.
- [ ] `-recover-admin` matches the design: reset link for the oldest Admin when one exists, otherwise normal startup with a Setup link; only the URL is logged.
- [ ] The admin Users tab exposes the reset-link action and shows the link once.
- [ ] Tests cover single-use, expiry, session invalidation, validation failure, recovery-flag behavior, and rate limiting.
- [ ] New UI strings are added to all three locales.

Notes: the reset flow reuses the password validation and session-invalidation behavior from ticket 06.
