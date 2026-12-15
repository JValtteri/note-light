import './NoteList.css';

import type { ReactNode } from 'react';
import { Signal } from '@preact/signals-react';
import { useSignals } from "@preact/signals-react/runtime";

import Frame from '../common/Frame/Frame';
import ListCard from '../common/ListCard/ListCard';
import AddCard from '../AddCard/AddCard';

import type { NoteListItem } from '../../api/local';
import { posixToDateAndTime } from '../../utils/utils';
import { useTranslation } from '../../context/TranslationContext';


interface Props {
    items: NoteListItem[];
    show: Signal<{noteID: string, view: string}>;
    onOpenNote: (id: string) => void;
}

function NoteList({items, show, onOpenNote}: Props) {
    useSignals();
    const { t } = useTranslation();

    const sorted = [...items].sort( (b, a) => a.DtModified - b.DtModified );
    const children: ReactNode[] = (
        sorted.map( (item: NoteListItem) => {
            return (
                <ListCard
                    title={item.Title}
                    modifiedTime={posixToDateAndTime(item.DtModified)}
                    desc={""}
                    key={item.ID}
                    onClick={ () => { onOpenNote(item.ID); } }
                    selected={ show.value.noteID == item.ID }
                    className={ "event-list-card" }
                    badge={item.badge}
                    badgeLabel={item.badge ? t(`note.${item.badge}`) : undefined}
                />
            );
        })
    );
    return (
        <Frame reactive={false} className='list-body'>
            {items.length === 0 && <p>no item found</p>}
            {children}
            <AddCard onClick={ () => {
                show.value = showEditor()
            } } />
        </Frame>
    )
}

export default NoteList;


const showEditor = () => ({noteID: "none", view: "editor"});
