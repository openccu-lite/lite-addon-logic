// Direct links (task 90, read-only): what the daemon's read model answers (internal/links), and
// the list's search, grouping and marks, the output view's words. The device-configuration
// engine's sentences come from the daemon (its Go port, held to the engine's conformance cases);
// what is computed here is only how the page shows them.
import type {Paramset as Values, ParamsetDescription} from 'homematic-device-config/engine';
import {t} from 'occulite-ui/i18n';

import type {Mark, Program} from './model.js';
import {deviceKey, guidanceText, type PendingDeviceState} from './pending-watch.svelte.js';

/** One end of a link, in the user's words. */
export interface LinkEnd {
    address: string;
    name?: string;
    device: string;
    device_name?: string;
    type: string;
    device_type?: string;
    rooms?: string[];
    /** A, B or C of an output (a virtual channel), its output's id, what it switches, its role. */
    letter?: string;
    output?: string;
    family?: string;
    role?: string;
    /** The only virtual channel of its output: nothing to combine, no letter shown. */
    single?: boolean;
    /** A virtual key of the central unit (expert view only). */
    central?: boolean;
}

export interface ProgramRef {
    key: string;
    name: string;
}

export interface SummaryParts {
    profile: string;
    values: string[];
}

/** One link of the list. */
export interface LinkRow {
    interface: string;
    sender: LinkEnd;
    receiver: LinkEnd;
    name?: string;
    description?: string;
    flags: number;
    internal?: boolean;
    profile?: {id: number; key?: string; label: string; description?: string};
    custom: boolean;
    summary: string;
    summaryParts: SummaryParts;
    pending?: boolean;
    /** The sender's and the receiver's devices whose CONFIG_PENDING is set (as the list was read). */
    pending_devices?: string[];
    programs?: ProgramRef[];
    error?: string;
}

export interface LinkList {
    revision: number;
    interfaces: {name: string; read_at: string; error?: string; links: number; revision: string}[];
    links: LinkRow[];
    /** This session may change links (configure and above). */
    can_change?: boolean;
    tier?: string;
}

export interface Paramset {
    values: Values;
    description: ParamsetDescription;
}

export interface EngineEnd {
    address: string;
    type: string;
    parentType: string;
    firmware?: string;
    group?: string;
}

/** One link with what the engine needs to show its profile form. */
export interface LinkDetail extends LinkRow {
    /** The ends as the device-configuration engine takes them. */
    sender_end: EngineEnd;
    receiver_end: EngineEnd;
    types: {receiverType: string; senderType: string};
    receiver_paramset: Paramset;
    sender_paramset?: Paramset;
    queries: {master: Record<string, Paramset>; channelMode: Record<string, string>; linkParamsetId: Record<string, string>; linked: [string, string][]};
    /** The interface's link list this was read from: a plan names it. */
    links_revision: string;
    /** Not made yet: the values are the description's defaults. */
    new?: boolean;
}

/** A reported level: 0..1, the parameter, since when. */
export interface Level {
    value: number;
    param: string;
    at?: string;
}

export interface WeekEntry {
    n: number;
    weekdays: number;
    condition?: string;
    hour: number;
    minute: number;
    astro?: string;
    astro_offset?: number;
    level?: number;
    level_2?: number;
    duration?: number;
    permanent?: boolean;
    targets: number;
}

/** What feeds a virtual channel. */
export interface Feeder {
    kind: 'link' | 'internal' | 'week' | 'program' | 'bridge';
    sender?: string;
    sender_name?: string;
    sender_type?: string;
    sender_class?: string;
    summary?: string;
    custom?: boolean;
    week?: WeekEntry;
    program?: string;
    name?: string;
}

