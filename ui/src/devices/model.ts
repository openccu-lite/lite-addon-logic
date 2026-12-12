// What the page shows of the daemon's device model: the devices of every interface in one list,
// searched, filtered and grouped by room; the state of each in one word; and the part of the
// system that cannot be read, named the way a user knows it - "Homematic IP", not the interface's
// technical name, which only the expert mode shows.

/** One device as the daemon lists it (internal/model's Device). */
export interface Device {
    /** The device's key, "<interface>/<address>". */
    id: string;
    interface: string;
    address: string;
    type: string;
    /** The name in the system's metadata, "" when it has none. */
    name: string;
    /** Taught in since the addon first read its interface and not named yet: the inbox has it. */
    new?: boolean;
    firmware: string;
    available_firmware?: string;
    update_state?: string;
    update: boolean;
    rooms: string[];
    functions: string[];
    /** The active service datapoints of the maintenance channel. */
    messages: string[];
    channels: number;
    /** Its visible channels but the maintenance channel, with their own names, rooms and functions. */
    channel_list: Channel[];
    /** The function test it offers: an actuator switched and back, a message waited for, or none. */
    test?: 'switch' | 'dimmer' | 'sensor';
    group?: boolean;
    foreign?: boolean;
    stale?: boolean;
    /** The WebUI's "Übertragungsmodus" (expert mode): secured, standard, or none for this interface. */
    transmit_mode?: 'secured' | 'standard';
    /** A delete waits until the device can be reached again; it can be cancelled until then. */
    delete_deferred?: boolean;
    thumb?: string;
    picture?: string;
    description?: Record<string, string>;
    /** The description's RX_MODE: how the device takes configuration data (exact on Homematic, loose on HmIP). */
    rx_mode?: number;
    /** The types of its channels but the maintenance channel, each once. */
    channel_types?: string[];
    /** The maintenance channel's parameters that tell the power supply (LOW_BAT, OPERATING_VOLTAGE…); null while unknown. */
    power_params?: string[] | null;
}

/** A channel of a device (the Posteingang names it with the device). */
export interface Channel {
    address: string;
    index: number;
    name: string;
    rooms: string[];
    functions: string[];
}

export interface Interface {
    name: string;
    up: boolean;
    error?: string;
    cached?: boolean;
    devices: number;
}

/** A room or a function: its path and its name by language. */
export interface Node {
    id: string;
    name: Record<string, string>;
    /** Its own name by language, without its parent's. */
    own?: Record<string, string>;
}

/** The daemon's model (GET api/v1/devices). */
export interface View {
    revision: number;
    devices: Device[];
    interfaces: Interface[];
    rooms: Node[];
    functions: Node[];
    names_error?: string;
    system_error?: string;
}

/** Who is asking. */
export interface Info {
    version: string;
    user: string;
    admin: boolean;
}

/** A translation: the kit's t. */
export type T = (key: string, values?: Record<string, string | number>) => string;

/** The interfaces a user knows by their family's name, in this order. */
const ORDER = ['BidCos-RF', 'HmIP-RF', 'BidCos-Wired', 'VirtualDevices'];

/** The family of an interface, as the page names it; another interface by its own name. */
export function familyOf(iface: string, t: T): string {
    switch (iface) {
        case 'BidCos-RF':
            return 'Homematic';
        case 'HmIP-RF':
            return 'Homematic IP';
        case 'BidCos-Wired':
            return 'Homematic Wired';
        case 'VirtualDevices':
            return t('Groups');
    }
    return iface;
}

/** The families whose devices cannot be read now, in a fixed order (an interface the normal list does not show is left out). */
export function downFamilies(view: View, t: T): string[] {
    const rank = (i: string) => ORDER.indexOf(i) + 1;
    return view.interfaces
        .filter((i) => !i.up && !view.system_error && ORDER.includes(i.name))
        .map((i) => i.name)
        .sort((a, b) => rank(a) - rank(b))
        .map((i) => familyOf(i, t));
}

/**
 * The name a device is shown by: its own, else the WebUI's default name - the type and the
 * serial number ("HmIP-RFUSB 00000000000007"), as the CCU names a device nobody named.
 */
export const displayName = (d: Device): string => d.name || `${d.type} ${d.address}`;

/** The devices the list shows: every interface's but the foreign ones, which only expert mode shows. */
export const listed = (devices: Device[], expert = false): Device[] => devices.filter((d) => expert || !d.foreign);

/**
 * Whether a device is new (the inbox): taught in since the addon first read its interface - the
 * daemon's `new` - and without a name yet. A device that was there when the addon was installed
 * never is, named or not.
 */
export const isNew = (d: Device): boolean => d.new === true && !d.name && !d.group && !d.stale;

/** The filters of the chips. */
export const FILTERS = ['all', 'inbox', 'service', 'update'] as const;
export type Filter = (typeof FILTERS)[number];

/** Whether a device passes a chip's filter. */
export function passes(d: Device, f: Filter): boolean {
    switch (f) {
        case 'inbox':
            return isNew(d);
        case 'service':
            return d.messages.length > 0;
        case 'update':
            return d.update;
    }
    return true;
}

/** How many devices each chip would show. */
export function counts(devices: Device[]): Record<Filter, number> {
    const out = {all: 0, inbox: 0, service: 0, update: 0} as Record<Filter, number>;
    for (const d of devices) for (const f of FILTERS) if (passes(d, f)) out[f]++;
    return out;
}

