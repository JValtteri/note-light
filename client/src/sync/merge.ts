// Word-level three-way merge (diff3) for note text. Ticket 10.
//
// Tokens are non-whitespace runs with their trailing whitespace attached, so
// formatting survives a merge: a kept word carries its spacing with it. Leading
// whitespace becomes its own token. The merge aligns base->local and
// base->server with an LCS, groups the changed regions into clusters, and emits
// unchanged text, one side's replacement, or conflict markers where both sides
// overlap. Conflict markers use the design's format and are placed on their own
// lines so they stay detectable while the user resolves them.

export const CONFLICT_LOCAL_MARKER = "<<<<<<< local";
export const CONFLICT_SEPARATOR = "=======";
export const CONFLICT_SERVER_MARKER = ">>>>>>> server";

// Guard against pathological inputs: an LCS table larger than this throws so the
// caller's merge-failure fallback (local note + adopt server) kicks in instead
// of freezing the tab.
const MAX_LCS_CELLS = 16_000_000;

// Token = non-whitespace run + trailing whitespace; leading whitespace is its
// own token. Joining the tokens reproduces the original text exactly.
export function tokenizeWords(text: string): string[] {
    return text.match(/\s+|\S+\s*/g) ?? [];
}

// Detects unresolved conflict markers with lenient line-start checks: a save
// warns while any of them remain, they are ordinary editable text otherwise.
export function hasUnresolvedConflictMarkers(text: string): boolean {
    return text.split("\n").some((line) => /^<{7}/.test(line) || /^={7}/.test(line) || /^>{7}/.test(line));
}

interface Hunk {
    baseStart: number;
    baseEnd: number;
    replacement: string[];
}

type Side = "local" | "server";

interface TaggedHunk extends Hunk {
    side: Side;
}

interface Cluster {
    start: number;
    end: number;
    hunks: TaggedHunk[];
}

// LCS alignment of a (base) and b (other) as base index -> other index.
function lcsMatch(a: string[], b: string[]): Map<number, number> {
    const n = a.length;
    const m = b.length;
    if ((n + 1) * (m + 1) > MAX_LCS_CELLS) {
        throw new Error("merge input too large for word-level diff3");
    }
    const width = m + 1;
    const dp = new Uint32Array((n + 1) * width);
    for (let i = n - 1; i >= 0; i--) {
        for (let j = m - 1; j >= 0; j--) {
            if (a[i] === b[j]) {
                dp[i * width + j] = dp[(i + 1) * width + j + 1] + 1;
            } else {
                dp[i * width + j] = Math.max(dp[(i + 1) * width + j], dp[i * width + j + 1]);
            }
        }
    }
    const match = new Map<number, number>();
    let i = 0;
    let j = 0;
    while (i < n && j < m) {
        if (a[i] === b[j]) {
            match.set(i, j);
            i++;
            j++;
        } else if (dp[(i + 1) * width + j] >= dp[i * width + j + 1]) {
            i++;
        } else {
            j++;
        }
    }
    return match;
}

// Changed regions of `other` relative to the base, expressed as half-open base
// index ranges. Insertions are empty ranges at their position.
function hunksFromMatch(match: Map<number, number>, nBase: number, other: string[]): Hunk[] {
    const hunks: Hunk[] = [];
    let prevBase = -1;
    let prevOther = -1;
    for (const [i, j] of match) {
        if (i - prevBase - 1 > 0 || j - prevOther - 1 > 0) {
            hunks.push({ baseStart: prevBase + 1, baseEnd: i, replacement: other.slice(prevOther + 1, j) });
        }
        prevBase = i;
        prevOther = j;
    }
    if (prevBase < nBase - 1 || prevOther < other.length - 1) {
        hunks.push({ baseStart: prevBase + 1, baseEnd: nBase, replacement: other.slice(prevOther + 1) });
    }
    return hunks;
}

function rangesOverlap(a: TaggedHunk, b: TaggedHunk): boolean {
    if (a.baseStart === a.baseEnd && b.baseStart === b.baseEnd) {
        // Two insertions at the same position conflict only if identical content
        // is not guaranteed; different content is ambiguous ordering.
        return a.baseStart === b.baseStart;
    }
    return a.baseStart < b.baseEnd && b.baseStart < a.baseEnd;
}

