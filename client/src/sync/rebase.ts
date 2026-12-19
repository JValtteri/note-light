// Word-level rebase decision seam (ticket 10). decideRebase is the pure
// three-way decision used by both the push path (api/notes.ts) and the pull
// path (api/sync.ts); rebaseWithFallback adds the design's merge-failure
// fallback: the local text is kept as a Local note so nothing is lost, then the
// server version is adopted for the online record.
import { saveLocalNote } from "../api/local";
import { getLocalStorage } from "../utils/local_storage";
import { posixNow } from "../utils/utils";
import { hasUnresolvedConflictMarkers, threeWayMerge } from "./merge";

export type RebaseKind = "adopt-server" | "push-local" | "merged";

export interface RebaseOutcome {
    kind: RebaseKind;
    text: string;
    conflict: boolean;
}

export function decideRebase(baseText: string, localText: string, serverText: string): RebaseOutcome {
    if (localText === baseText) return { kind: "adopt-server", text: serverText, conflict: false };
    if (serverText === baseText) return { kind: "push-local", text: localText, conflict: false };
    const merged = threeWayMerge(baseText, localText, serverText);
    return { kind: "merged", text: merged, conflict: hasUnresolvedConflictMarkers(merged) };
}

// Merge-throw fallback: preserve the local text as a Local note. Local note ids
// are L<seconds>; scan forward until one is free so an existing note is never
// clobbered.
export function keepLocalCopyOnMergeFailure(localText: string): string {
    let seconds = Math.floor(posixNow());
    for (let attempt = 0; attempt < 1000; attempt++) {
        if (!getLocalStorage(`L${seconds}`)) {
            return saveLocalNote(localText, seconds);
        }
        seconds += 1;
    }
    // A thousand consecutive seconds are all occupied: fall through rather than
    // lose the local text.
    return saveLocalNote(localText, seconds);
}

// decideRebase with the merge-failure fallback: if the word-level merge throws
// (e.g. input beyond the LCS guard), the local text survives as a Local note
// and the server version is adopted.
export function rebaseWithFallback(baseText: string, localText: string, serverText: string): RebaseOutcome {
    try {
        return decideRebase(baseText, localText, serverText);
    } catch (error) {
        console.warn("word-level merge failed; keeping local copy and adopting server version", error);
        keepLocalCopyOnMergeFailure(localText);
        return { kind: "adopt-server", text: serverText, conflict: false };
    }
}
