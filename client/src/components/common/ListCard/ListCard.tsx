import './ListCard.css';

import Frame from "../Frame/Frame";
import type { NoteBadge } from "../../../api/online";


interface Props {
    modifiedTime?: string;
    desc?: string;
    title: string;
    onClick: ()=>void;
    selected: boolean;
    className?: string;
    badge?: NoteBadge;
    badgeLabel?: string;
}

function ListCard({modifiedTime, desc, title, onClick, selected, className, badge, badgeLabel}: Props) {
    const baseClasses = selected ? "card selected" : "card";
    const additionalClasses = className==undefined ? "" : className;
    return(
        <Frame reactive={true} className={`${ baseClasses } ${ additionalClasses }`} onClick={onClick}>
            <div className="primary">{title}</div>
            <div className="secondary right">{`${modifiedTime ?? ""}`}</div>
            <div className="secondary desc">{desc ?? ""}</div>
            <div className="secondary right note-badge-slot">
                {badge && badgeLabel ? (
                    <span className={`note-badge note-badge-${badge}`}>{badgeLabel}</span>
                ) : null}
            </div>
        </Frame>
    )
}

export default ListCard;
