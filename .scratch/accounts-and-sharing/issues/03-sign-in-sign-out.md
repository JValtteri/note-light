# 03: Password sign-in and sign-out

**What to build:** A User can sign in with their Username and password and sign out again. The login dialog handles login only; the inline sign-up path and "New account" checkbox are removed. Login always rotates the session, logout deletes it, and the title bar shows the Username and Admin badge with working login/logout controls. Session resume calls the session endpoint and never reads or writes the session cookie from JavaScript. Failed logins use one generic message.

**Blocked by:** 02 — First Admin via Setup link.

**Status:** ready-for-agent

- [ ] `POST /api/auth/login` returns the User and expiry with a session cookie, rotates the session on every login, and returns a generic invalid-credentials message; it is rate-limited.
- [ ] `POST /api/auth/logout` returns 204 and deletes the session; the title-bar logout action works.
- [ ] The client no longer reads or writes `sessionKey`; cookie helpers are removed if nothing else needs them.
- [ ] The login dialog has no registration path; it points invitees at the invite flow that ticket 04 adds.
- [ ] The title bar shows the Username, Admin badge, and enabled login/logout controls; the note list refreshes after login.
- [ ] Expired sessions are pruned at startup and on login; tests cover session rotation, expiry, logout, and generic login errors.
- [ ] First load with an old or invalid cookie returns 401 without showing an error popup.

Notes: logout purge of Online notes is ticket 12; this ticket only removes the session.
