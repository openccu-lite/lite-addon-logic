// "Gerät einstellen" (plan §9.6, flows 4 and 5 of §6): what the settings page does with a device's
// MASTER paramsets besides drawing them - the changes the user made, the save bar's words for
// them, what "Übernehmen" sends (only the changed parameters, each checked against its
// description by the shared package before it goes), "Wie Kanal 1 einstellen" between channels
// with identical descriptions, and the answer of a write in words. The forms themselves and the
// simple view are homematic-device-config's.

import {
    diffParamset,
    enumEncodingFor,
    enumList,
    isWritable,
    sameValue,
    toDisplayValue,
    unitLabel,
    unwrapNumber,
    type DeviceDescription,
    type ParameterDescription,
    type Paramset,
    type ParamsetDescription,
    type ParamsetValue,
    type RpcWriteValue,
    type TranslationLookup,
    type ValidationProblem,
    type Writes,
} from 'homematic-device-config/engine';

import type {T} from './model.js';

/** One MASTER paramset as the daemon reads it: the device's own (index -1) or a channel's. */
export interface Entry {
    address: string;
    index: number;
    /** The channel's type, "" for the device. */
    type: string;
    visible: boolean;
    paramset_id?: string;
    description?: ParamsetDescription;
    values?: Paramset;
    /** Why it could not be read. */
    error?: string;
    /** The channel has the automatic calibration run (its VALUES have SELF_CALIBRATION). */
    calibration?: boolean;
}

/** GET api/v1/devices/<id>/settings. */
export interface DeviceSettings {
    interface: string;
    address: string;
    type: string;
    descriptions: DeviceDescription[];
    paramsets: Entry[];
}

/** The user's changes, by paramset address: parameter -> the value it is to have. */
export type Edits = Record<string, Record<string, ParamsetValue>>;

/** The values a paramset shows: as read, with the user's changes on top. */
export function merged(entry: Entry, edits: Edits): Paramset {
    return {...(entry.values ?? {}), ...(edits[entry.address] ?? {})};
}

/**
 * The changes after a field (or an editor) handed back what it writes: a value equal to the one
 * read is no change any more, so setting a field back makes the save bar forget it.
 */
export function applyWrites(edits: Edits, entry: Entry, writes: Writes): Edits {
    const own = {...(edits[entry.address] ?? {})};
    for (const [param, value] of Object.entries(writes)) {
        const read = entry.values?.[param];
        if (read !== undefined && sameValue(read, value)) delete own[param];
        else own[param] = value;
    }
    const next = {...edits};
    if (Object.keys(own).length > 0) next[entry.address] = own;
    else delete next[entry.address];
    return next;
}

/** How many parameters are changed. */
export const changeCount = (edits: Edits): number =>
    Object.values(edits).reduce((n, e) => n + Object.keys(e).length, 0);

/** One change for the save bar. */
export interface Change {
    address: string;
    param: string;
    before: ParamsetValue | undefined;
    after: ParamsetValue;
}

/** The changes in the page's order: the paramsets as listed, their parameters by name. */
export function changes(settings: DeviceSettings, edits: Edits): Change[] {
    const out: Change[] = [];
    for (const entry of settings.paramsets) {
        const own = edits[entry.address];
        if (!own) continue;
        for (const param of Object.keys(own).sort())
            out.push({address: entry.address, param, before: entry.values?.[param], after: own[param]!});
    }
    return out;
}

/** A paramset's changes as the daemon takes them. */
export interface ParamsetWrite {
    address: string;
    values: Record<string, ParamsetValue>;
}

/** What "Übernehmen" sends, and what the shared package's check found wrong (then nothing is sent). */
export interface Payload {
    paramsets: ParamsetWrite[];
    problems: (ValidationProblem & {address: string})[];
}

const plain = (v: RpcWriteValue): ParamsetValue => (typeof v === 'object' ? unwrapNumber(v)! : v);

/** Only the changed parameters of each paramset, cast and checked against its description. */
export function payload(settings: DeviceSettings, edits: Edits): Payload {
    const out: Payload = {paramsets: [], problems: []};
    const enumAs = enumEncodingFor(settings.interface);
    for (const entry of settings.paramsets) {
        const own = edits[entry.address];
        if (!own || !entry.description) continue;
        const diff = diffParamset(entry.values ?? {}, own, entry.description, {enumAs});
        out.problems.push(...diff.problems.map((p) => ({...p, address: entry.address})));
        if (diff.changed.length === 0) continue;
        const values: Record<string, ParamsetValue> = {};
        for (const param of diff.changed) values[param] = plain(diff.values[param]!);
        out.paramsets.push({address: entry.address, values});
    }
    return out;
}

/** A description in a form two of them can be compared by (the keys sorted at every level). */
function canonical(v: unknown): string {
    if (Array.isArray(v)) return `[${v.map(canonical).join(',')}]`;
    if (v && typeof v === 'object') {
        return `{${Object.keys(v)
            .sort()
            .map((k) => `${JSON.stringify(k)}:${canonical((v as Record<string, unknown>)[k])}`)
            .join(',')}}`;
    }
    return JSON.stringify(v);
}

