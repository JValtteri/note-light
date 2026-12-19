import './DetailCard.css';

import { useState, useEffect } from "react";
import { signal, Signal } from "@preact/signals-react";
import { useSignals } from "@preact/signals-react/runtime";

import { deleteNote, type NoteResponse } from "../../api/api";
import { posixToDateAndTime } from '../../utils/utils';
import { loadDetails } from '../common/utils';
import { useTranslation } from '../../context/TranslationContext';

import Frame from "../common/Frame/Frame";
import ConfirmDialog from '../common/ConfirmDialog/ConfirmDialog';
import MarkdownRenderer from '../MarkdownRenderer/MarkdownRenderer';
import { deleteLocalNote, loadLocalNote, loadNoteById } from '../../api/local';
import { deleteOnlineNote, unlinkOnlineNote, type DeleteOnlineResult, type UnlinkResult } from '../../api/notes';
import { loadOnlineNote } from '../../api/online';
import { refreshOpenedNote } from '../../api/sync';



const loadingNotes = signal(false);

interface Props {
    show: Signal<{noteID: string, view: string}>;
    user: Signal<{username: string, loggedIn: boolean, role: string}>;
    requestedUpdate: Signal<boolean>;
}

function DetailCard( {show, user, requestedUpdate}: Props ) {
    useSignals();
    const { t } = useTranslation();
    const [noteDetails, setNoteDetails]           = useState({} as NoteResponse)
    const [confirmAction, setConfirmAction]       = useState<"none" | "delete" | "unlink">("none");

    const handleClose = () => show.value={noteID: "none", view: show.value.view};
    const requestUpdate = ()  => requestedUpdate.value = !requestedUpdate.value; // Request update of slot information

    const loadDetailsHandler = loadDetails(show, loadingNotes, setNoteDetails);

    const isOnlineNote = show.value.noteID.startsWith("C");
    // Ticket 11: the delete/unlink confirmations warn when a Share link stays
    // live until the operation reaches the server (shared flag from ticket 09).
    const isSharedOnlineNote = isOnlineNote && (loadOnlineNote(show.value.noteID)?.shared ?? false);
    // Ticket 13: the public share link for a shared Online note.
    const shareToken = isOnlineNote ? loadOnlineNote(show.value.noteID)?.share_token ?? null : null;
    const [copiedShareLink, setCopiedShareLink] = useState(false);

    const handleCopyShareLink = () => {
        if (!shareToken) return;
        const url = `${window.location.origin}/s/${shareToken}`;
        void navigator.clipboard?.writeText(url).then(
            () => {
                setCopiedShareLink(true);
                window.setTimeout(() => setCopiedShareLink(false), 2000);
            },
            () => console.warn("clipboard write failed"),
        );
    };

    const handleDeleteEvent = () => {
        const targetID = show.value.noteID;
        setConfirmAction("none");
        handleClose();
        if (targetID.startsWith("C")) {
            // Ticket 11: local removal + idempotent server delete; offline the
            // delete is queued so the note does not come back.
            void deleteOnlineNote(targetID)
                .then((result: DeleteOnlineResult) => {
                    if (!result.ok) {
                        console.warn("online delete failed");
                    }
                    requestUpdate();
                })
                .catch((error: unknown) => {
                    console.warn(error);
                });
            return;
        }
        if (targetID[0] != "L") {
            try {
                deleteNote(targetID)
                    .then( () => {
                        requestUpdate();
                    });
            } catch (error: unknown) {
                console.warn(error);
            }
        } else {
            deleteLocalNote(targetID);
            requestUpdate();
        }
    }

    const handleUnlinkEvent = () => {
        const targetID = show.value.noteID;
        setConfirmAction("none");
        // Ticket 11: unlink deletes the server copy and keeps a Local note.
        void unlinkOnlineNote(targetID)
            .then((result: UnlinkResult) => {
                if (result.ok && result.localId) {
                    show.value = { noteID: result.localId, view: "" };
                    requestUpdate();
                }
            })
            .catch((error: unknown) => {
                console.warn(error);
            });
    }

    useEffect(() => {
        if (show.value.noteID === "none") return;
        if (show.value.noteID.startsWith("C")) {
            void (async () => {
                if (user.value.loggedIn) {
                    const refreshed = await refreshOpenedNote(show.value.noteID);
                    if (refreshed.status === "orphaned") {
                        // Ticket 11: the remote delete was final; the note now
                        // lives on this device as a Local orphan.
                        show.value = { noteID: refreshed.localId, view: "" };
                        requestUpdate();
                        return;
                    }
                }
                try {
                    setNoteDetails(loadNoteById(show.value.noteID));
                } catch {
                    if (user.value.loggedIn) {
                        await loadDetailsHandler();
                    }
                }
            })();
            return;
        }
        if (show.value.noteID.startsWith("L")) {
            try {
                setNoteDetails(loadNoteById(show.value.noteID));
            } catch {
                // local missing
            }
            return;
        }
        if (user.value.loggedIn) {
            void loadDetailsHandler();
        } else {
            setNoteDetails(loadLocalNote(show.value.noteID));
        }
    }, [show.value.noteID, requestedUpdate.value, user.value.loggedIn]);

    return (
        <Frame
            className={ "details" }
            hidden={ show.value.noteID === "none" || show.value.view in ["editor", "inspect"]}
        >
            <div className={"header-container"}>
                <h3>{ `${noteDetails.Title}` }</h3>
                <button onClick={ handleClose }>{t("common.close")}</button>
                <div className="detail-time">
                    <div>
                        {t("note.created")}:
                    </div>
                    <div>
                        { posixToDateAndTime(noteDetails.DtCreated) }
                    </div>
                    <div>
                        {t("note.modified")}:
                    </div>
                    <div>
                        { posixToDateAndTime(noteDetails.DtModified) }
                    </div>
                </div>
            </div>
            <div id="detail-description">
                <MarkdownRenderer content={noteDetails.Note} />
            </div>
            <hr />
            <div className="buttons">
                <button onClick={ () => show.value={
                        noteID: show.value.noteID
                        ? show.value.noteID
                        : "local", view: "editor"
                }}>
                    {t("common.edit")}
                </button>
                <button onClick={ () => setConfirmAction("delete") } className="red-button" >
                    {t("common.delete")}
                </button>
                {isOnlineNote &&
                    <button onClick={ () => setConfirmAction("unlink") }>
                        {t("note.unlink")}
                    </button>
                }
                {isSharedOnlineNote && shareToken && (
                    <button onClick={ handleCopyShareLink }>
                        {copiedShareLink ? t("share.link-copied") : t("share.copy-link")}
                    </button>
                )}
            </div>

            <ConfirmDialog
                    hidden={confirmAction !== "delete"}
                    className='error'
                    confirmBtnName={t("common.delete")}
                    confirmBtnClass='red-button'
                    onConfirm={ handleDeleteEvent }
                    onCancel={ ()=>setConfirmAction("none") }
                >
                    <div>
                        <h2 className='dialog-text'>{t("warning.deleting")}: <i>"{noteDetails.Title}"</i></h2>
                        {isOnlineNote
                            ? <p className='dialog-text'>{t("note.confirm-delete-online")}</p>
                            : show.value.noteID}
                        {isSharedOnlineNote &&
                            <p className='dialog-text'><b>{t("warning.share-stays-live")}</b></p>}
                        <p className='dialog-text'>{t("warning.are you sure")}</p>
                        <p className='dialog-text'><b>{t("warning.no-takebacks")}</b></p>
                    </div>
                </ConfirmDialog>

            <ConfirmDialog
                    hidden={confirmAction !== "unlink"}
                    confirmBtnName={t("note.unlink")}
                    onConfirm={ handleUnlinkEvent }
                    onCancel={ ()=>setConfirmAction("none") }
                >
                    <div>
                        <h2 className='dialog-text'>{t("note.unlink")}: <i>"{noteDetails.Title}"</i></h2>
                        <p className='dialog-text'>{t("note.unlink-confirm")}</p>
                        {isSharedOnlineNote &&
                            <p className='dialog-text'><b>{t("warning.share-stays-live")}</b></p>}
                    </div>
                </ConfirmDialog>

        </Frame>
    )
}

export default DetailCard;

