import { useEffect, useState } from 'react';

import { ApiError, changeAdminUserRole, deleteAdminUser, listUsers, mintAdminReset, type AdminUser } from '../../api/client';
import { useTranslation } from '../../context/TranslationContext';

interface Props {
    active: boolean;
    currentUserId: string;
}

function UsersTab({ active, currentUserId }: Props) {
    const { t } = useTranslation();
    const [users, setUsers] = useState<AdminUser[]>([]);
    const [loading, setLoading] = useState(false);
    const [error, setError] = useState("");
    const [confirmDelete, setConfirmDelete] = useState<AdminUser | null>(null);
    const [confirmRole, setConfirmRole] = useState<{ user: AdminUser; role: "admin" | "user" } | null>(null);
    const [resetLink, setResetLink] = useState("");
    const [resetCopied, setResetCopied] = useState(false);

    const refresh = async () => {
        setLoading(true);
        setError("");
        try {
            setUsers(await listUsers());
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

    const handleDelete = async () => {
        if (!confirmDelete) return;
        setError("");
        try {
            await deleteAdminUser(confirmDelete.id);
            setConfirmDelete(null);
            await refresh();
        } catch (deleteError) {
            setError(errorMessage(deleteError, t));
        }
    };

    const handleRole = async () => {
        if (!confirmRole) return;
        setError("");
        try {
            await changeAdminUserRole(confirmRole.user.id, confirmRole.role);
            setConfirmRole(null);
            await refresh();
        } catch (roleError) {
            setError(errorMessage(roleError, t));
        }
    };

    const handleReset = async (user: AdminUser) => {
        setError("");
        try {
            const created = await mintAdminReset(user.id);
            setResetLink(`${window.location.origin}/reset/${created.token}`);
            setResetCopied(false);
        } catch (resetError) {
            setError(errorMessage(resetError, t));
        }
    };

    const handleCopyReset = async () => {
        if (!resetLink) {
            return;
        }
        try {
            await navigator.clipboard.writeText(resetLink);
            setResetCopied(true);
        } catch {
            setResetCopied(false);
        }
    };

    return (
        <div className="users-tab">
            <div className="invite-actions">
                <button onClick={() => void refresh()} disabled={loading}>{t("admin.refresh")}</button>
            </div>

            {error && <div className="invite-error" role="alert">{error}</div>}

            {resetLink && (
                <div className="invite-result">
                    <div>{t("admin.reset-created")}</div>
                    <div className="invite-link-row">
                        <code className="invite-link">{resetLink}</code>
                        <button onClick={() => void handleCopyReset()}>{resetCopied ? t("admin.copied") : t("admin.copy")}</button>
                    </div>
                    <div className="invite-empty">{t("admin.reset-once")}</div>
                </div>
            )}

            {users.length === 0 ? (
                <div className="invite-empty">{t("admin.no-users")}</div>
            ) : (
                <table className="invite-list">
                    <thead>
                        <tr>
                            <th>{t("admin.username")}</th>
                            <th>{t("admin.role")}</th>
                            <th>{t("admin.created")}</th>
                            <th>{t("admin.last-login")}</th>
                            <th>{t("admin.note-count")}</th>
                            <th>{t("admin.share-count")}</th>
                            <th>{t("admin.pending-invites")}</th>
                            <th></th>
                        </tr>
                    </thead>
                    <tbody>
                        {users.map(user => {
                            const isSelf = user.id === currentUserId;
                            const nextRole = user.role === "admin" ? "user" : "admin";
                            return (
                                <tr key={user.id}>
                                    <td>{user.username}{isSelf ? ` (${t("admin.you")})` : ""}</td>
                                    <td>{user.role}</td>
                                    <td>{formatTime(user.created_at)}</td>
                                    <td>{user.last_login_at ? formatTime(user.last_login_at) : t("admin.never")}</td>
                                    <td>{user.note_count}</td>
                                    <td>{user.shared_count}</td>
                                    <td>{user.pending_invite_count}</td>
                                    <td className="user-actions">
                                        <button onClick={() => setConfirmRole({ user, role: nextRole as "admin" | "user" })}>
                                            {nextRole === "admin" ? t("admin.make-admin") : t("admin.make-user")}
                                        </button>
                                        <button onClick={() => void handleReset(user)}>
                                            {t("admin.reset-password")}
                                        </button>
                                        <button className="red-button" disabled={isSelf} title={isSelf ? t("admin.cannot-delete-self") : undefined} onClick={() => setConfirmDelete(user)}>
                                            {t("common.delete")}
                                        </button>
                                    </td>
                                </tr>
                            );
                        })}
                    </tbody>
                </table>
            )}

            {confirmDelete && (
                <div className="admin-confirm" role="dialog" aria-label={t("admin.confirm-delete-title")}> 
                    <div>{t("admin.confirm-delete-user", { username: confirmDelete.username })}</div>
                    <div className="invite-actions">
                        <button className="red-button" onClick={() => void handleDelete()}>{t("common.delete")}</button>
                        <button onClick={() => setConfirmDelete(null)}>{t("common.cancel")}</button>
                    </div>
                </div>
            )}

            {confirmRole && (
                <div className="admin-confirm" role="dialog" aria-label={t("admin.confirm-role-title")}>
                    <div>{t("admin.confirm-role", { username: confirmRole.user.username, role: confirmRole.role })}</div>
                    <div className="invite-actions">
                        <button className="selected" onClick={() => void handleRole()}>{t("common.apply")}</button>
                        <button onClick={() => setConfirmRole(null)}>{t("common.cancel")}</button>
                    </div>
                </div>
            )}
        </div>
    );
}

function formatTime(epochMs: number): string {
    return new Date(epochMs).toLocaleString();
}

function errorMessage(error: unknown, t: (key: string, vars?: Record<string, string>) => string): string {
    if (error instanceof ApiError) {
        if (error.code === "forbidden" || error.code === "unauthenticated") {
            return t("admin.error-forbidden");
        }
        if (error.code === "self_delete") {
            return t("admin.cannot-delete-self");
        }
        return error.message;
    }
    return t("admin.error-generic");
}

export default UsersTab;
