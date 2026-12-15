/** @jest-environment jsdom */
import { describe, expect, test } from '@jest/globals';

import { installSyncTriggers } from './syncTriggers';

class FakeTarget {
    private listeners = new Map<string, Set<() => void>>();
    visibilityState: string = "hidden";
    addEventListener(type: string, listener: () => void) {
        const set = this.listeners.get(type) ?? new Set();
        set.add(listener);
        this.listeners.set(type, set);
    }
    removeEventListener(type: string, listener: () => void) {
        this.listeners.get(type)?.delete(listener);
    }
    fire(type: string) {
        for (const listener of [...(this.listeners.get(type) ?? [])]) listener();
    }
    count(type: string): number {
        return this.listeners.get(type)?.size ?? 0;
    }
}

describe("installSyncTriggers", () => {
    test("fires on focus, visible visibility change, and online", () => {
        const win = new FakeTarget();
        const doc = new FakeTarget();
        let calls = 0;
        const cleanup = installSyncTriggers({ windowTarget: win, documentTarget: doc, onTrigger: () => { calls++; } });

        win.fire("focus");
        expect(calls).toBe(1);

        doc.visibilityState = "hidden";
        doc.fire("visibilitychange");
        expect(calls).toBe(1);

        doc.visibilityState = "visible";
        doc.fire("visibilitychange");
        expect(calls).toBe(2);

        win.fire("online");
        expect(calls).toBe(3);

        cleanup();
        win.fire("focus");
        win.fire("online");
        doc.visibilityState = "visible";
        doc.fire("visibilitychange");
        expect(calls).toBe(3);
    });
});
