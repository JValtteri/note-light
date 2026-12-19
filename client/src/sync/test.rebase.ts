/** @jest-environment jsdom */
import { afterEach, describe, expect, test } from '@jest/globals';

// Polyfill for jsdom test env where TextEncoder may be missing.
declare const require: (id: string) => any; // eslint-disable-line @typescript-eslint/no-explicit-any
const nodeUtil = require("util");
const g = globalThis as any; // eslint-disable-line @typescript-eslint/no-explicit-any
if (!g.TextEncoder) g.TextEncoder = nodeUtil.TextEncoder;
if (!g.TextDecoder) g.TextDecoder = nodeUtil.TextDecoder;

import { loadNoteById } from '../api/local';
import { readNoteIndex } from '../api/online';
import { decideRebase, keepLocalCopyOnMergeFailure } from './rebase';

afterEach(() => {
    localStorage.clear();
});

describe("decideRebase", () => {
    test("local equals base adopts the server text", () => {
        const outcome = decideRebase("base text", "base text", "server text");
        expect(outcome.kind).toBe("adopt-server");
        expect(outcome.text).toBe("server text");
    });

    test("server equals base pushes the local text", () => {
        const outcome = decideRebase("base text", "local text", "base text");
        expect(outcome.kind).toBe("push-local");
        expect(outcome.text).toBe("local text");
    });

    test("disjoint edits merge cleanly", () => {
        const outcome = decideRebase("hello world foo", "hello earth foo", "hello world foo bar");
        expect(outcome.kind).toBe("merged");
        expect(outcome.conflict).toBe(false);
        expect(outcome.text).toBe("hello earth foo bar");
    });

    test("overlapping edits merge with markers and report conflict", () => {
        const outcome = decideRebase("the cat sat", "the bat sat", "the car sat");
        expect(outcome.kind).toBe("merged");
        expect(outcome.conflict).toBe(true);
        expect(outcome.text).toContain("<<<<<<< local");
        expect(outcome.text).toContain("=======");
        expect(outcome.text).toContain(">>>>>>> server");
    });

    test("all versions equal adopts the server text", () => {
        const outcome = decideRebase("same", "same", "same");
        expect(outcome.kind).toBe("adopt-server");
        expect(outcome.text).toBe("same");
    });
});

describe("keepLocalCopyOnMergeFailure", () => {
    test("preserves the local text as a Local note and indexes it", () => {
        const id = keepLocalCopyOnMergeFailure("precious local text");
        expect(id.startsWith("L")).toBe(true);
        expect(loadNoteById(id).Note).toBe("precious local text");
        expect(readNoteIndex()).toContain(id);
    });

    test("does not clobber an occupied Local note id", () => {
        const first = keepLocalCopyOnMergeFailure("first copy");
        const second = keepLocalCopyOnMergeFailure("second copy");
        expect(second).not.toBe(first);
        expect(loadNoteById(first).Note).toBe("first copy");
        expect(loadNoteById(second).Note).toBe("second copy");
    });
});