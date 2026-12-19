import { describe, expect, test } from '@jest/globals';

import {
    CONFLICT_LOCAL_MARKER,
    CONFLICT_SEPARATOR,
    CONFLICT_SERVER_MARKER,
    hasUnresolvedConflictMarkers,
    threeWayMerge,
    tokenizeWords,
} from './merge';

describe("tokenizeWords", () => {
    test("attaches trailing whitespace to the preceding token", () => {
        expect(tokenizeWords("hello world")).toEqual(["hello ", "world"]);
        expect(tokenizeWords("a  b")).toEqual(["a  ", "b"]);
    });

    test("keeps leading whitespace as its own token", () => {
        expect(tokenizeWords("  hello world")).toEqual(["  ", "hello ", "world"]);
    });

    test("handles empty and whitespace-only text", () => {
        expect(tokenizeWords("")).toEqual([]);
        expect(tokenizeWords("  \n ")).toEqual(["  \n "]);
    });

    test("round-trips: tokens joined reproduce the original text", () => {
        for (const text of ["", "a", "a b", "  a  b  ", "line1\nline2\n", "x\ty z"]) {
            expect(tokenizeWords(text).join("")).toBe(text);
        }
    });
});

describe("threeWayMerge fixtures", () => {
    test("disjoint edits merge cleanly", () => {
        // Local edits the middle word; the server appends at the end.
        const merged = threeWayMerge("hello world foo", "hello earth foo", "hello world foo bar");
        expect(merged).toBe("hello earth foo bar");
        expect(hasUnresolvedConflictMarkers(merged)).toBe(false);
    });

    test("disjoint edits on separate lines merge cleanly", () => {
        const base = "line one\nline two\nline three";
        const local = "LINE one\nline two\nline three";
        const server = "line one\nline two\nLINE three";
        const merged = threeWayMerge(base, local, server);
        expect(merged).toBe("LINE one\nline two\nLINE three");
    });

    test("appends to the same line from both sides conflict", () => {
        const merged = threeWayMerge("a b", "a b x", "a b y");
        expect(merged).toBe(`a \n${CONFLICT_LOCAL_MARKER}\nb x\n${CONFLICT_SEPARATOR}\nb y\n${CONFLICT_SERVER_MARKER}`);
        expect(hasUnresolvedConflictMarkers(merged)).toBe(true);
    });

    test("same-word edits from both sides conflict", () => {
        const merged = threeWayMerge("the cat sat", "the bat sat", "the car sat");
        expect(merged).toBe(`the \n${CONFLICT_LOCAL_MARKER}\nbat \n${CONFLICT_SEPARATOR}\ncar \n${CONFLICT_SERVER_MARKER}\nsat`);
        expect(hasUnresolvedConflictMarkers(merged)).toBe(true);
    });

    test("one-sided deletion merges cleanly with a server-side append", () => {
        const merged = threeWayMerge("alpha beta gamma", "alpha gamma", "alpha beta gamma delta");
        expect(merged).toBe("alpha gamma delta");
        expect(hasUnresolvedConflictMarkers(merged)).toBe(false);
    });

    test("one-sided deletion against a same-word edit conflicts", () => {
        // Local deletes the middle word; the server edits that same word.
        const merged = threeWayMerge("a b c", "a c", "a B c");
        expect(hasUnresolvedConflictMarkers(merged)).toBe(true);
        expect(merged).toContain("<<<<<<< local");
        expect(merged).toContain(">>>>>>> server");
    });

    test("one-sided deletion with unchanged server keeps the local text", () => {
        expect(threeWayMerge("a b c", "a c", "a b c")).toBe("a c");
    });

    test("whitespace-only local change is preserved", () => {
        // Server unchanged (fast path); the extra space survives as its own token.
        expect(threeWayMerge("a b", "a  b", "a b")).toBe("a  b");
        // Both sides made the identical change: clean result, no markers.
        expect(threeWayMerge("a b", "a  b", "a  b")).toBe("a  b");
    });

    test("empty note merges", () => {
        expect(threeWayMerge("", "", "")).toBe("");
        expect(threeWayMerge("", "x", "")).toBe("x");
        expect(threeWayMerge("", "", "y")).toBe("y");
    });

    test("both sides filling an empty note conflict", () => {
        const merged = threeWayMerge("", "a", "b");
        expect(merged).toBe(`${CONFLICT_LOCAL_MARKER}\na\n${CONFLICT_SEPARATOR}\nb\n${CONFLICT_SERVER_MARKER}`);
    });

    test("merge does not depend on argument order for clean cases", () => {
        // Symmetric clean result when both sides made the same disjoint-style change.
        expect(threeWayMerge("a b c", "A b c", "a b c")).toBe("A b c");
        expect(threeWayMerge("a b c", "a b c", "A b c")).toBe("A b c");
    });
});

describe("hasUnresolvedConflictMarkers", () => {
    test("detects the design marker format", () => {
        const text = `before\n${CONFLICT_LOCAL_MARKER}\nlocal side\n${CONFLICT_SEPARATOR}\nserver side\n${CONFLICT_SERVER_MARKER}\nafter`;
        expect(hasUnresolvedConflictMarkers(text)).toBe(true);
    });

    test("plain text has no markers", () => {
        expect(hasUnresolvedConflictMarkers("just a note\nwith lines")).toBe(false);
        expect(hasUnresolvedConflictMarkers("")).toBe(false);
    });

    test("markers must start the line", () => {
        expect(hasUnresolvedConflictMarkers("text <<<<<<< local inline")).toBe(false);
        expect(hasUnresolvedConflictMarkers("=======")).toBe(true);
        expect(hasUnresolvedConflictMarkers("========\n>>>>>>>>>")).toBe(true);
    });
});