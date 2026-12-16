import './UserForm.css';

import { useState, lazy, Suspense } from 'react';
import { Signal } from "@preact/signals-react";
import { useSignals } from '@preact/signals-react/runtime';

import { ApiError, changePassword, deleteAccount } from '../../api/client';
import { clearOnlineCache, clearPendingOnlineDeletes } from '../../api/local';
import { useTranslation } from '../../context/TranslationContext';

import Frame from '../common/Frame/Frame';
import Popup from '../Popup/Popup';
import ConfirmDeleteDialog from '../ConfirmDeleteDialog/ConfirmDeleteDialog';

import Spinner from '../Spinner/Spinner';
const AdminPanel = lazy( () => import('../AdminPanel/AdminPanel'));
import '../AdminPanel/AdminPanel.css';



interface Props {
    user: Signal<{username: string, id: string, loggedIn: boolean, role: string}>;
    show: Signal<{noteID: string, view: string}>;
    requestedUpdate?: Signal<boolean>;
}

function UserForm({user, show, requestedUpdate}: Props) {
    useSignals();
    const {t} = useTranslation();

    const [mode, setMode] = useState(0);
    const [password, setPassword] = useState("");
    const [newPassword, setNewPassword] = useState("");
    const [newPassword2, setNewPassword2] = useState("");
    const [showDeleteDialog, setShowDeleteDialog] = useState(false);
    const [showPopup, setShowPopup] = useState(false);
    const [popupMessage, setPopupMessage] = useState("none");

    const newPasswordField = document.getElementById("new-password");
    const newPasswordField2 = document.getElementById("new-password2");
    const currentPasswordField = document.getElementById("current-password");

    const removeHighlights = () => {
        currentPasswordField?.classList.remove("wrong");
        newPasswordField?.classList.remove("wrong");
        newPasswordField2?.classList.remove("wrong");
    }

    const handleClose = () => {
        setPassword("");
        setNewPassword("");
        setNewPassword2("");
        removeHighlights();
        show.value = {noteID: "none", view: ""}
    }

    const handleDeleteSelf = async (password: string) => {
        try {
            await deleteAccount(password);
            clearOnlineCache();
            clearPendingOnlineDeletes();
            localStorage.removeItem("note-notice");
            user.value = { username: "", id: "", loggedIn: false, role: "" };
            show.value = { noteID: "none", view: "" };
            setPassword("");
            setNewPassword("");
            setNewPassword2("");
            removeHighlights();
            setShowDeleteDialog(false);
            if (requestedUpdate) {
                requestedUpdate.value = !requestedUpdate.value;
            }
        } catch (error: unknown) {
            setPopupMessage(errorMessage(error));
            setShowPopup(true);
            console.warn(error);
        }
    }

    const handleCloseConfirm = () => {
        setShowPopup(false);
    }

    const errorMessage = (error: unknown): string => {
        if (error instanceof ApiError) {
            if (error.code === "invalid_credentials") {
                return t("user.current-password-wrong");
            }
            return error.message;
        }
        if (error instanceof Error) {
            return error.message;
        }
        return t("error.generic");
    }

    const handlePasswordChange = async () => {
        if (newPassword !== newPassword2) {
            newPasswordField?.classList.add("wrong");
            newPasswordField2?.classList.add("wrong");
            setPopupMessage(t("user.password-mismatch"));
            setShowPopup(true);
            return;
        }
        removeHighlights();
        try {
            await changePassword(password, newPassword);
            setPassword("");
            setNewPassword("");
            setNewPassword2("");
            setPopupMessage(t("user.password-changed"));
        } catch (error: unknown) {
            if (error instanceof ApiError && error.code === "invalid_credentials") {
                currentPasswordField?.classList.add("wrong");
                setPopupMessage(t("user.current-password-wrong"));
            } else if (error instanceof ApiError && error.code === "invalid_password") {
                newPasswordField?.classList.add("wrong");
                newPasswordField2?.classList.add("wrong");
                setPopupMessage(error.message);
            } else {
                setPopupMessage(errorMessage(error));
            }
            console.warn(error);
        }
        setShowPopup(true);
    }


    const isVisible = (show: Signal) => {
        const visible = ["account", "inspect"].includes(show.value.view);
        return visible;
    }

    return (
        <Frame className="details, inner-frame" hidden={!isVisible(show)}>
            <div className="header-container">
                <h3>{ user.value.username }</h3>
                <button onClick={handleClose} >{t("common.close")}</button>
            </div>

            {/* Buttons */}

            <div id='top-tabs' className='tabs'>
                <button
                    onClick={()=> setMode(0) }
                    className={mode==0 ? 'selected' : ''}>
                    <input type='checkbox' checked={mode==0} readOnly></input>
                    {t("tools.reservations")}
                </button>
                <button
                    onClick={()=> setMode(1) }
                    className={mode==1 ? 'selected' : ''}>
                    <input type='checkbox' checked={mode==1} readOnly></input>
                    {t("tools.edit account")}
                </button>
                <button
                    onClick={()=> setMode(2) }
                    className={mode==2 ? 'selected' : ''}
                    hidden={user.value.role != "admin"}>
                    <input type='checkbox' checked={mode==2} readOnly></input>
                    {t("tools.admin tools")}
                </button>
            </div>

            {/* Views */}

            <Frame hidden={mode == 2}>

                <div hidden={mode != 0}>
                    <h3>{t("not used")}</h3>
                </div>

                <div hidden={mode != 1} id='account-editor' className='grid account-tab'>
                    <label id='password-label' htmlFor="password">{t("user.current-password")}:</label>
                    <input
                        type="password"
                        id="current-password"
                        className='password'
                        value={password}
                        onChange={e => setPassword(e.target.value)}
                        required
                    />
                    <label id='new-pass-label' htmlFor="password">{t("user.new-password")}:</label>
                    <input
                        type="password"
                        id="new-password"
                        className='password'
                        value={newPassword}
                        onChange={e => setNewPassword(e.target.value)}
                    />
                    <label id='password-confirm-label' htmlFor="password-confirm">{t("user.confirm-password")}:</label>
                    <input
                        type="password"
                        id="new-password2"
                        value={newPassword2}
                        onChange={e => setNewPassword2(e.target.value)}
                    />
                    <button
                        id={"delete-account"}
                        className="red-button"
                        onClick={ ()=>setShowDeleteDialog(true) }
                        >{t("user.delete account")}</button>
                    <button
                        id={"apply-button"}
                        className='selected'
                        onClick={ handlePasswordChange }
                        >{t("common.apply")}</button>
                </div>
            </Frame>

            <Suspense fallback={<Spinner />}>
                {user.value.role === "admin" &&
                <Frame className='collapsed-frame' hidden={mode != 2}>
                    <AdminPanel active={mode === 2} currentUserId={user.value.id} />
                </Frame>
                }
            </Suspense>

            <ConfirmDeleteDialog
                hidden={!showDeleteDialog}
                userName={user.value.username}
                onConfirmDelete={handleDeleteSelf}
                onCancel={ ()=>setShowDeleteDialog(false) }
            />

            <Popup children={ popupMessage } show={ showPopup } onHide={ handleCloseConfirm } />
        </Frame>
    )
}

export default UserForm;
