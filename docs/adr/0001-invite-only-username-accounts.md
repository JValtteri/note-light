# Invite-only username accounts

Status: accepted

Note Light is self-hosted and has no email infrastructure, so a **User** is a username and password, created only by redeeming a single-use **Invite** link that expires after 7 days and is minted by an **Admin**. Admins are not created by invites: when the server starts with no admin, it prints a one-time setup link, and starting it with `-recover-admin` prints a one-time password-reset link for the oldest existing admin when the sole admin is locked out. Roles are `admin` and `user`; the inherited `staff` role is removed, and **Guest** is simply the signed-out state.

Invite and reset tokens are stored hashed because they grant account access. Share tokens are not (see the sharing ADR). Invite and reset links are therefore shown once at creation; losing one means minting another.

## Considered options

- **Open registration** — rejected: a public instance would accumulate unwanted accounts.
- **Email + password with verification and self-service reset** — rejected: deliverability and mail infrastructure outweigh the benefit for a personal instance.
- **Admin sets an initial password and tells the user** — rejected: credentials travel through chat and are rarely changed.

## Consequences

- Password recovery is admin-assisted except through the startup recovery flag; there is no self-service "forgot password".
- The first admin is created through a setup link printed to the server log, so a fresh deployment needs log access.
- Deleting the last admin is allowed; the instance has no admin until the next restart, which prints a fresh setup link.
