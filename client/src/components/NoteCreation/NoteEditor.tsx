import "./NoteEditor.css";

import { useEffect, useState } from "react";
import { useSignals } from "@preact/signals-react/runtime";
import { signal, type Signal } from "@preact/signals-react";

import { posixToDateAndTime, posixNow } from "../../utils/utils";
import type { NoteResponse } from "../../api/api";
import { loadDetails } from "../common/utils";
import { useTranslation } from "../../context/TranslationContext";

import Frame from "../common/Frame/Frame";
import Popup from "../Popup/Popup";
import { editLocalNote, loadNoteById, removeLocalRecord, saveLocalNote } from "../../api/local";
import { promoteLocalNoteToServer, saveOnlineNoteToServer } from "../../api/notes";
import { addToNoteIndex, loadOnlineNote, msToSeconds, saveOnlineNote, secondsToMs } from "../../api/online";
import { ApiError } from "../../api/client";
import { pullNotesFromServer } from "../../api/sync";
import { hasUnresolvedConflictMarkers } from "../../sync/merge";


const loadingEvents = signal(false);

interface Props {
    show: Signal<{noteID: string, view: string}>;
    user: Signal<{username: string, loggedIn: boolean, role: string}>;
    update: ()=>Promise<void>
}

function NoteEditor ({show, user, update}: Props) {
    useSignals();
    const {t} = useTranslation();

    // Input state information
    const [noteTitle, setNoteTitle] = useState("");
    const [createdDt, setCreatedDt] = useState(0);
    const [,   setModifiedDt]   = useState(0);
    const [noteText, setNoteText]   = useState("");

    // State info for editing event
    const [noteID, setnoteID]     = useState(show.value.noteID);
    const [noteDetails, setNoteDetails] = useState({
        Title: "",
        Note: "",
        DtCreated: 0,
        DtModified: 0,
    } as NoteResponse); // Makes sure no field is of undefined type

    // Dialog state information
    const [dialogText, setDialogText] = useState("---nothing---");
    const [confiramtionDialogVisible, setConfirmationDialogVisible] = useState(false);

    // Share tickbox. For a Local note, ticking turns the primary action into
    // "Save on server" (create + share in one request). For an Online note the
    // tickbox state is applied only when Save reaches the server (tri-state):
    // un-ticking deletes the token, re-ticking mints a new token (old URL stays
    // dead), leaving it unchanged keeps the current token.
    const [shareWithLink, setShareWithLink] = useState(false);
    const [initialShared, setInitialShared] = useState(false);

    // Named input elements
    const dateInput  = document.getElementById("date");
    const startInput = document.getElementById("start-time");
    const endInput   = document.getElementById("end-time");

    const loadDetailsHandler = loadDetails(show, loadingEvents, setNoteDetails);

    useEffect( () => {
        setnoteID(show.value.noteID);
        setShareWithLink(false);
        setInitialShared(false);
        if (show.value.noteID == "none") {
            clearForm();
        } else if (show.value.noteID[0] == "C") {
            // Online note: show its current sharing state; edits apply on Save.
            const online = loadOnlineNote(show.value.noteID);
            if (online) {
                setShareWithLink(online.shared);
                setInitialShared(online.shared);
                setNoteDetails(loadNoteById(show.value.noteID));
            } else {
                loadDetailsHandler();
            }
        } else if (show.value.noteID[0] == "L") {
            try {
                setNoteDetails(loadNoteById(show.value.noteID));
            } catch {
                // fall back to server fetch for online notes
                loadDetailsHandler();
            }
        } else {
            loadDetailsHandler();
        }
    }, [show.value])

    useEffect( () => {
        setnoteID(show.value.noteID);
        if (show.value.noteID != "none") {
            populateForm();
        }
    }, [noteDetails])


    useEffect( () => {
        populateForm();
    }, [show.value.noteID])

    const saveLocal = async (): Promise<string> => {
        if (noteID == "none") {
            const now = posixNow();
            const id = saveLocalNote(noteText, now);
            show.value = {"noteID": id, view: "editor"};
            setnoteID(id);
            setCreatedDt(now);
            setModifiedDt(now);
            await update();
            return id;
        }
        if (noteID.startsWith("L")) {
            editLocalNote(noteText, createdDt, noteID);
            setModifiedDt(posixNow());
            await update();
            return noteID;
        }
        // Online note: local save always happens, then push.
        const existing = loadOnlineNote(noteID);
        if (existing) {
            if (hasUnresolvedConflictMarkers(noteText)) {
                // Warning only: the save proceeds and the push retries against
                // the current revision; the user resolves markers as ordinary text.
                setDialogText(t("note.conflict-markers-present"));
                setConfirmationDialogVisible(true);
            }
            const next = {
                ...existing,
                text: noteText,
                modified_at: secondsToMs(posixNow()),
                dirty: true,
            };
            saveOnlineNote(next);
            setModifiedDt(msToSeconds(next.modified_at));

            // Ticket 14: tri-state share — omit when unchanged, true to share,
            // false to revoke. Un-ticking without saving never reaches here.
            const shareChange: boolean | undefined =
                shareWithLink === initialShared ? undefined : shareWithLink;
            const pushed = await saveOnlineNoteToServer(noteID, shareChange);
            if (!pushed.ok && pushed.kind === "offline") {
                // Keep dirty and mark offline (sync module owns badge).
                const current = loadOnlineNote(noteID);
                if (current) {
                    // Offline unshare: the link stays live until the save reaches
                    // the server, so keep the local record marked shared and warn.
                    if (shareChange === false) {
                        saveOnlineNote({ ...current, dirty: true, offline: true, shared: true });
                        setShareWithLink(true);
                        setDialogText(t("warning.share-stays-live"));
                        setConfirmationDialogVisible(true);
                    } else {
                        saveOnlineNote({ ...current, dirty: true, offline: true });
                    }
                }
            }
            if (!pushed.ok && pushed.kind === "conflict") {
                // Ticket 10: the rebase stored merged text with conflict markers
                // (dirty, conflict). Refresh the editor so the user can resolve
                // the markers as ordinary text and save again.
                const current = loadOnlineNote(noteID);
                if (current) {
                    setNoteText(current.text);
                    // Conflict response carries current server share state; reflect it.
                    setShareWithLink(current.shared);
                    setInitialShared(current.shared);
                }
            }
            if (pushed.ok) {
                setInitialShared(pushed.record.shared);
                setShareWithLink(pushed.record.shared);
                // Trigger: after a successful online-note save.
                try {
                    await pullNotesFromServer();
                } catch (error) {
                    console.warn("post-save sync failed", error);
                }
            }
            await update();
            return noteID;
        }
        return noteID;
    };

    const handleSave = () => {
        try {
            void saveLocal().catch((error: unknown) => {
                console.error(error);
                setDialogText(error instanceof Error ? error.message : String(error));
                setConfirmationDialogVisible(true);
            });
        } catch (error) {
            console.error(error);
            labelInputsAsWrong(dateInput, startInput, endInput);
        }
    };

    const handleSaveOnServer = async (share?: boolean) => {
        try {
            let localId = noteID;
            let createdSeconds = createdDt;
            if (noteID === "none") {
                createdSeconds = posixNow();
                localId = saveLocalNote(noteText, createdSeconds);
                setnoteID(localId);
                setCreatedDt(createdSeconds);
                setModifiedDt(createdSeconds);
                show.value = { noteID: localId, view: "editor" };
            } else if (localId.startsWith("L")) {
                createdSeconds = createdDt || posixNow();
                editLocalNote(noteText, createdSeconds, localId);
            } else {
                // Online note: the tickbox tri-state is applied by the ordinary
                // save path, which pushes {text, base_revision, share?} to the
                // server. Never silently drop the save.
                await saveLocal();
                return;
            }
            const createdAtMs = secondsToMs(createdSeconds);
            const promoted = await promoteLocalNoteToServer(localId, noteText, createdAtMs, share);
            if (!promoted.ok) {
                const message = promoted.error instanceof ApiError ? promoted.error.message : t("note.save-on-server-failed");
                setDialogText(message || t("note.save-on-server-failed"));
                setConfirmationDialogVisible(true);
                await update();
                return;
            }
            saveOnlineNote(promoted.record);
            addToNoteIndex(promoted.record.id);
            removeLocalRecord(localId);
            setnoteID(promoted.record.id);
            show.value = { noteID: promoted.record.id, view: "editor" };
            setNoteDetails(loadNoteById(promoted.record.id));
            await update();
        } catch (error) {
            console.error(error);
            setDialogText(t("note.save-on-server-failed"));
            setConfirmationDialogVisible(true);
        }
    };

    const clearForm = () => {
        setNoteTitle("");
        setNoteText("");
        setCreatedDt(0);
        setModifiedDt(0);
    };

    const populateForm = () => {
        setNoteTitle(noteDetails.Title);
        setNoteText(noteDetails.Note);
        if (noteID == "none") {
            setCreatedDt(posixNow());
            setModifiedDt(posixNow());
        } else {
            setCreatedDt(noteDetails.DtCreated);
            setModifiedDt(noteDetails.DtModified);
            console.log(`Loaded Set ${noteDetails.DtCreated}`)
        }
    };

    const canSaveOnServer = user.value.loggedIn && (noteID === "none" || noteID.startsWith("L"));
    const isOnlineNote = noteID.startsWith("C");

    return (
        <>
            <Frame className="NoteForm" hidden={show.value.view != "editor"}>
                {noteID != "none" && `${t("note.editing")} #${noteID}`}
                <div className="header">
                    <h3>{ `${noteTitle}` }</h3>
                    <div id="close-box">
                        <button id="close" onClick={ () => hideEditor(show) }>{t("common.close")}</button>
                    </div>
                </div>

                <div className="detail-time">
                    <div>
                        Created:
                    </div>
                    <div>
                        { posixToDateAndTime(noteDetails.DtCreated) }
                    </div>
                    <div>
                        Modified:
                    </div>
                    <div>
                        { posixToDateAndTime(noteDetails.DtModified) }
                    </div>
                </div>
                <br></br>
                <label className="form-label" htmlFor="note-text">{t("note.text")}</label>
                <textarea id="event-desctiption" value={noteText} onChange={e => setNoteText(e.target.value)} required></textarea>

                <div className="buttons editor-buttons">
                    {/* Only a not-yet-online note turns the primary action into
                        "Save on server" (create + share in one request). An
                        Online note applies the tickbox through its ordinary
                        Save, which pushes the tri-state share change. */}
                    {shareWithLink && !isOnlineNote ? (
                        <button id="save-server" className="selected" onClick={ () => void handleSaveOnServer(true) }>
                            {t("note.save-on-server")}
                        </button>
                    ) : (
                        <button id="publish" className="selected"  onClick={ handleSave }>
                            {t("common.save")}
                        </button>
                    )}
                    {canSaveOnServer && !shareWithLink && (
                        <button id="save-server" onClick={ () => void handleSaveOnServer() }>
                            {t("note.save-on-server")}
                        </button>
                    )}
                </div>
                {(canSaveOnServer || (isOnlineNote && user.value.loggedIn)) && (
                    <label className="share-tickbox">
                        <input
                            type="checkbox"
                            checked={shareWithLink}
                            onChange={e => setShareWithLink(e.target.checked)}
                        />
                        {t("note.share-with-link")}
                    </label>
                )}
            </Frame>
            <Popup show={confiramtionDialogVisible} onHide={() => setConfirmationDialogVisible(false)}>
                {dialogText}
            </Popup>
        </>
    );
}

export default NoteEditor;


const hideEditor = (show: Signal<{noteID: string, view: string}>) => {
    show.value = {"noteID": "none", view: ""};
}

function labelInputsAsWrong(dateInput: HTMLElement | null, startInput: HTMLElement | null, endInput: HTMLElement | null) {
    dateInput?.classList.add("wrong");
    startInput?.classList.add("wrong");
    endInput?.classList.add("wrong");
}

