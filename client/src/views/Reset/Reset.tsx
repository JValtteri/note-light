import { useState } from 'react';

import { ApiError, redeemPasswordReset } from '../../api/client';
import { useTranslation } from '../../context/TranslationContext';
import Frame from '../../components/common/Frame/Frame';

import './Reset.css';

interface Props {
    token: string;
}

function Reset({ token }: Props) {
    const { t } = useTranslation();

    const [password, setPassword] = useState("");
    const [confirmPassword, setConfirmPassword] = useState("");
    const [error, setError] = useState("");
    const [submitting, setSubmitting] = useState(false);
    const [done, setDone] = useState(false);

    const submit = async (event: React.FormEvent<HTMLFormElement>) => {
        event.preventDefault();
        setError("");

        if (password !== confirmPassword) {
            setError(t("reset.error-mismatch"));
            return;
        }

        setSubmitting(true);
        try {
            await redeemPasswordReset(token, password);
            // The password changed and every session of that user is gone. The
            // reset never signs the user in, so hand them back to the login.
            setDone(true);
            setSubmitting(false);
        } catch (submitError) {
            setError(errorMessage(submitError, t));
            setSubmitting(false);
        }
    };

    if (done) {
        return (
            <div className="reset-page">
                <Frame className="reset-card grid">
                    <h1 className="reset-title">{t("reset.success")}</h1>
                    <a className="reset-done" href="/">{t("reset.go-to-login")}</a>
                </Frame>
            </div>
        );
    }

    return (
        <div className="reset-page">
            <Frame className="reset-card grid">
                <h1 className="reset-title">{t("reset.title")}</h1>
                <p className="reset-description">{t("reset.description")}</p>
                <form className="reset-form grid" onSubmit={submit}>
                    <label htmlFor="reset-password">{t("reset.password")}</label>
                    <input
                        id="reset-password"
                        name="password"
                        type="password"
                        autoComplete="new-password"
                        maxLength={120}
                        value={password}
                        onChange={event => setPassword(event.target.value)}
                        required
                    />

                    <label htmlFor="reset-password-confirm">{t("reset.confirm-password")}</label>
                    <input
                        id="reset-password-confirm"
                        name="password-confirm"
                        type="password"
                        autoComplete="new-password"
                        maxLength={120}
                        value={confirmPassword}
                        onChange={event => setConfirmPassword(event.target.value)}
                        required
                    />

                    {error && <div className="reset-error error" role="alert">{error}</div>}

                    <button type="submit" className="selected" disabled={submitting}>
                        {t("reset.submit")}
                    </button>
                </form>
            </Frame>
        </div>
    );
}

function errorMessage(error: unknown, t: (key: string) => string): string {
    if (error instanceof ApiError) {
        switch (error.code) {
            case "invalid_password":
                return t("reset.error-password");
            case "reset_invalid":
                return t("reset.error-invalid");
            case "reset_expired":
                return t("reset.error-expired");
            case "reset_used":
                return t("reset.error-used");
            default:
                return error.message;
        }
    }
    return t("reset.error-generic");
}

export default Reset;
