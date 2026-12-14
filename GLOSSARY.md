# Note Light

Note Light is a fast, local-first notetaking web app. A note can live only in one browser, sync to a self-hosted server under a **User**, or be shared read-only through an unguessable URL.

## Language

### Accounts

**User**:
A person with a login identity on a Note Light server, identified by a **Username** and protected by a password.
_Avoid_: account, client, member

**Username**:
The unique login name of a **User**.
_Avoid_: email, handle, login

**Admin**:
A **User** who can manage accounts, **Invites**, password resets and **Share links**.
_Avoid_: staff, superuser, owner

**Guest**:
A visitor without a **User** account, who can hold **Local notes** only.
_Avoid_: anonymous user, visitor

**Invite**:
A single-use, expiring permission to create one **User**.
_Avoid_: invitation, signup code, referral link

**Setup link**:
A single-use URL printed to the server log that creates an **Admin** when no admin exists.
_Avoid_: install link, bootstrap password

**Password reset**:
A single-use, expiring link that lets a **User** set a new password.
_Avoid_: forgot password, recovery email

### Notes

**Local note**:
A note that exists only in one browser's storage and has no server copy.
_Avoid_: offline note, draft, cache

**Online note**:
A note with a server copy owned by a **User**; it keeps a local copy and syncs across that user's devices.
_Avoid_: cloud note, server note, synced note

**Shared note**:
An **Online note** whose owner has created a **Share link**.
_Avoid_: public note, published note

**Share link**:
A secret URL that lets anyone view a **Shared note** without signing in.
_Avoid_: public link, permalink, share URL

**Promotion**:
The explicit act of turning a **Local note** into an **Online note**.
_Avoid_: upload, cloud save

**Save on server**:
The action on a **Local note** that performs a **Promotion**; when the share tickbox is set, it also creates the **Share link** in the same step.
_Avoid_: upload, sync now, save online

**Unlink**:
The explicit act of turning an **Online note** back into a **Local note**, deleting its server copy and **Share link**.
_Avoid_: unsync, download

**Sync**:
Reconciliation between an **Online note**'s local copy and its server copy.
_Avoid_: backup, upload

**Conflict**:
A **Sync** outcome where concurrent edits overlap and cannot merge automatically; the **User** must resolve it.
_Avoid_: clash, merge error
