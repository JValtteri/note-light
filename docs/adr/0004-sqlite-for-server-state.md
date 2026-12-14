# SQLite is the server's source of truth

Status: accepted

Accounts, sessions, invites, notes, note revisions and shares live in a single SQLite database in WAL mode under the bind-mounted `./db/` directory. The driver is pure Go (`modernc.org/sqlite`) so `CGO_ENABLED=0` and the scratch-based container stay. Schema changes are versioned with `PRAGMA user_version` and applied as sequential migrations at startup.

The old configuration hinted at a gob snapshot (`DB_FILE_NAME: "./db/db.gob"`) and a `server/notes/` directory, but neither was ever implemented. A whole-file snapshot is a poor fit for revision checks, single-use invite redemption and cascading deletes, and a crash mid-write can corrupt the only copy.

## Considered options

- **Whole-file gob or JSON snapshots** — rejected: corrupted on interruption, rewrites everything, no transactional uniqueness.
- **bbolt or another embedded key-value store** — rejected: the model is relational and the unique constraints and cascades would be hand-rolled.
- **PostgreSQL or another external database** — rejected: an extra service to operate for a single-container self-hosted app.
- **Per-note files** — rejected: cross-note operations (user deletion, share revocation) become multi-file consistency problems.

## Consequences

- The server runs as a single instance; horizontal scaling is out of scope.
- Backups must copy the database safely (SQLite backup API or a stopped container), not copy the file while writes are in flight.
- The backend gains its first external dependency and its `go.sum` stops being empty.
- The `./db/` bind mount must be writable by the container user, and the obsolete `/app/server/notes/` mount is removed.