export interface OutputChannel {
    letter?: string;
    address: string;
    name?: string;
    type: string;
    rule?: string;
    rule_2?: string;
    rule_text?: string;
    rule_2_text?: string;
    rule_label?: string;
    rule_2_label?: string;
    /** The rules the channel takes, with the WebUI's words (its family's list). */
    rule_options?: {rule: string; text?: string}[];
    rule_2_options?: {rule: string; text?: string}[];
    level?: Level;
    level_2?: Level;
    powerup?: {jump: string; on_level?: number};
    feeders: Feeder[];
    role?: string;
}

/** The output view's model: what drives this output. */
export interface Output {
    interface: string;
    id: string;
    device: string;
    device_name?: string;
    device_type?: string;
    transmitter?: string;
    transmitter_name?: string;
    family: string;
    combinable: boolean;
    channels: OutputChannel[];
    result?: Level;
    computed?: number;
    week_channel?: string;
    /** The interface's link list as read: a plan made here names it. */
    links_revision?: string;
    errors?: string[];
}

/** How the list is grouped: not at all (a flat table, task 106), by sender, receiver or room. */
export type Grouping = 'none' | 'sender' | 'receiver' | 'room';
export const GROUPINGS: readonly Grouping[] = ['none', 'sender', 'receiver', 'room'];

/** What the list shows: a search, a grouping, one device (devices' jump-in). */
export interface LinksQuery {
    q: string;
    group: Grouping;
    device: string;
}

export const emptyLinksQuery = (): LinksQuery => ({q: '', group: 'none', device: ''});

/** The list's state from the hash's query (`#/links?device=HmIP-RF/0001…&q=flur&group=room`). */
export function parseLinksQuery(hash: string): LinksQuery {
    const out = emptyLinksQuery();
    const i = hash.indexOf('?');
    if (i < 0) return out;
    const p = new URLSearchParams(hash.slice(i + 1));
    out.q = p.get('q') ?? '';
    out.device = p.get('device') ?? '';
    const g = p.get('group') ?? '';
    if ((GROUPINGS as readonly string[]).includes(g)) out.group = g as Grouping;
    return out;
}

/** The hash's query for a list state ('' when it is the default). */
export function linksQueryString(q: LinksQuery): string {
    const p = new URLSearchParams();
    if (q.device) p.set('device', q.device);
    if (q.q) p.set('q', q.q);
    if (q.group !== 'none') p.set('group', q.group);
    const s = p.toString();
    return s ? '?' + s : '';
}

export const sameLinksQuery = (a: LinksQuery, b: LinksQuery) => linksQueryString(a) === linksQueryString(b);

/** A channel's name for the page: its name, else the device's name and the channel number, else the address. */
export function endName(e: LinkEnd): string {
    if (e.name) return e.name;
    const ch = e.address.split(':')[1];
    if (e.device_name) return ch !== undefined ? `${e.device_name}:${ch}` : e.device_name;
    return e.address;
}

/** The link's route item: `<interface>/<sender>/<receiver>`. */
export const linkItem = (row: Pick<LinkRow, 'interface' | 'sender' | 'receiver'>) => `${row.interface}/${row.sender.address}/${row.receiver.address}`;

/** An output's route item: `outputs/<interface>/<id>`. */
export const outputItem = (iface: string, id: string) => `outputs/${iface}/${id}`;

/**
 * The letter and role shown on a receiver: "B · Höchstwert", "" for a plain channel or a lone
 * virtual one; in the expert view with the channel number ("B (3) · Höchstwert").
 */
export function letterText(e: LinkEnd, expert = false): string {
    if (!e.letter || e.single) return '';
    const letter = expert ? `${e.letter} (${e.address.split(':')[1] ?? ''})` : e.letter;
    const role = e.role ? roleText(e.role) : '';
    return role ? `${letter} · ${role}` : letter;
}

/** A derived role in words (plan §3.4). */
export function roleText(role: string): string {
    switch (role) {
        case 'normal':
            return t('Normal');
        case 'minimum':
            return t('Minimum position');
        case 'base':
            return t('Base level');
        case 'cap':
            return t('Cap');
        case 'enable':
            return t('Enable');
        case 'block':
            return t('Block');
        case 'range':
            return t('Range');
        case 'keys':
            return t('Keys first');
        case 'override':
            return t('Program override');
    }
    return '';
}

