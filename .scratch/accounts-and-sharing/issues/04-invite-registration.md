# 04: Invite-only User registration

**What to build:** An Admin mints a single-use Invite that expires after seven days, sees pending Invites with their creation time, expiry and creator, and can revoke one. The token is shown once as a link. An invitee opens `/invite/<token>`, chooses a Username and password, becomes a `user`, and is signed in. Redemption checks that the Invite is unused and unexpired and creates the User in one transaction; a Username collision aborts without consuming the Invite. This ticket introduces the admin panel shell with an Invites tab.

**Blocked by:** 03 — Password sign-in and sign-out.

**Status:** ready-for-agent

- [ ] Invite tokens are 256-bit, stored hashed, single-use, expire after seven days, and are revocable; the admin list never returns a token.
- [ ] Admin-only endpoints mint, list and revoke Invites; non-admins are forbidden; redemption is rate-limited like login.
- [ ] Registration atomically checks the Invite, creates the User with role `user`, marks the Invite used, and starts a session; a Username collision leaves the Invite unused.
- [ ] `/invite/<token>` is served as an SPA route with a registration form, validation errors, and clear expired/used/invalid states; success signs the new User in.
- [ ] The admin panel shell renders only for Admins and includes an Invites tab; the link is shown once with a copy action.
- [ ] Tests cover single-use, expiry, revocation, collision rollback, and admin-only enforcement.
- [ ] New UI strings are added to all three locales.

Notes: the admin panel will gain Users and Shares tabs in later tickets. Keep the panel structure ready for them without implementing empty tabs.
