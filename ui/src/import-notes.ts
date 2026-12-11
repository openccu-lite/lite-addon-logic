// The import report's notes by what they ask of the reader: most say a program behaves as it did
// on the CCU (calm, no bar), some ask for a look (check, amber), and a program that is not
// imported says why (bad, red). The rows are sorted so that what needs a look comes first.
import {t} from 'occulite-ui/i18n';

import type {Note, ProgramReport} from './model.js';

export type Level = 'bad' | 'check' | 'calm';

/** The levels from the most to the least pressing. */
export const LEVELS: Level[] = ['bad', 'check', 'calm'];

/** The behaviour notes that ask for a look: a command only root could run, a time pattern stored as found. */
const CHECK_NOTES = new Set(['command-root', 'time-pattern']);

/** A note with its level. */
export interface LeveledNote {
    note: Note;
    level: Level;
}

const rank = (l: Level) => LEVELS.indexOf(l);

/**
 * A program's notes, the most pressing first: why it is not imported (bad); why it is imported
 * inactive (check) - except the import's own choice "everything inactive" (calm); its behaviour
 * notes (calm, the few that ask for a look: check).
 */
export function programNotes(p: ProgramReport): LeveledNote[] {
    const out: LeveledNote[] = [];
    for (const note of p.reasons ?? []) out.push({note, level: p.status === 'skipped' ? 'bad' : note.code === 'all-inactive' ? 'calm' : 'check'});
    for (const note of p.notes ?? []) out.push({note, level: CHECK_NOTES.has(note.code) ? 'check' : 'calm'});
    return out.map((n, i) => ({n, i})).sort((a, b) => rank(a.n.level) - rank(b.n.level) || a.i - b.i).map((x) => x.n);
}

/** A program's level: its most pressing note's; a program without notes behaves as on the CCU. */
export function programLevel(p: ProgramReport): Level {
    if (p.status === 'skipped') return 'bad';
    return programNotes(p)[0]?.level ?? 'calm';
}

/** The programs, what needs a look first; within a level in the order of the report. */
export function sortByLevel(programs: ProgramReport[]): ProgramReport[] {
    return programs.map((p, i) => ({p, i, r: rank(programLevel(p))})).sort((a, b) => a.r - b.r || a.i - b.i).map((x) => x.p);
}

/** How many programs each level has. */
export function levelCounts(programs: ProgramReport[]): Record<Level, number> {
    const out: Record<Level, number> = {bad: 0, check: 0, calm: 0};
    for (const p of programs) out[programLevel(p)]++;
    return out;
}

/** A level's count in words, for the line above the table. */
export function levelText(level: Level, n: number): string {
    switch (level) {
        case 'bad':
            return t('{n} not imported', {n});
        case 'check':
            return t('{n} to check', {n});
        default:
            return t('{n} as on the CCU', {n});
    }
}

/** What a level means, for the tooltip of its filter. */
export function levelTitle(level: Level): string {
    switch (level) {
        case 'bad':
            return t('Programs that are not imported, and why.');
        case 'check':
            return t('Programs to look at before they are switched on: a script kept as text, a device missing, a command.');
        default:
            return t('Programs that behave as on the CCU; their notes say where that may surprise.');
    }
}

/** Why a program's result pill says what it says. */
export function statusTitle(p: ProgramReport): string {
    if (p.status === 'skipped') return t('Not imported: the notes say why.');
    if (p.status === 'inactive') return t('Imported inactive: the notes say why.');
    return p.active ? t('Imported active, as it was on the CCU.') : t('Imported inactive, as it was on the CCU.');
}