/** The device names of a link's two ends, by device address (for the config-pending notice). */
export function endDevices(row: LinkRow): Record<string, string> {
    const out: Record<string, string> = {};
    for (const e of [row.sender, row.receiver]) if (e.device_name) out[e.device] = e.device_name;
    return out;
}

/** The devices of link ends, each once, with their names (a result's config-pending notice). */
export function endsDevices(ends: readonly LinkEnd[]): {devices: string[]; names: Record<string, string>} {
    const names: Record<string, string> = {};
    for (const e of ends) if (e.device_name) names[e.device] = e.device_name;
    return {devices: [...new Set(ends.map((e) => e.device))], names};
}

/** The devices of an output view's config-pending notice: the actuator, then the senders linked to its channels. */
export function outputDevices(o: Output): string[] {
    const senders = o.channels.flatMap((c) => c.feeders.filter((f) => f.kind === 'link' && f.sender).map((f) => f.sender!.split(':')[0]!));
    return [...new Set([o.device, ...senders])];
}

/** Their names, by device address, where the output knows them (the actuator's). */
export function outputNames(o: Output): Record<string, string> {
    return o.device_name ? {[o.device]: o.device_name} : {};
}

/** A row's "waiting for device" pill: per device that waits, named, what to do about it - live where the devices
 * were asked since the list was read; "transmitted" once all of them took their data. */
export function pendingMark(row: LinkRow, live: Record<string, PendingDeviceState> = {}): Mark | null {
    const devices = row.pending_devices ?? [];
    if (devices.length === 0) {
        return row.pending ? {id: 'pending', label: t('waiting for device'), kind: 'warn', title: t('The device has not taken its configuration yet.')} : null;
    }
    const states = devices.map((d) => live[deviceKey(row.interface, d)]);
    const done = states.every((s) => s !== undefined && !s.pending);
    const lines = devices.map((d, i) => {
        const s = states[i];
        const end = [row.sender, row.receiver].find((e) => e.device === d);
        const name = s?.name || end?.device_name || d;
        const what = s === undefined ? t('The device has not taken its configuration yet.') : s.pending ? guidanceText(s) : t('transmitted');
        return `${name}: ${what}`;
    });
    return {id: 'pending', label: done ? t('transmitted') : t('waiting for device'), kind: done ? 'ok' : 'warn', title: lines.join('\n')};
}

/**
 * The marks of a link row, what needs attention first. The letter of a virtual channel is not one
 * of them: the list has a column of its own for it (task 106), the link's page names it with the
 * receiver.
 */
export function linkMarks(row: LinkRow, live: Record<string, PendingDeviceState> = {}): Mark[] {
    const out: Mark[] = [];
    if (row.error) out.push({id: 'error', label: t('not readable'), kind: 'bad', title: row.error});
    const n = row.programs?.length ?? 0;
    if (n) out.push({id: 'program', label: t('also: {n} programs', {n}, n), kind: 'warn', title: t('Also switched by: {names}', {names: row.programs!.map((p) => p.name).join(', ')})});
    const waiting = pendingMark(row, live);
    if (waiting) out.push(waiting);
    if (row.custom) out.push({id: 'expert', label: t('Expert'), kind: 'lgc-pill-expert', title: t('The values match no profile: own setting (expert).')});
    if (row.internal) out.push({id: 'internal', label: t('internal'), kind: '', title: t("A link inside one device: its own keys to its output.")});
    if (row.sender.central) out.push({id: 'central', label: t('central'), kind: '', title: t("A virtual key of the central unit as the sender.")});
    return out;
}

function haystack(row: LinkRow): string {
    const ends = [row.sender, row.receiver].flatMap((e) => [e.name, e.device_name, e.address, e.type, e.device_type, ...(e.rooms ?? [])]);
    return [...ends, row.name, row.description, row.summary, row.profile?.label].filter(Boolean).join('\n').toLowerCase();
}

