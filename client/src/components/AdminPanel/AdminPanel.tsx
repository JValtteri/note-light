import { useEffect, useState } from 'react';

import { ApiError, listInvites, mintInvite, revokeInvite, type Invite } from '../../api/client';
import { useTranslation } from '../../context/TranslationContext';
import SharesTab from './SharesTab';
import UsersTab from './UsersTab';

interface Props {
    active: boolean;
    currentUserId: string;
}

type Tab = "invites" | "users" | "shares";

function AdminPanel({ active, currentUserId }: Props) {
    const { t } = useTranslation();
    const [tab, setTab] = useState<Tab>("invites");
    const [invites, setInvites] = useState<Invite[]>([]);
    const [loading, setLoading] = useState(false);
    const [error, setError] = useState("");
    const [createdLink, setCreatedLink] = useState("");
    const [copied, setCopied] = useState(false);

    const refreshInvites = async () => {
        setLoading(true);
        setError("");
        try {
            setInvites(await listInvites());
        } catch (loadError) {
            setError(errorMessage(loadError, t));
        } finally {
            setLoading(false);
        }
    };

    useEffect(() => {
        if (!active || tab !== "invites") {
            return;
        }
        void refreshInvites();
    }, [active, tab]); // eslint-disable-line react-hooks/exhaustive-deps

    const handleMint = async () => {
        setError("");
        setCopied(false);
        try {
            const created = await mintInvite();
            setCreatedLink(`${window.location.origin}/invite/${created.token}`);
            await refreshInvites();
        } catch (mintError) {
            setError(errorMessage(mintError, t));
        }
    };

    const handleCopy = async () => {
        if (!createdLink) {
            return;
        }
        try {
            await navigator.clipboard.writeText(createdLink);
            setCopied(true);
        } catch {
            setCopied(false);
        }
    };

    const handleRevoke = async (id: string) => {
        setError("");
        try {
            await revokeInvite(id);
            await refreshInvites();
        } catch (revokeError) {
            setError(errorMessage(revokeError, t));
        }
    };

    return (
        <div className="admin-panel">
            <div className="tabs admin-tabs">
                <button className={tab === "invites" ? "selected" : ""} onClick={() => setTab("invites")}>{t("admin.invites")}</button>
                <button className={tab === "users" ? "selected" : ""} onClick={() => setTab("users")}>{t("admin.users")}</button>
                <button className={tab === "shares" ? "selected" : ""} onClick={() => setTab("shares")}>{t("admin.shares")}</button>
            </div>

            {tab === "users" ? (
                <UsersTab active={active && tab === "users"} currentUserId={currentUserId} />
            ) : tab === "shares" ? (
                <SharesTab active={active && tab === "shares"} />
            ) : (
                <>
                    <div className="invite-actions">
                        <button className="selected" onClick={() => void handleMint()}>{t("admin.create-invite")}</button>
                        <button onClick={() => void refreshInvites()} disabled={loading}>{t("admin.refresh")}</button>
                    </div>

                    {createdLink && (
                        <div className="invite-result">
                            <div>{t("admin.invite-created")}</div>
                            <div className="invite-link-row">
                                <code className="invite-link">{createdLink}</code>
                                <button onClick={() => void handleCopy()}>{copied ? t("admin.copied") : t("admin.copy")}</button>
                            </div>
                            <div className="invite-empty">{t("admin.invite-once")}</div>
                        </div>
                    )}

                    {error && <div className="invite-error" role="alert">{error}</div>}

                    {invites.length === 0 ? (
                        <div className="invite-empty">{t("admin.no-invites")}</div>
                    ) : (
                        <table className="invite-list">
                            <thead>
                                <tr>
                                    <th>{t("admin.created")}</th>
                                    <th>{t("admin.expires")}</th>
                                    <th>{t("admin.created-by")}</th>
                                    <th></th>
                                </tr>
                            </thead>
                            <tbody>
                                {invites.map(invite => (
                                    <tr key={invite.id}>
                                        <td>{formatTime(invite.created_at)}</td>
                                        <td>{formatTime(invite.expires_at)}</td>
                                        <td>{invite.created_by}</td>
                                        <td>
                                            <button className="red-button" onClick={() => void handleRevoke(invite.id)}>
                                                {t("admin.revoke")}
                                            </button>
                                        </td>
                                    </tr>
                                ))}
                            </tbody>
                        </table>
                    )}
                </>
            )}
        </div>
    );
}

function formatTime(epochMs: number): string {
    return new Date(epochMs).toLocaleString();
}

function errorMessage(error: unknown, t: (key: string) => string): string {
    if (error instanceof ApiError) {
        if (error.code === "forbidden" || error.code === "unauthenticated") {
            return t("admin.error-forbidden");
        }
        return error.message;
    }
    return t("admin.error-generic");
}

export default AdminPanel;
