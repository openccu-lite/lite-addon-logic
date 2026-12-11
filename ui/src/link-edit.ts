// The link editor's part that is not drawn (task 91): what a change writes, the plan the daemon
// checks and applies (internal/links: add, link, info, remove), the results in words, and the
// journal's entries. The profile writes come from homematic-device-config's engine in the editor
// (LinkForm); the daemon checks every value against the descriptions before anything goes out.
import {t} from 'occulite-ui/i18n';

import {endName, type LinkEnd} from './links.js';

/** A value as a paramset holds it. */
export type Value = string | number | boolean;
export type Values = Record<string, Value>;

/** One step of a plan, as the daemon takes it. */
export interface Step {
    op: 'add' | 'link' | 'info' | 'remove' | 'master' | 'level';
    sender?: string;
    receiver?: string;
    side?: 'receiver' | 'sender';
    name?: string;
    description?: string;
    values?: Record<string, unknown>;
    channel?: string;
    parameter?: string;
    value?: unknown;
}

export interface Plan {
    interface: string;
    revision?: string;
    steps: Step[];
}

export interface StepResult {
    step: Step;
    status: 'done' | 'pending' | 'failed' | 'undone' | 'skipped';
    error?: string;
    differs?: string[];
}

export interface PlanResult {
    interface: string;
    status: 'done' | 'pending' | 'failed';
    steps: StepResult[];
    rolled_back?: boolean;
    undo_errors?: string[];
    revision: string;
}

/** A removed link and the plan that makes it again. */
export interface Snapshot {
    interface: string;
    sender: string;
    receiver: string;
    name?: string;
    description?: string;
    undo: Plan;
}

const BOOLS: Record<string, boolean> = {true: true, false: false};

function same(a: unknown, b: unknown): boolean {
    if (typeof a === 'number' && typeof b === 'number') return Math.abs(a - b) <= 1e-9 * Math.max(1, Math.abs(a));
    if (typeof a === 'boolean' || typeof b === 'boolean') {
        // a select's "true" and a stored 1 are the same as true
        const bool = (x: unknown) => (typeof x === 'boolean' ? x : typeof x === 'number' ? x !== 0 : typeof x === 'string' ? BOOLS[x] : undefined);
        const x = bool(a);
        return x !== undefined && x === bool(b);
    }
    return String(a) === String(b);
}

/** What an edit changes against the values the link has: only the parameters that differ. */
export function changedWrites(original: Record<string, unknown>, edited: Values): Values {
    const out: Values = {};
    for (const [k, v] of Object.entries(edited)) if (!(k in original) || !same(original[k], v)) out[k] = v;
    return out;
}

/** The name a new link is proposed: "<sender> mit <receiver>". */
export const proposedName = (sender: LinkEnd, receiver: LinkEnd) => t('{sender} with {receiver}', {sender: endName(sender), receiver: endName(receiver)});

/** What the editor hands over to be written. */
export interface Edit {
    /** The receiver's values to write: a new link all the profile sets, an existing one what changed. */
    receiver: Values;
    sender: Values;
}

/** The plan of a new link to one or more receivers: each made with its name, then its values. */
export function createPlan(iface: string, revision: string, sender: string, receivers: {address: string; name: string; description: string}[], edit: Edit): Plan {
    const steps: Step[] = [];
    for (const r of receivers) {
        steps.push({op: 'add', sender, receiver: r.address, name: r.name, description: r.description});
        if (Object.keys(edit.receiver).length) steps.push({op: 'link', sender, receiver: r.address, side: 'receiver', values: {...edit.receiver}});
        if (Object.keys(edit.sender).length) steps.push({op: 'link', sender, receiver: r.address, side: 'sender', values: {...edit.sender}});
    }
    return {interface: iface, revision, steps};
}

/** The plan of a change to a link: its values (both sides) and its name and description where they changed. */
export function changePlan(iface: string, revision: string, sender: string, receiver: string, edit: Edit, info?: {name: string; description: string}): Plan {
    const steps: Step[] = [];
    if (Object.keys(edit.receiver).length) steps.push({op: 'link', sender, receiver, side: 'receiver', values: {...edit.receiver}});
    if (Object.keys(edit.sender).length) steps.push({op: 'link', sender, receiver, side: 'sender', values: {...edit.sender}});
    if (info) steps.push({op: 'info', sender, receiver, name: info.name, description: info.description});
    return {interface: iface, revision, steps};
}