/** One group of the list. */
export interface LinkGroup {
    id: string;
    title: string;
    /** The output view the group's receiver belongs to (grouping by receiver). */
    output?: {iface: string; id: string};
    rows: LinkRow[];
}

/**
 * The list as shown: narrowed by the query (device, search), grouped and sorted; not grouped, it is
 * one group without a title, by sender and receiver. A device's own
 * links (its keys to its output) and links from the central unit's virtual keys are shown in the
 * expert view, and on that device's own list.
 */
export function linkGroups(rows: readonly LinkRow[], q: LinksQuery, language: string, expert = false): LinkGroup[] {
    const words = q.q.toLowerCase().split(/\s+/).filter(Boolean);
    const [devIface, devAddr] = q.device.includes('/') ? [q.device.slice(0, q.device.indexOf('/')), q.device.slice(q.device.indexOf('/') + 1)] : ['', q.device];
    const shown = rows.filter((r) => {
        if (q.device && !((!devIface || r.interface === devIface) && (r.sender.device === devAddr || r.receiver.device === devAddr))) return false;
        if ((r.internal || r.sender.central) && !expert && !q.device) return false;
        if (words.length) {
            const h = haystack(r);
            if (!words.every((w) => h.includes(w))) return false;
        }
        return true;
    });
    const groups = new Map<string, LinkGroup>();
    const add = (id: string, title: string, row: LinkRow, output?: LinkGroup['output']) => {
        let g = groups.get(id);
        if (!g) groups.set(id, (g = {id, title, rows: [], ...(output ? {output} : {})}));
        g.rows.push(row);
    };
    const noRoom = t('No room');
    for (const r of shown) {
        if (q.group === 'room') {
            const rooms = new Set([...(r.receiver.rooms ?? []), ...(r.sender.rooms ?? [])]);
            if (rooms.size === 0) add('room:', noRoom, r);
            for (const room of rooms) add('room:' + room, room, r);
        } else if (q.group === 'none') {
            add('', '', r);
        } else if (q.group === 'receiver') {
            const out = r.receiver.output && !r.receiver.single ? {iface: r.interface, id: r.receiver.output} : undefined;
            add(`${r.interface}/${r.receiver.address}`, endName(r.receiver), r, out);
        } else {
            add(`${r.interface}/${r.sender.address}`, endName(r.sender), r);
        }
    }
    const collator = new Intl.Collator(language, {numeric: true, sensitivity: 'base'});
    // in a group by the other end; flat by sender, then receiver
    const other = q.group === 'sender' || q.group === 'none' ? 'receiver' : 'sender';
    const list = [...groups.values()];
    const byName = (a: LinkRow, b: LinkRow) => (q.group === 'none' ? collator.compare(endName(a.sender), endName(b.sender)) : 0) || collator.compare(endName(a[other]), endName(b[other]));
    for (const g of list) g.rows.sort((a, b) => byName(a, b) || collator.compare(a.sender.address, b.sender.address));
    return list.sort((a, b) => (a.id === 'room:' ? 1 : b.id === 'room:' ? -1 : collator.compare(a.title, b.title)));
}

/** One line of the links table: a link, or a group's heading with its links as the lines below it. */
export interface LinkLine {
    id: string;
    link?: LinkRow;
    group?: LinkGroup;
    links?: LinkLine[];
}

/**
 * The table's lines: one per group with its links below (`grouped`), else every link once, in the
 * groups' order (a link of two rooms is in both groups, but once in a flat table).
 */
export function linkLines(groups: readonly LinkGroup[], grouped: boolean): LinkLine[] {
    if (grouped) return groups.map((g) => ({id: 'group:' + g.id, group: g, links: g.rows.map((r) => ({id: g.id + '|' + linkItem(r), link: r}))}));
    const seen = new Set<string>();
    const out: LinkLine[] = [];
    for (const g of groups)
        for (const r of g.rows) {
            const id = linkItem(r);
            if (seen.has(id)) continue;
            seen.add(id);
            out.push({id, link: r});
        }
    return out;
}

