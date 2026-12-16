import './App.css';

import { lazy, Suspense, useEffect, useRef, useState } from 'react';
import { signal, type Signal } from '@preact/signals-react';
import { useSignals } from "@preact/signals-react/runtime";

import Spinner from './components/Spinner/Spinner';
import TitleBar from './components/TitleBar/TitleBar'
import { resumeSession } from './components/common/utils';
import { loadNoteListItems, type NoteListItem } from './api/local';
import { pullNotesFromServer, refreshOpenedNote } from './api/sync';
import { installSyncTriggers } from './api/syncTriggers';

const EventList = lazy( () => import('./components/NoteList/NoteList'));
const DetailCard = lazy(() => import('./components/DetailCard/DetailCard'));
const LoginDialog = lazy(() => import('./components/Login/Login'));
const NoteEditor = lazy(() => import('./components/NoteCreation/NoteEditor'));
const UserForm = lazy( () => import('./components/UserForm/UserForm'));
const Popup = lazy(() => import('./components/Popup/Popup'));


const showLogin = signal( false );
const show = signal({noteID: "none", view: ""});
const user = signal({id: "", username: "", loggedIn: false, role: ""});
const requestedUpdate = signal(true);

const loadingEvents = signal(false);


function App() {
    useSignals();

    const [errorVisible, setErrorVisible] = useState(false);
    const [serverError, setServerError] = useState("");
    const [events, setEvents] = useState(new Array<NoteListItem>());
    const pullInFlight = useRef<Promise<void> | null>(null);

    const refreshList = () => {
        setEvents(loadNoteListItems());
    };

    const pullAndRefresh = async (): Promise<void> => {
        if (!user.value.loggedIn) {
            refreshList();
            return;
        }
        if (pullInFlight.current) {
            await pullInFlight.current;
            refreshList();
            return;
        }
        const run = (async () => {
            try {
                await pullNotesFromServer();
            } catch (error) {
                // Offline/other failures keep local list; next trigger retries.
                console.warn("note sync failed", error);
            }
        })();
        pullInFlight.current = run;
        try {
            await run;
        } finally {
            if (pullInFlight.current === run) {
                pullInFlight.current = null;
            }
        }
        refreshList();
    };

    const updateNotesHandler = updateNotes(setEvents, user, pullAndRefresh);

    useEffect(() => {
        updateNotesHandler();
    }, [requestedUpdate.value]);

    useEffect(() => {
        resumeSession(setServerError, setErrorVisible, user, showLogin, requestedUpdate);
    }, []);

    useEffect(() => {
        if (!user.value.loggedIn) return;
        return installSyncTriggers({
            windowTarget: window,
            documentTarget: document,
            onTrigger: () => { void pullAndRefresh(); },
        });
    }, [user.value.loggedIn]);

    const openNote = async (id: string) => {
        show.value = { noteID: id, view: show.value.view == "inspect" ? "inspect" : "" };
        if (user.value.loggedIn && id.startsWith("C")) {
            await refreshOpenedNote(id);
            refreshList();
        } else {
            refreshList();
        }
    };

    return (
        <>
            <div className='view'>
                <TitleBar title='Note Light' showLogin={showLogin} user={user} show={show} requestedUpdate={requestedUpdate}/>
                <Suspense fallback={<Spinner />}>
                    <EventList show={show} items={events} onOpenNote={ (id) => { void openNote(id); } } />
                </Suspense>
                <Suspense fallback={<Spinner />}>
                    {(show.value.noteID != "none" && show.value.view == "" ) &&
                        <DetailCard show={show} user={user} requestedUpdate={requestedUpdate} />}
                    {show.value.view == "editor" &&
                        <NoteEditor show={show} user={user} update={ updateNotesHandler } />}
                </Suspense>
                <Suspense fallback={<Spinner />}>
                    {["account", "inspect"].includes(show.value.view) &&
                        <UserForm user={user} show={show} requestedUpdate={requestedUpdate} />}
                </Suspense>
            </div>
            <Suspense>
                { showLogin &&
                    <LoginDialog showLogin={showLogin} user={user} requestedUpdate={requestedUpdate}/> }
                { errorVisible &&
                    <Popup show={errorVisible} onHide={() => setErrorVisible(false)} className='error'>
                        {serverError}
                    </Popup>
                }
            </Suspense>
        </>
    )
}

export default App


function updateNotes(
    setEvents: React.Dispatch<React.SetStateAction<NoteListItem[]>>,
    user: Signal<{username: string, loggedIn: boolean, role: string}>,
    pullAndRefresh: () => Promise<void>,
): () => Promise<void> {
    return async () => {
        if (loadingEvents.value == true) {
            return;
        }
        loadingEvents.value = true;
        try {
            // Unified list: local index mixes L and C records. When signed in,
            // pull remote notes and reconcile before reading.
            if (user.value.loggedIn) {
                await pullAndRefresh();
            } else {
                setEvents(loadNoteListItems());
            }
        } catch (error: unknown) {
            console.warn(error);
            setEvents(loadNoteListItems());
        }
        loadingEvents.value = false;
    };
}