/** One line per receiver of a plan's result. */
export interface ResultLine {
    receiver: string;
    status: 'done' | 'pending' | 'failed';
    text: string;
}

/** The result per receiver, in words: set up, waits for the device, failed (and undone). */
export function resultLines(res: PlanResult): ResultLine[] {
    const by = new Map<string, StepResult[]>();
    for (const s of res.steps) {
        const r = s.step.receiver ?? s.step.channel ?? '';
        by.set(r, [...(by.get(r) ?? []), s]);
    }
    const out: ResultLine[] = [];
    for (const [receiver, steps] of by) {
        const failed = steps.find((s) => s.status === 'failed');
        if (failed || res.status === 'failed') {
            const why = failed?.error ?? res.steps.find((s) => s.status === 'failed')?.error ?? '';
            out.push({receiver, status: 'failed', text: failed ? t('failed: {error}', {error: why}) : t('not done: another step failed')});
        } else if (steps.some((s) => s.status === 'pending')) {
            out.push({receiver, status: 'pending', text: t('waits for the device: press a key on it, or wait until it wakes up')});
        } else {
            const differs = steps.flatMap((s) => s.differs ?? []);
            out.push({receiver, status: 'done', text: differs.length ? t('set up; read back otherwise: {names}', {names: differs.join(', ')}) : t('set up')});
        }
    }
    return out;
}

/** The whole result in one sentence (the notice above the lines). */
export function resultText(res: PlanResult): string {
    if (res.status === 'failed') {
        if (res.undo_errors?.length) return t('Failed, and not everything could be undone: {errors}', {errors: res.undo_errors.join('; ')});
        return res.rolled_back ? t('Failed: nothing was kept, what was done before is undone.') : t('Failed.');
    }
    if (res.status === 'pending') return t('Done; a device has not taken it yet.');
    return t('Done.');
}

/** One entry of the link journal. */
export interface JournalEntry {
    at: string;
    user?: string;
    action: 'create' | 'change' | 'delete' | 'rule' | 'completed' | 'failed' | 'bridge-create' | 'bridge' | 'bridge-delete' | 'bridge-import';
    interface: string;
    sender?: string;
    receiver?: string;
    channel?: string;
    sender_name?: string;
    receiver_name?: string;
    status?: 'done' | 'pending' | 'failed';
    before?: JournalState;
    after?: JournalState;
    note?: string;
    /** A note the page words in its language: 'assistant-proposed', 'assistant-undone'. */
    note_key?: string;
}

export interface JournalState {
    name?: string;
    description?: string;
    summary?: Record<string, string>;
    values?: Record<string, unknown>;
    sender_values?: Record<string, unknown>;
}

/** What a journal entry did, in words. */
export function journalAction(e: JournalEntry): string {
    const failed = e.status === 'failed';
    switch (e.action) {
        case 'create':
            return failed ? t('creating failed') : t('created');
        case 'change':
            return failed ? t('change failed') : t('changed');
        case 'delete':
            return failed ? t('deleting failed') : t('deleted');
        case 'rule':
            return failed ? t('rule change failed') : t('rule changed');
        case 'completed':
            return t('taken by the device');
        case 'failed':
            return t('given up');
        case 'bridge-create':
            return failed ? t('bridge: creating failed') : t('bridge: created');
        case 'bridge':
            return failed ? t('bridge: writing failed') : t('bridge: written');
        case 'bridge-delete':
            return failed ? t('bridge: removing failed') : t('bridge: removed');
        case 'bridge-import':
            return t('bridge: taken over from longpressdim');
    }
    return e.action;
}

/** The link (or channel) an entry is about. */
export function journalSubject(e: JournalEntry): string {
    if (e.channel) return e.receiver_name || e.channel;
    return `${e.sender_name || e.sender || ''} → ${e.receiver_name || e.receiver || ''}`;
}

const shown = (v: unknown) => (typeof v === 'number' ? String(Math.round(v * 1000) / 1000) : String(v));