const RULE_WORDS: Record<string, string> = {
    LOGIC_OR: 'OR',
    LOGIC_AND: 'AND',
    LOGIC_XOR: 'XOR',
    LOGIC_NOR: 'NOR',
    LOGIC_NAND: 'NAND',
    LOGIC_ORINVERS: 'OR_INVERS',
    LOGIC_ANDINVERS: 'AND_INVERS',
    LOGIC_PLUS: 'PLUS',
    LOGIC_MINUS: 'MINUS',
    LOGIC_MUL: 'MULTI',
    LOGIC_PLUSINVERS: 'PLUS_INVERS',
    LOGIC_MINUSINVERS: 'MINUS_INVERS',
    LOGIC_MULINVERS: 'MULTI_INVERS',
    LOGIC_INVERSPLUS: 'INVERS_PLUS',
    LOGIC_INVERSMINUS: 'INVERS_MINUS',
    LOGIC_INVERSMUL: 'INVERS_MULTI',
};

/** A rule's short word for the formula: OR, AND, OR_INVERS … - the WebUI's own names, untranslated. */
export function ruleWord(rule: string | undefined): string {
    if (rule === 'LOGIC_INACTIVE') return t('inactive');
    return (rule && RULE_WORDS[rule]) || '?';
}

/** The formula of an output in the WebUI's words: `((0 OR A) AND B) OR C`. */
export function formula(channels: readonly Pick<OutputChannel, 'letter' | 'rule'>[]): string {
    let f = '0';
    for (const c of channels) {
        if (!c.letter) continue;
        if (c.rule === 'LOGIC_INACTIVE') continue;
        f = `(${f} ${ruleWord(c.rule)} ${c.letter})`;
    }
    return f.replace(/^\((.*)\)$/, '$1');
}

/** A level in words: on/off for a switch, a percentage otherwise. */
export function levelText(value: number | undefined, family: string): string {
    if (value === undefined || value === null) return '–';
    if (family === 'switch') return value > 0 ? t('on') : t('off');
    return `${Math.round(value * 1000) / 10} %`;
}

/** The time a level was reported, as the clock shows it. */
export function reportTime(iso: string | undefined, language: string): string {
    if (!iso) return '';
    const d = new Date(iso);
    if (Number.isNaN(d.getTime())) return '';
    return d.toLocaleTimeString(language === 'de' ? 'de-DE' : 'en-GB', {hour: '2-digit', minute: '2-digit', second: '2-digit'});
}

const DAYS = ['sun', 'mon', 'tue', 'wed', 'thu', 'fri', 'sat'];

/** A weekday mask (bit 0 Sunday … bit 6 Saturday) in words: "Mo–Fr", "Sa, Su", "every day". */
export function weekdaysText(mask: number): string {
    if ((mask & 127) === 127) return t('every day');
    const order = [1, 2, 3, 4, 5, 6, 0];
    const on = order.filter((d) => mask & (1 << d));
    // a run of three or more days is "first–last"
    const parts: string[] = [];
    for (let i = 0; i < on.length; ) {
        let j = i;
        while (j + 1 < on.length && order.indexOf(on[j + 1]!) === order.indexOf(on[j]!) + 1) j++;
        const name = (d: number) => t('day.' + DAYS[d]!);
        if (j - i >= 2) parts.push(`${name(on[i]!)}–${name(on[j]!)}`);
        else for (let k = i; k <= j; k++) parts.push(name(on[k]!));
        i = j + 1;
    }
    return parts.join(', ');
}

const pad = (n: number) => String(n).padStart(2, '0');

