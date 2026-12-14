import { Suspense } from 'react';
import { Signal } from '@preact/signals-react';
import { useSignals } from "@preact/signals-react/runtime";

import Frame from '../common/Frame/Frame';
import Spinner from '../Spinner/Spinner';
import LanguageSelector from '../LanguageSelector/LanguageSelector';

import { logout } from '../../api/client';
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

    const handleLogout = async () => {
        try {
            await logout();
        } catch (error) {
            console.warn(error);
        }
        user.value = { username: "", loggedIn: false, role: ""};
        // Close account, editor and detail views.
        show.value = {noteID: "none", view: ""};
        // Reload the note list for the signed-out state.
        requestedUpdate.value = !requestedUpdate.value;
    };

    const handleLogin = () => showLogin.value=true;

    const handleHamburgerMenu = () => {
        show.value = {
            noteID: "none",
            view: show.value.view == "account" ? "" : "account",
        }
    }

    return (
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
    )
}

export default TitleBar;
