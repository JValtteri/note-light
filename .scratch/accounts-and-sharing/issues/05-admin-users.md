# 05: Admin User directory, roles and deletion

**What to build:** An Admin can list Users with their Username, role, creation date, note count and share count; change a role between `admin` and `user`; and delete a User. Admin status never grants access to another User's note text. Deleting a User cascades to their notes, shares, sessions, password resets and created Invites, and kills their Share links. Deleting or demoting the last Admin is allowed: the instance stays adminless until the next restart, which prints a Setup link again. Add the Users tab to the admin panel.

**Blocked by:** 04 — Invite-only User registration.

**Status:** ready-for-agent

- [ ] The admin user list returns the fields above, with correct counts once notes and shares exist, and never includes note text.
- [ ] Role changes validate `admin`/`user` and are Admin-only.
- [ ] Deleting a User hard-deletes the row and cascades to notes, shares, sessions, resets and created Invites; the deleted User's sessions stop working and Share links die.
- [ ] Last-Admin deletion and demotion are allowed; the server logs a warning but does not print a Setup link mid-run.
- [ ] The Users tab lists, filters/sorts, changes role with confirmation, and deletes with confirmation.
- [ ] Tests cover admin-only enforcement, cascade deletes, last-Admin behavior, and that an Admin cannot fetch another User's note.
- [ ] New UI strings are added to all three locales.

Notes: note and share counts read from the v1 tables created in ticket 02; they are zero until the Online note and sharing slices land.