/** A week-program entry in words: "Mo–Fr 06:30: on", "Sa, Su sunset +15 min: 40 %". */
export function weekEntryText(e: WeekEntry, family: string): string {
    let when = `${pad(e.hour)}:${pad(e.minute)}`;
    if (e.condition && e.condition !== 'FIXED') {
        const astro = e.astro === 'SUNSET' ? t('sunset') : t('sunrise');
        const off = e.astro_offset ? ` ${e.astro_offset > 0 ? '+' : '−'}${Math.abs(e.astro_offset) * 10} min` : '';
        when = e.condition === 'ASTRO' ? astro + off : `${when} / ${astro}${off}`;
    }
    let what = levelText(e.level, family);
    if (!e.permanent && e.duration) what += ' ' + t('for {d}', {d: durationText(e.duration)});
    return `${weekdaysText(e.weekdays)} ${when}: ${what}`;
}

/** A duration in seconds, short: "90 s", "5 min", "2 h". */
export function durationText(seconds: number): string {
    if (seconds < 60 || seconds % 60) return `${Math.round(seconds * 10) / 10} s`;
    if (seconds < 3600 || seconds % 3600) return `${seconds / 60} min`;
    return `${seconds / 3600} h`;
}

/** A feeder in words, for the output view. */
export function feederText(f: Feeder, family: string): string {
    switch (f.kind) {
        case 'week':
            return f.week ? t('Week program') + ': ' + weekEntryText(f.week, family) : t('Week program');
        case 'program':
            return t('Program') + ' „' + (f.name ?? f.program ?? '') + '“';
        default:
            return (f.sender_name || f.sender || '') + (f.summary ? ` (${f.summary})` : '');
    }
}

/** The power-up action in words: "off", "on 40 %", or the device's own name for it. */
export function powerupText(p: OutputChannel['powerup'], family: string): string {
    if (!p) return '–';
    const jump = p.jump.toUpperCase();
    if (jump === 'OFF') return t('off');
    if (jump === 'ON') return p.on_level !== undefined && family !== 'switch' ? `${t('on')} ${levelText(p.on_level, family)}` : t('on');
    if (jump === 'ONDELAY' || jump === 'OFFDELAY') return t('delay');
    return p.jump;
}

/** The channels a program's activities write ("Interface/ADDRESS:CH"), the ones the link list compares with. */
export function programChannels(p: Pick<Program, 'rules'>): string[] {
    const out = new Set<string>();
    for (const rule of p.rules)
        for (const a of rule.then) {
            if (a.kind === 'set' && a.device) out.add(`${a.device.interface}/${a.device.address}`);
            else if (a.kind === 'channel' && a.channel) out.add(a.channel);
        }
    return [...out].sort();
}

/** One output of a device (api/v1/outputs?device=): its virtual channels and the channel that reports it. */
export interface OutputRef {
    interface: string;
    id: string;
    name?: string;
    family: string;
    combinable: boolean;
    channels: string[];
    transmitter?: string;
}

/** The channels a program's conditions and triggers read, as `Interface/ADDRESS:CH`. */
export function conditionChannels(p: Pick<Program, 'rules'>): string[] {
    const out = new Set<string>();
    for (const rule of p.rules) for (const g of rule.when?.groups ?? []) for (const l of g.lines) if (l.device) out.add(`${l.device.interface}/${l.device.address}`);
    return [...out].sort();
}

/**
 * A condition on a virtual channel (A, B or C of an output that combines them) reads an input,
 * not the output: the channel that reports the output is the transmitter (links-plan §1.6). The
 * answer maps each such channel to its output; channels of no such output are left out.
 */
export function virtualReads(channels: readonly string[], outputs: readonly OutputRef[]): Record<string, OutputRef> {
    const out: Record<string, OutputRef> = {};
    for (const c of channels) {
        const iface = c.slice(0, c.indexOf('/'));
        const addr = c.slice(c.indexOf('/') + 1);
        const o = outputs.find((x) => x.interface === iface && x.combinable && x.transmitter && x.channels.includes(addr));
        if (o) out[c] = o;
    }
    return out;
}
