import { useState } from 'react';

import { ApiError, registerWithInvite } from '../../api/client';
import { useTranslation } from '../../context/TranslationContext';
import Frame from '../../components/common/Frame/Frame';

import './Invite.css';

interface Props {
    token: string;
}

function Invite({ token }: Props) {
    const { t } = useTranslation();

    const [username, setUsername] = useState("");
    const [password, setPassword] = useState("");
    const [confirmPassword, setConfirmPassword] = useState("");
    const [error, setError] = useState("");
    const [submitting, setSubmitting] = useState(false);

    const submit = async (event: React.FormEvent<HTMLFormElement>) => {
        event.preventDefault();
        setError("");

        if (password !== confirmPassword) {
            setError(t("invite.error-mismatch"));
            return;
        }

        setSubmitting(true);
        try {
            await registerWithInvite(token, username, password);
            // The response set the HttpOnly session cookie. Reloading lands the
            // new user in the app with the session already resumed.
            window.location.replace("/");
        } catch (submitError) {
            setError(errorMessage(submitError, t));
            setSubmitting(false);
        }
    };

    return (
        <div className="invite-page">
            <Frame className="invite-card grid">
                <h1 className="invite-title">{t("invite.title")}</h1>
                <p className="invite-description">{t("invite.description")}</p>
                <form className="invite-form grid" onSubmit={submit}>
                    <label htmlFor="invite-username">{t("invite.username")}</label>
                    <input
                        id="invite-username"
                        name="username"
                        type="text"
                        autoComplete="username"
                        maxLength={32}
                        value={username}
                        onChange={event => setUsername(event.target.value)}
                        required
                    />

                    <label htmlFor="invite-password">{t("invite.password")}</label>
                    <input
                        id="invite-password"
                        name="password"
                        type="password"
                        autoComplete="new-password"
                        maxLength={120}
                        value={password}
                        onChange={event => setPassword(event.target.value)}
                        required
                    />

                    <label htmlFor="invite-password-confirm">{t("invite.confirm-password")}</label>
                    <input
                        id="invite-password-confirm"
                        name="password-confirm"
                        type="password"
                        autoComplete="new-password"
                        maxLength={120}
                        value={confirmPassword}
                        onChange={event => setConfirmPassword(event.target.value)}
                        required
                    />

                    {error && <div className="invite-error error" role="alert">{error}</div>}

                    <button type="submit" className="selected" disabled={submitting}>
                        {t("invite.submit")}
                    </button>
                </form>
            </Frame>
        </div>
    );
}

function errorMessage(error: unknown, t: (key: string) => string): string {
    if (error instanceof ApiError) {
        switch (error.code) {
            case "invalid_username":
                return t("invite.error-username");
            case "invalid_password":
                return t("invite.error-password");
            case "username_taken":
                return t("invite.error-taken");
            case "invite_used":
                return t("invite.error-used");
            case "invite_expired":
                return t("invite.error-expired");
            case "invite_invalid":
                return t("invite.error-invalid");
            default:
                return error.message;
        }
    }
    return t("invite.error-generic");
}

export default Invite;
