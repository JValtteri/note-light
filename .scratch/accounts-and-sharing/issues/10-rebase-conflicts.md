# 10: Three-way rebase and Conflict markers

**What to build:** When a push loses the revision race, the client reconciles with a word-level three-way rebase instead of overwriting or failing. If local text is unchanged, adopt the server text. If the server text is unchanged, push the local text. Otherwise tokenize all three versions into words with trailing whitespace and run a word-level diff3. A clean merge replaces the local text and pushes against the new revision, retrying up to three times before leaving the note dirty and `Offline`. Overlapping edits keep the merged text with visible markers, update the base to the server version, set dirty and conflict, and do not push. If the merge throws, keep the local text as a Local note and adopt the server version for the online record so nothing is lost.

**Blocked by:** 09 — Online note Sync across devices.

**Status:** ready-for-agent

- [ ] The merge module uses token arrays that keep whitespace with the preceding token, so formatting survives a merge.
- [ ] Unit fixtures pin disjoint edits, appends to the same line, same-word edits that conflict, one-sided deletions, whitespace-only changes, and an empty note.
- [ ] A 409 triggers the rebase and retries; a clean merge pushes automatically, up to three attempts.
- [ ] Overlapping edits produce markers in the note text and set the `Conflict` badge; no conflict copies are created.
- [ ] Markers use the design's format:

  ```
  <<<<<<< local
  ...
  =======
  ...
  >>>>>>> server
  ```

- [ ] Conflict markers are ordinary editable text; saving warns while unresolved markers remain and retries the push against the current revision.
- [ ] A thrown merge preserves the local text as a Local note and adopts the server version online.
- [ ] Push serialization per note still holds across rebases.
- [ ] New UI strings are added to all three locales.
