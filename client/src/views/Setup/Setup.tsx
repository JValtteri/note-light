import { useState } from 'react';

import { ApiError, setupAdmin } from '../../api/client';
import { useTranslation } from '../../context/TranslationContext';
import Frame from '../../components/common/Frame/Frame';

import './Setup.css';


interface Props {
    token: string;
}

function Setup({ token }: Props) {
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
            setError(t("setup.error-mismatch"));
            return;
        }

        setSubmitting(true);
        try {
            await setupAdmin(token, username, password);
            // The response set the HttpOnly session cookie. Reloading lands the
            // operator in the app with the session already resumed.
            window.location.replace("/");
        } catch (submitError) {
            setError(errorMessage(submitError, t));
            setSubmitting(false);
        }
    };

    return (
        <div className="setup-page">
            <Frame className="setup-card grid">
                <h1 className="setup-title">{t("setup.title")}</h1>
                <p className="setup-description">{t("setup.description")}</p>
                <form className="setup-form grid" onSubmit={submit}>
                    <label htmlFor="setup-username">{t("setup.username")}</label>
                    <input
                        id="setup-username"
                        name="username"
                        type="text"
                        autoComplete="username"
                        maxLength={32}
                        value={username}
                        onChange={event => setUsername(event.target.value)}
                        required
                    />

                    <label htmlFor="setup-password">{t("setup.password")}</label>
                    <input
                        id="setup-password"
                        name="password"
                        type="password"
                        autoComplete="new-password"
                        maxLength={120}
                        value={password}
                        onChange={event => setPassword(event.target.value)}
                        required
                    />

                    <label htmlFor="setup-password-confirm">{t("setup.confirm-password")}</label>
                    <input
                        id="setup-password-confirm"
                        name="password-confirm"
                        type="password"
                        autoComplete="new-password"
                        maxLength={120}
                        value={confirmPassword}
                        onChange={event => setConfirmPassword(event.target.value)}
                        required
                    />

                    {error && <div className="setup-error error" role="alert">{error}</div>}

                    <button type="submit" className="selected" disabled={submitting}>
                        {t("setup.submit")}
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
                return t("setup.error-username");
            case "invalid_password":
                return t("setup.error-password");
            case "username_taken":
                return t("setup.error-taken");
            case "token_expired":
            case "setup_unavailable":
                return t("setup.error-token");
            default:
                return error.message;
        }
    }
    return t("setup.error-generic");
}

export default Setup;
