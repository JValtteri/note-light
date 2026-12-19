import { Suspense, useState } from 'react';
import { Signal } from '@preact/signals-react';
import { useSignals } from "@preact/signals-react/runtime";

import Frame from '../common/Frame/Frame';
import Spinner from '../Spinner/Spinner';
import LanguageSelector from '../LanguageSelector/LanguageSelector';
import ConfirmDialog from '../common/ConfirmDialog/ConfirmDialog';

import { logout } from '../../api/client';
import { flushPendingWork, purgeSession } from '../../api/session';
import { useTranslation } from '../../context/TranslationContext';

import './TitleBar.css';


interface Props {
    title?: string;
    icon?: string;
    showLogin: Signal<boolean>;
    user: Signal<{username: string, loggedIn: boolean, role: string}>;
    show: Signal<{noteID: string, view: string}>;
    requestedUpdate: Signal<boolean>;
}


function TitleBar({icon, showLogin, user, show: show, requestedUpdate}: Props) {
    useSignals();
    const { t } = useTranslation();

    // Ticket 12: logout warns about unsynced changes before purging, but
    // only when flushing could not clear them.
    const [confirmUnsyncedLogout, setConfirmUnsyncedLogout] = useState(false);

    const completeLogout = async () => {
        try {
            await logout();
        } catch (error) {
            console.warn(error);
        }
        // Ticket 12: stale online records must never survive a session loss;
        // every Local note is kept.
        purgeSession();
        user.value = { username: "", loggedIn: false, role: ""};
        // Close account, editor and detail views.
        show.value = {noteID: "none", view: ""};
        // Reload the note list for the signed-out state.
        requestedUpdate.value = !requestedUpdate.value;
    };

    const handleLogout = async () => {
        // Ticket 12: flush pending edits and deletes while the session is
        // still valid. If unsynced work remains, warn before purging.
        const unsynced = await flushPendingWork();
        if (unsynced) {
            setConfirmUnsyncedLogout(true);
            return;
        }
        await completeLogout();
    };

    const handleLogin = () => showLogin.value=true;

    const handleHamburgerMenu = () => {
        show.value = {
            noteID: "none",
            view: show.value.view == "account" ? "" : "account",
        }
    }

    return (
        <>
        <Frame className='title'>
            <Suspense fallback={<Spinner />}>
                <img id="logo" src={ icon ? icon : './logo.png' } fetchPriority='low' />
            </Suspense>
            <div />


            <LanguageSelector />

            <div hidden={user.value.loggedIn} />
            <button
                id='menu-button'
                onClick={ handleHamburgerMenu }
                hidden={!user.value.loggedIn}
                className={show.value.view == "account" ? 'selected' : ''}
            >
                <div id='user'>
                    {user.value.username}
                    {user.value.role === "admin" && (
                        <span className='admin-badge'>{t("login.admin")}</span>
                    )}
                </div>
            </button>
            <button
                hidden={user.value.loggedIn === false}
                className='mobile'
                onClick={ handleLogout }
                aria-label={t("login.logout")}
            >{"🔒"}</button>
            <button
                hidden={user.value.loggedIn === false}
                className='no-wrap desktop'
                onClick={ handleLogout }
            >{t("login.logout")}</button>
            <button
                hidden={user.value.loggedIn === true}
                className='no-wrap'
                onClick={ handleLogin }
            >{t("login.login")}</button>
        </Frame>
        <ConfirmDialog
            hidden={!confirmUnsyncedLogout}
            className='error'
            onConfirm={ () => {
                setConfirmUnsyncedLogout(false);
                void completeLogout();
            } }
            onCancel={ () => setConfirmUnsyncedLogout(false) }
        >
            <h2 className='dialog-text'>{t("warning.logout-unsynced")}</h2>
        </ConfirmDialog>
        </>
    )
}

export default TitleBar;
