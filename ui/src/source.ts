// A program's source: the text of its file as the source editor reads, checks and saves it
// (api/v1/programs/<key>/source), and what the editor says about its state.
import {t} from 'occulite-ui/i18n';

import {ApiError} from './api.js';

/** A program's file and the revision a save of it names. */
export interface Source {
    text: string;
    revision: string;
}

/** What is wrong with a source, at its line (0: not at one line). */
export interface Problem {
    line: number;
    message: string;
}

/** How long the editor waits after a keystroke before it asks the addon to check the text. */
export const CHECK_DELAY = 400;

/** The problems an answer of the check or a refused save lists (none: an empty list). */
export function problemsOf(body: unknown): Problem[] {
    const list = (body as {problems?: unknown} | null)?.problems;
    if (!Array.isArray(list)) return [];
    return list.filter((p): p is Problem => typeof p?.message === 'string').map((p) => ({line: Number.isInteger(p.line) && p.line > 0 ? p.line : 0, message: p.message}));
}

/** What a failed save says: its problems when the text was refused, 'changed' when the program was saved in the meantime, else the error's text. */
export function saveFailure(e: unknown): {changed: boolean; problems: Problem[]; error: string} {
    if (e instanceof ApiError) {
        if (e.status === 409 && e.code === 'changed') return {changed: true, problems: [], error: ''};
        const problems = problemsOf(e.body);
        if (problems.length > 0) return {changed: false, problems, error: ''};
        return {changed: false, problems: [{line: 0, message: e.message}], error: ''};
    }
    return {changed: false, problems: [], error: e instanceof Error ? e.message : String(e)};
}

/** A problem in one line: where it is, and what. */
export function problemText(p: Problem): string {
    return p.line > 0 ? t('Line {line}: {message}', {line: p.line, message: p.message}) : p.message;
}

/** The problems' line: the first one, and how many more there are. */
export function problemsText(problems: Problem[]): string {
    if (problems.length === 0) return '';
    const first = problemText(problems[0]!);
    return problems.length === 1 ? first : first + ' ' + t('(and {n} more)', {n: problems.length - 1}, problems.length - 1);
}

/** The editor's state in a word: the text differs from what is saved, the program was saved by somebody else since, or it was just saved. */
export type SourceState = 'clean' | 'dirty' | 'stale' | 'saved';

export function sourceState(text: string, saved: string, stale: boolean, justSaved: boolean): SourceState {
    if (stale) return 'stale';
    if (text !== saved) return 'dirty';
    return justSaved ? 'saved' : 'clean';
}

export function stateText(state: SourceState): string {
    switch (state) {
        case 'dirty':
            return t('not saved');
        case 'stale':
            return t('changed in the meantime');
        case 'saved':
            return t('saved');
        default:
            return '';
    }
}