/**
 * "Wie Kanal n einstellen": for every channel, the first channel before it of the same type with
 * an identical description - only between those is copying safe.
 */
export function twins(entries: Entry[]): Map<string, Entry> {
    const out = new Map<string, Entry>();
    const first = new Map<string, Entry>();
    for (const entry of entries) {
        if (entry.index < 1 || !entry.description || Object.keys(entry.description).length === 0) continue;
        const key = `${entry.type}\n${canonical(entry.description)}`;
        const found = first.get(key);
        if (found) out.set(entry.address, found);
        else first.set(key, entry);
    }
    return out;
}

/** The changes after copying every writable value of `from` (with its changes) onto `to`. */
export function copyFrom(edits: Edits, from: Entry, to: Entry): Edits {
    const source = merged(from, edits);
    const writes: Writes = {};
    for (const [param, parameter] of Object.entries(to.description ?? {})) {
        const v = source[param];
        if (v !== undefined && isWritable(parameter)) writes[param] = v;
    }
    return applyWrites({...edits, [to.address]: {}}, to, writes);
}

/** A value in words: on/off, the enum's entry, a number in its display unit, a special value's name. */
export function formatValue(
    value: ParamsetValue | undefined,
    parameter: ParameterDescription | undefined,
    param: string,
    channelType: string,
    lookup: TranslationLookup | undefined,
    t: T,
    lang: string,
): string {
    if (value === undefined) return '–';
    if (typeof value === 'boolean') return value ? t('on') : t('off');
    if (typeof value === 'string')
        return parameter?.TYPE === 'ENUM' && lookup ? lookup.parameterValue(param, value, channelType) : `"${value}"`;
    const special = parameter?.SPECIAL?.find((s) => s.VALUE === value);
    if (special) return lookup ? lookup.specialValue(param, special.ID, channelType) : special.ID;
    if (parameter?.TYPE === 'ENUM') {
        const name = enumList(parameter)?.[value];
        if (name !== undefined) return lookup ? lookup.parameterValue(param, name, channelType) : name;
        return String(value);
    }
    const shown = toDisplayValue(value, parameter) ?? value;
    const unit = unitLabel(parameter);
    const text = new Intl.NumberFormat(lang, {maximumFractionDigits: 3}).format(shown);
    return unit ? `${text} ${unit}` : text;
}

/** The outcome of one paramset's write, as the daemon answers it. */
export interface Outcome {
    address: string;
    ok: boolean;
    error?: string;
}

/** The answer of "Übernehmen". */
export interface SaveResult {
    results: Outcome[];
    pending: boolean;
}

/** How far a save is, as the daemon streams it: waiting for the interface, then done of total paramsets. */
export interface SaveProgress {
    waiting?: boolean;
    done: number;
    total: number;
    address?: string;
}

/** The save bar's line while a save runs. */
export function progressText(p: SaveProgress, t: T): string {
    if (p.waiting) return t('Waiting for another change to be transmitted…');
    return t('Transmitting {done} of {total}…', {done: Math.min(p.done + 1, p.total), total: p.total});
}

/** The share of a save that is done, 0..1 (the bar under the save bar). */
export const progressShare = (p: SaveProgress | null) => (p && p.total > 0 && !p.waiting ? p.done / p.total : 0);

/** A paramset's place in words: "Gerät" or "Kanal 2". */
export function placeOf(settings: DeviceSettings, address: string, t: T): string {
    const entry = settings.paramsets.find((e) => e.address === address);
    return !entry || entry.index < 1 ? t('Device') : t('Channel {n}', {n: entry.index});
}

/** What became of a write, in one line for the save bar's place: the errors, else whether data waits for the device. */
export function resultText(settings: DeviceSettings, r: SaveResult, t: T): {ok: boolean; text: string} {
    const failed = r.results.filter((o) => !o.ok);
    if (failed.length > 0) {
        return {
            ok: false,
            text: failed
                .map((o) =>
                    t('{place}: not written ({error})', {place: placeOf(settings, o.address, t), error: o.error ?? ''}),
                )
                .join(' · '),
        };
    }
    return {ok: true, text: r.pending ? t('Configuration data ready for transmission') : t('Transmitted')};
}

/** The changes that are kept after a write: those of the paramsets that failed. */
export function keepFailed(edits: Edits, r: SaveResult): Edits {
    const out: Edits = {};
    for (const o of r.results) if (!o.ok && edits[o.address]) out[o.address] = edits[o.address]!;
    return out;
}

/**
 * The parts of the page: the device's own paramsets - its own and the maintenance channel's, where
 * Homematic IP keeps the device's settings - and the channels'; a channel the description hides
 * only in expert mode, as the WebUI does.
 */
export function sections(settings: DeviceSettings, expert: boolean): {device: Entry[]; channels: Entry[]} {
    return {
        device: settings.paramsets.filter((e) => e.index < 1),
        channels: settings.paramsets.filter((e) => e.index >= 1 && (expert || e.visible)),
    };
}