/** A node's name in a language (en, then any behind it), its path's last part when it has none. */
export function nodeName(nodes: Node[], id: string, lang: string): string {
    const n = nodes.find((x) => x.id === id)?.name ?? {};
    return n[lang] || n.en || Object.values(n).find(Boolean) || id.slice(id.lastIndexOf('/') + 1);
}

/** A device's description (the WebUI's "Bezeichnung") in a language, "" when the system has none. */
export const descriptionOf = (d: Device, lang: string): string => d.description?.[lang] || d.description?.en || '';

const fold = (s: string) => s.normalize('NFD').replace(/\p{M}/gu, '').toLowerCase();

/** The devices a search matches: every word in the name, type, serial number, description, room or function - case and accents ignored. */
export function search(
    devices: Device[],
    query: string,
    view: Pick<View, 'rooms' | 'functions'>,
    lang: string,
): Device[] {
    const words = fold(query).split(/\s+/).filter(Boolean);
    if (words.length === 0) return devices;
    return devices.filter((d) => {
        const text = fold(
            [
                displayName(d),
                d.type,
                d.address,
                descriptionOf(d, lang),
                ...d.rooms.map((r) => nodeName(view.rooms, r, lang)),
                ...d.functions.map((f) => nodeName(view.functions, f, lang)),
            ].join(' '),
        );
        return words.every((w) => text.includes(w));
    });
}

/** What the list shows: the search, a chip's filter, a room, a function. */
export interface Query {
    q: string;
    filter: Filter;
    room: string;
    func: string;
}

/** The devices a query shows, in the list's order. */
export function select(view: View, query: Query, lang: string, expert = false): Device[] {
    const base = listed(view.devices, expert).filter(
        (d) =>
            passes(d, query.filter) &&
            (!query.room || d.rooms.includes(query.room)) &&
            (!query.func || d.functions.includes(query.func)),
    );
    return search(base, query.q, view, lang);
}

/** One room's devices, for the grouping by room; id "" is "without a room". */
export interface Group {
    id: string;
    name: string;
    devices: Device[];
}

/** The devices grouped by room in the rooms' order, a device in each of its rooms; those without one last. */
export function byRoom(devices: Device[], view: Pick<View, 'rooms'>, lang: string, t: T): Group[] {
    const groups: Group[] = [];
    for (const r of view.rooms) {
        const list = devices.filter((d) => d.rooms.includes(r.id));
        if (list.length) groups.push({id: r.id, name: nodeName(view.rooms, r.id, lang), devices: list});
    }
    // a room the tree does not have (a path only the device names)
    const known = new Set(view.rooms.map((r) => r.id));
    const extra = [...new Set(devices.flatMap((d) => d.rooms.filter((r) => !known.has(r))))].sort();
    for (const id of extra)
        groups.push({id, name: nodeName(view.rooms, id, lang), devices: devices.filter((d) => d.rooms.includes(id))});
    const none = devices.filter((d) => d.rooms.length === 0);
    if (none.length) groups.push({id: '', name: t('Without a room'), devices: none});
    return groups;
}

/** A device's state in one word, and how serious it is. */
export interface State {
    key: string;
    tone: 'ok' | 'info' | 'warn' | 'error' | 'muted';
}

/** The service messages in the order of their weight, with the WebUI's words for them. */
const MESSAGE_STATES: [test: (k: string) => boolean, state: State][] = [
    [(k) => k === 'UNREACH', {key: 'Device communication disturbed', tone: 'error'}],
    [(k) => k === 'SABOTAGE' || k === 'STICKY_SABOTAGE', {key: 'Sabotage', tone: 'error'}],
    [
        (k) => k.startsWith('ERROR_') || k === 'FAULT_REPORTING' || k === 'DEVICE_IN_BOOTLOADER',
        {key: 'Fault', tone: 'error'},
    ],
    [(k) => k === 'LOWBAT' || k === 'LOW_BAT', {key: 'Battery status low', tone: 'warn'}],
    [(k) => k === 'STICKY_UNREACH', {key: 'Device communication has been disturbed', tone: 'warn'}],
    [(k) => k === 'CONFIG_PENDING', {key: 'Configuration data ready for transmission', tone: 'warn'}],
    [(k) => k === 'UPDATE_PENDING', {key: 'Update available', tone: 'info'}],
];

/** The words of a service message (its datapoint as written when the page knows none). */
export function messageState(key: string): State {
    for (const [test, state] of MESSAGE_STATES) if (test(key)) return state;
    return {key, tone: 'warn'};
}

/** A device's state: the weightiest of its messages, an update, else "OK"; "Unknown" while its part of the system is down. */
export function stateOf(d: Device): State {
    if (d.stale) return {key: 'Unknown', tone: 'muted'};
    for (const [test, state] of MESSAGE_STATES) if (d.messages.some(test)) return state;
    if (d.update) return {key: 'Update available', tone: 'info'};
    if (d.messages.length) return messageState(d.messages[0]!);
    return {key: 'OK', tone: 'ok'};
}

/** Every message of a device as texts, for the state's tooltip. */
export function stateTexts(d: Device, t: T): string[] {
    const out = d.messages.map((m) => t(messageState(m).key));
    if (d.update) out.push(t('Update available'));
    return out.filter((s, i, a) => a.indexOf(s) === i);
}
