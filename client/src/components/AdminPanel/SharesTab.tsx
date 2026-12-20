import { useEffect, useState } from 'react';

import { ApiError, listAdminShares, revokeAdminShare, type AdminShare } from '../../api/client';
import { useTranslation } from '../../context/TranslationContext';

interface Props {
    active: boolean;
}

function SharesTab({ active }: Props) {
    const { t } = useTranslation();
    const [shares, setShares] = useState<AdminShare[]>([]);
    const [loading, setLoading] = useState(false);
    const [error, setError] = useState("");

    const refresh = async () => {
        setLoading(true);
        setError("");
        try {
            setShares(await listAdminShares());
        } catch (loadError) {
            setError(errorMessage(loadError, t));
        } finally {
            setLoading(false);
        }
    };

    useEffect(() => {
        if (!active) {
            return;
        }
        void refresh();
    }, [active]); // eslint-disable-line react-hooks/exhaustive-deps

    const handleRevoke = async (noteId: string) => {
        setError("");
        try {
            await revokeAdminShare(noteId);
            await refresh();
        } catch (revokeError) {
            setError(errorMessage(revokeError, t));
        }
    };

    return (
        <div className="shares-tab">
            <div className="invite-actions">
                <button onClick={() => void refresh()} disabled={loading}>{t("admin.refresh")}</button>
            </div>

            {error && <div className="invite-error" role="alert">{error}</div>}

            {shares.length === 0 ? (
                <div className="invite-empty">{t("admin.no-shares")}</div>
            ) : (
                <table className="invite-list">
                    <thead>
                        <tr>
                            <th>{t("admin.note-id")}</th>
                            <th>{t("admin.share-owner")}</th>
                            <th>{t("admin.share-created")}</th>
                            <th></th>
                        </tr>
                    </thead>
                    <tbody>
                        {shares.map(share => (
                            <tr key={share.note_id}>
                                <td><code>{share.note_id}</code></td>
                                <td>{share.username}</td>
                                <td>{formatTime(share.created_at)}</td>
                                <td>
                                    <button className="red-button" onClick={() => void handleRevoke(share.note_id)}>
                                        {t("admin.revoke-share")}
                                    </button>
                                </td>
                            </tr>
                        ))}
                    </tbody>
                </table>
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

export default SharesTab;
