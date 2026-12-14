# 06: Self-service password change and User deletion

**What to build:** A signed-in User can change their password from the account view and delete their own User after confirming with the current password. A password change invalidates all of that User's other sessions and rotates the current one. Self-deletion hard-deletes the User, cascades, and returns the app to the signed-out state. Admin deletion is already covered by ticket 05.

**Blocked by:** 05 — Admin User directory, roles and deletion.

**Status:** ready-for-agent

- [ ] The password-change endpoint validates the current password, enforces the 4–120 character rule, rotates the current session and invalidates all other sessions, and returns a new cookie.
- [ ] The account-deletion endpoint requires the current password, hard-deletes the User, cascades, and returns success; the client clears its auth state and closes the account view.
- [ ] The account view has change-password and delete-account sections with confirmation, validation and error display.
- [ ] Tests cover session rotation and invalidation, wrong current password, validation failure, and cascade deletion.
- [ ] New UI strings are added to all three locales.

Notes: the client must not keep a stale signed-in state after self-deletion. Share links owned by the deleted User die as part of the cascade.
