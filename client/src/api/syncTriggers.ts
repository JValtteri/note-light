export type SyncTriggerTarget = {
    addEventListener: (type: string, listener: () => void) => void;
    removeEventListener: (type: string, listener: () => void) => void;
};

export type SyncTriggerDocument = {
    visibilityState?: string;
    addEventListener: (type: string, listener: () => void) => void;
    removeEventListener: (type: string, listener: () => void) => void;
};

export function installSyncTriggers(opts: {
    windowTarget: SyncTriggerTarget;
    documentTarget: SyncTriggerDocument;
    onTrigger: () => void;
}): () => void {
    const onVisible = () => {
        if (opts.documentTarget.visibilityState === "visible") {
            opts.onTrigger();
        }
    };
    const onFocus = () => { opts.onTrigger(); };
    const onOnline = () => { opts.onTrigger(); };

    opts.windowTarget.addEventListener("focus", onFocus);
    opts.documentTarget.addEventListener("visibilitychange", onVisible);
    opts.windowTarget.addEventListener("online", onOnline);

    return () => {
        opts.windowTarget.removeEventListener("focus", onFocus);
        opts.documentTarget.removeEventListener("visibilitychange", onVisible);
        opts.windowTarget.removeEventListener("online", onOnline);
    };
}