/** Before and after in words: the summaries where there are, else the values that changed. */
export function journalChange(e: JournalEntry, language: string): string {
    const lang = language === 'de' ? 'de' : 'en';
    const sum = (s?: JournalState) => s?.summary?.[lang] ?? s?.summary?.de ?? '';
    const b = sum(e.before);
    const a = sum(e.after);
    const parts: string[] = [];
    if (e.action === 'delete') return b;
    if (b && a && b !== a) parts.push(`${b} → ${a}`);
    else if (a && e.action === 'create') parts.push(a);
    const vals = {...(e.after?.values ?? {}), ...(e.after?.sender_values ?? {})};
    const old = {...(e.before?.values ?? {}), ...(e.before?.sender_values ?? {})};
    if (e.action !== 'create' && (!b || b === a)) {
        const keys = Object.keys(vals).filter((k) => k !== 'UI_HINT').sort();
        for (const k of keys) parts.push(k in old ? `${k} ${shown(old[k])} → ${shown(vals[k])}` : `${k} ${shown(vals[k])}`);
    }
    if (e.before?.name !== undefined && e.after?.name !== undefined && e.before.name !== e.after.name && e.action === 'change')
        parts.push(t('name: {before} → {after}', {before: e.before.name || '–', after: e.after.name || '–'}));
    return parts.join('; ');
}

/** The journal's note keys in the words of the page. */
const noteKeys: Record<string, string> = {
    'assistant-proposed': 'proposed by the assistant',
    'assistant-undone': "the assistant's proposal undone",
};

/** An entry's note in the page's language: the keyed note, then the note as written (a bridge's name, a
 * device's fault). Entries written before the keys have the assistant's notes in English in `note`; they are
 * worded too. */
export function journalNote(e: JournalEntry): string {
    const parts: string[] = [];
    const keyed = e.note_key ? noteKeys[e.note_key] : undefined;
    if (keyed) parts.push(t(keyed));
    let note = e.note ?? '';
    for (const text of Object.values(noteKeys)) {
        if (note === text || note.startsWith(text + '; ')) {
            parts.push(t(text));
            note = note.slice(text.length + 2);
            break;
        }
    }
    if (note) parts.push(note);
    return parts.join('; ');
}

/** When an entry was, as the clock shows it. */
export function journalTime(iso: string, language: string): string {
    const d = new Date(iso);
    if (Number.isNaN(d.getTime())) return iso;
    return d.toLocaleString(language === 'de' ? 'de-DE' : 'en-GB', {dateStyle: 'short', timeStyle: 'medium'});
}

/** The query of a new link's route (`new?sender=HmIP-RF/0001:1&receiver=…&profile=12`). */
export interface NewLink {
    iface: string;
    /** The first sender ('' for none). */
    sender: string;
    /** Every sender (task 97: several with several receivers); the first is `sender`. */
    senders?: string[];
    receivers: string[];
    profile?: number;
}

/** Reads a new link's route item; '' parts where it names none. */
export function parseNewLink(item: string): NewLink {
    const out: NewLink = {iface: '', sender: '', senders: [], receivers: []};
    const i = item.indexOf('?');
    if (i < 0) return out;
    const p = new URLSearchParams(item.slice(i + 1));
    const split = (v: string) => (v.includes('/') ? [v.slice(0, v.indexOf('/')), v.slice(v.indexOf('/') + 1)] : ['', v]);
    for (const v of p.getAll('sender')) {
        const [si, sa] = split(v);
        if (sa && (!out.iface || si === out.iface || !si) && !out.senders!.includes(sa)) {
            out.iface ||= si ?? '';
            out.senders!.push(sa);
        }
    }
    out.sender = out.senders![0] ?? '';
    for (const r of p.getAll('receiver')) {
        const [ri, ra] = split(r);
        if (ra && (!out.iface || ri === out.iface || !ri)) {
            out.iface ||= ri ?? '';
            out.receivers.push(ra);
        }
    }
    const prof = Number(p.get('profile'));
    if (p.has('profile') && Number.isInteger(prof)) out.profile = prof;
    return out;
}

/** The route item of a new link. */
export function newLinkItem(n: NewLink): string {
    const p = new URLSearchParams();
    for (const s of n.senders?.length ? n.senders : n.sender ? [n.sender] : []) p.append('sender', `${n.iface}/${s}`);
    for (const r of n.receivers) p.append('receiver', `${n.iface}/${r}`);
    if (n.profile !== undefined) p.set('profile', String(n.profile));
    const s = p.toString();
    return s ? 'new?' + s : 'new';
}
