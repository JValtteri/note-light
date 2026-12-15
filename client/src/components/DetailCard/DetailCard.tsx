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
import { deleteNoteOnline } from '../../api/client';
import { removeOnlineNote, removeFromNoteIndex } from '../../api/online';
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
    const [showDeleteDialog, setShowDeleteDialog] = useState(false);

    const handleClose = () => show.value={noteID: "none", view: show.value.view};
    const requestUpdate = ()  => requestedUpdate.value = !requestedUpdate.value; // Request update of slot information

    const loadDetailsHandler = loadDetails(show, loadingNotes, setNoteDetails);

    const handleDeleteEvent = () => {
        const targetID = show.value.noteID;
        handleClose();
        if (targetID.startsWith("C")) {
            void deleteNoteOnline(targetID)
                .then(() => {
                    removeOnlineNote(targetID);
                    removeFromNoteIndex(targetID);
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

    useEffect(() => {
        if (show.value.noteID === "none") return;
        if (show.value.noteID.startsWith("C")) {
            void (async () => {
                if (user.value.loggedIn) {
                    await refreshOpenedNote(show.value.noteID);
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
                <button onClick={ () => setShowDeleteDialog(true) } className="red-button" >
                    {t("common.delete")}
                </button>
            </div>

            <ConfirmDialog
                    hidden={!showDeleteDialog}
                    className='error'
                    confirmBtnName={t("common.delete")}
                    confirmBtnClass='red-button'
                    onConfirm={ handleDeleteEvent }
                    onCancel={ ()=>setShowDeleteDialog(false) }
                >
                    <div>
                        <h2 className='dialog-text'>{t("warning.deleting")}: <i>"{noteDetails.Title}"</i></h2>
                        {show.value.noteID}
                        <p className='dialog-text'>{t("warning.are you sure")}</p>
                        <p className='dialog-text'><b>{t("warning.no-takebacks")}</b></p>
                    </div>
                </ConfirmDialog>

        </Frame>
    )
}

export default DetailCard;

