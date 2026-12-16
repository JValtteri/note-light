import { Signal } from "@preact/signals-react";
import { fetchNote as fetchNote, type NoteResponse } from "../../api/api";
import { getSession } from "../../api/client";


export function loadDetails(
    show: Signal<{ noteID: string; view: string}>,
    loadingEvents: Signal<boolean>,
    setEventDetails: React.Dispatch<React.SetStateAction<NoteResponse>>
) {
    return async () => {
        // If no event is selected, don't make a request
        if (show.value.noteID === "none") {
            return;
        }
        if (loadingEvents.value == true) {
            return;
        }
        loadingEvents.value = true;

        try {
            const details = await fetchNote(`${show.value.noteID}`);
            setEventDetails(details);
        } catch (error: any) {
            console.warn(error.message);
        }
        loadingEvents.value = false;
    };
}

export async function resumeSession(
    setServerError: React.Dispatch<React.SetStateAction<string>> | undefined,
    setErrorVisible: React.Dispatch<React.SetStateAction<boolean>> | undefined,
    user: Signal<{ id: string, username: string, loggedIn: boolean, role: string}>,
    showLogin: Signal<boolean> | undefined,
    requestedUpdate?: Signal<boolean>
): Promise<void> {
    try {
        // The session cookie is HttpOnly. The server is the only source of truth.
        const session = await getSession();
        if ( session != null ) {
            if (showLogin) {
                showLogin.value = false;
            }
            user.value = {
                id: session.user.id,
                username: session.user.username,
                loggedIn: true,
                role: session.user.role,
            };
            // Reload the note list now that the resumed session is applied.
            if (requestedUpdate) {
                requestedUpdate.value = !requestedUpdate.value;
            }
        }
    } catch (error) {
        setServerError && setServerError(`${error}`);
        setErrorVisible && setErrorVisible(true);
    }
}

export function setTitle(text: string): string {
    const cutLimit = 17;

    text = removeSpecialCharacters(text);
    text = text.split(`\n`, 1)[0];          // Use only first line for title
    const words = text.split(" ", 3);

    const candidate1 = words[0];
    if (text.length < cutLimit) {
        return text;
    }
    else if (words.length > 2 && (words[0].length + words[1].length + words[2].length) <= cutLimit ) {
        const candidate2 = `${words[0]} ${words[1]} ${words[2]}`
        return candidate2;
    }
    else if (words.length > 1 && (words[0].length + words[1].length) <= cutLimit ) {
        const candidate3 = `${words[0]} ${words[1]}`
        return candidate3;
    }
    else if (candidate1.length < cutLimit) {
        return candidate1;
    }
    else {
        return text.slice(0, cutLimit);
    }
}

function removeSpecialCharacters(text: string) {
    text = text.replaceAll("- ", "");
    text = text.replaceAll("# ", "");
    text = text.replaceAll("#", "");
    text = text.replaceAll("_", "");
    text = text.replaceAll("*", "");
    text = text.replaceAll("[", "");
    text = text.replaceAll("]", "");
    return text;
}