// Groups changed regions into clusters: one cluster per overlapping chain.
// Hunks arrive sorted by position; a hunk joins every cluster it overlaps with,
// merging those clusters together, so transitively overlapping regions end up in
// one cluster.
function clusterHunks(hunks: TaggedHunk[]): Cluster[] {
    const sorted = [...hunks].sort(
        (a, b) => a.baseStart - b.baseStart || a.baseEnd - b.baseEnd || (a.side === b.side ? 0 : a.side === "local" ? -1 : 1),
    );
    const clusters: Cluster[] = [];
    for (const hunk of sorted) {
        const overlapping = clusters.filter((cluster) =>
            cluster.hunks.some((existing) => rangesOverlap(existing, hunk)),
        );
        if (overlapping.length === 0) {
            clusters.push({ start: hunk.baseStart, end: hunk.baseEnd, hunks: [hunk] });
            continue;
        }
        const target = overlapping[0];
        target.hunks.push(hunk);
        target.end = Math.max(target.end, hunk.baseEnd);
        for (const other of overlapping.slice(1)) {
            target.hunks.push(...other.hunks);
            clusters.splice(clusters.indexOf(other), 1);
        }
    }
    return clusters;
}

// Rebuilds each side's version of a cluster's base range: tokens the side kept
// plus the side's replacements. Used to render conflict marker content.
function sideVersion(baseTokens: string[], start: number, end: number, hunks: TaggedHunk[], side: Side): string {
    const parts: string[] = [];
    let pos = start;
    for (const hunk of hunks) {
        if (hunk.side !== side) continue;
        if (hunk.baseStart > pos) {
            parts.push(...baseTokens.slice(pos, hunk.baseStart));
        }
        parts.push(...hunk.replacement);
        pos = Math.max(pos, hunk.baseEnd);
    }
    if (pos < end) {
        parts.push(...baseTokens.slice(pos, end));
    }
    return parts.join("");
}

// Renders a cluster: a conflict cluster shows each side's full version of the
// base region (kept base tokens included) between markers; a clean cluster shows
// the single side's replacements. Markers sit on their own lines so they stay
// detectable while the user resolves them.
function renderCluster(baseTokens: string[], cluster: Cluster): string {
    const hasLocal = cluster.hunks.some((h) => h.side === "local");
    const hasServer = cluster.hunks.some((h) => h.side === "server");
    if (hasLocal && hasServer) {
        const local = sideVersion(baseTokens, cluster.start, cluster.end, cluster.hunks, "local");
        const server = sideVersion(baseTokens, cluster.start, cluster.end, cluster.hunks, "server");
        if (local === server) return local;
        return `${CONFLICT_LOCAL_MARKER}\n${local}\n${CONFLICT_SEPARATOR}\n${server}\n${CONFLICT_SERVER_MARKER}`;
    }
    return cluster.hunks
        .slice()
        .sort((a, b) => a.baseStart - b.baseStart)
        .map((h) => h.replacement.join(""))
        .join("");
}

// Walks the base positions, emitting unchanged tokens and cluster replacements.
// Conflict clusters are line-aligned: markers always sit on their own lines so
// they stay detectable and editable.
function applyHunks(baseTokens: string[], clusters: Cluster[]): string {
    const parts: string[] = [];
    let pos = 0;
    let ci = 0;
    while (pos <= baseTokens.length) {
        const cluster = ci < clusters.length ? clusters[ci] : undefined;
        if (cluster && cluster.start === pos) {
            const rendered = renderCluster(baseTokens, cluster);
            if (rendered.startsWith(CONFLICT_LOCAL_MARKER)) {
                // Line-align the marker block: markers must start a line to stay
                // detectable while the user resolves them.
                if (parts.length > 0 && !parts[parts.length - 1].endsWith("\n")) {
                    parts.push("\n");
                }
                parts.push(rendered);
                const moreFollows = cluster.end < baseTokens.length || ci + 1 < clusters.length;
                if (moreFollows) {
                    parts.push("\n");
                }
            } else {
                parts.push(rendered);
            }
            pos = Math.max(pos, cluster.end);
            ci++;
            continue;
        }
        if (cluster && cluster.start > pos) {
            parts.push(baseTokens[pos]);
            pos++;
            continue;
        }
        while (pos < baseTokens.length) {
            parts.push(baseTokens[pos]);
            pos++;
        }
        break;
    }
    return parts.join("");
}

export function threeWayMerge(base: string, local: string, server: string): string {
    if (local === base) return server;
    if (server === base) return local;
    if (local === server) return local;
    const baseTokens = tokenizeWords(base);
    const localTokens = tokenizeWords(local);
    const serverTokens = tokenizeWords(server);
    const localHunks = hunksFromMatch(lcsMatch(baseTokens, localTokens), baseTokens.length, localTokens);
    const serverHunks = hunksFromMatch(lcsMatch(baseTokens, serverTokens), baseTokens.length, serverTokens);
    const tagged: TaggedHunk[] = [
        ...localHunks.map((h) => ({ ...h, side: "local" as Side })),
        ...serverHunks.map((h) => ({ ...h, side: "server" as Side })),
    ];
    return applyHunks(baseTokens, clusterHunks(tagged));
}