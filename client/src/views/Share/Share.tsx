import { useEffect, useState } from 'react';

import { fetchPublicNote, type PublicNote } from '../../api/client';
import { useTranslation } from '../../context/TranslationContext';
import { setTitle } from '../../components/common/utils';
import { msToSeconds } from '../../api/online';
import { posixToDateAndTime } from '../../utils/utils';
import MarkdownRenderer from '../../components/MarkdownRenderer/MarkdownRenderer';
import Frame from '../../components/common/Frame/Frame';

import './Share.css';

interface Props {
    token: string;
}

/**
 * Ticket 13: the public read-only share page at /s/<token>. No login, no app
 * chrome, no edit controls: the note text, its derived title and the
 * last-modified date — or a branded not-found page for an invalid, revoked or
 * deleted token.
 */
function Share({ token }: Props) {
    const { t } = useTranslation();
    const [note, setNote] = useState<PublicNote | null>(null);
    const [notFound, setNotFound] = useState(false);

    useEffect(() => {
        let cancelled = false;
        setNote(null);
        setNotFound(false);
        fetchPublicNote(token)
            .then((publicNote) => {
                if (cancelled) return;
                setNote(publicNote);
                document.title = setTitle(publicNote.text);
            })
            .catch(() => {
                if (cancelled) return;
                setNotFound(true);
                document.title = t("share.not-found");
            });
        return () => {
            cancelled = true;
        };
    }, [token]); // eslint-disable-line react-hooks/exhaustive-deps

    if (notFound) {
        return (
            <div className="share-page">
                <Frame className="share-card">
                    <h1 className="share-title">{t("share.not-found")}</h1>
                    <p className="share-description">{t("share.not-found-text")}</p>
                </Frame>
            </div>
        );
    }

    if (!note) {
        return (
            <div className="share-page">
                <Frame className="share-card">
                    <p className="share-description">{t("share.loading")}</p>
                </Frame>
            </div>
        );
    }

    return (
        <div className="share-page">
            <Frame className="share-card">
                <h1 className="share-title">{setTitle(note.text)}</h1>
                <div className="share-modified">
                    {t("note.modified")}: {posixToDateAndTime(msToSeconds(note.modified_at))}
                </div>
                <div className="share-body">
                    <MarkdownRenderer content={note.text} />
                </div>
            </Frame>
        </div>
    );
}

export default Share;