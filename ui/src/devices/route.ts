// The devices area in the address (Logic's page shows it for `#/devices…`): the list
// `#/devices`, a device - `#/devices/<interface>/<address>`, or a channel's `<address>:<n>` for its device; the
// target of occulited's Status page and Control - and what the list shows (on a device's page too, so its way
// back leads to the list as it was left, even after a reload) - `?q=` the search,
// `filter=` a chip, `room=` and `func=` a room and a function, `view=rooms` the grouping by room -
// so a reload stays where it was, a link from the system's other pages lands on the right one,
// and back and forward walk through what was shown. A hash, so neither the system's web server
// nor its shell has to know (the same shape as homematic-manager's, Logic's and Alarm's).

import {FILTERS, type Filter, type Query} from './model.js';

/** The area's pages (the teach-in and the firmware are addresses below `#/devices`). */
export const PAGES = ['devices'] as const;
export type Page = (typeof PAGES)[number];

export const START: Page = 'devices';

/** The page a hash such as `#/links`, `#links` or `#/devices?q=x` names, or null for none the page has. */
export function parseRoute(hash: string): Page | null {
    const [page = ''] = hash.replace(/^#\/?/, '').replace(/\?.*$/, '').split('/');
    return (PAGES as readonly string[]).includes(page) ? (page as Page) : null;
}

/** The hash of a page. */
export const routeHash = (page: Page) => `#/${page}`;

/** Everything the address says: the page, the device shown, the list's query and its view. */
export interface Route {
    page: Page;
    /** The device's key ("<interface>/<address>"), "" for the list. */
    device: string;
    /** The editor of the rooms and functions (`#/rooms`, a place of its own) instead of the list. */
    taxonomy?: boolean;
    /** The heating groups (`#/groups`, a place of their own) instead of the list. */
    groups?: boolean;
    /** The device firmware (`#/devices/firmware`) instead of the list. */
    firmware?: boolean;
    /** The teach-in dialog over the list (`#/devices/teach-in`). */
    teachIn?: boolean;
    query: Query;
    rooms: boolean;
}

/** The list's query when the address says nothing. */
export const NO_QUERY: Query = {q: '', filter: 'all', room: '', func: ''};

const decode = (s: string) => {
    try {
        return decodeURIComponent(s);
    } catch {
        return s;
    }
};

/** Reads the whole address. */
export function parse(hash: string): Route {
    const page = parseRoute(hash) ?? START;
    const [path = '', search = ''] = hash.replace(/^#\/?/, '').split('?');
    // (the rooms and functions and the groups are places of their own, `#/rooms` and `#/groups`;
    // their former addresses below the devices still name them)
    const top = path.split('/')[0] ?? '';
    const parts = top === 'rooms' || top === 'groups' ? [top] : path.split('/').slice(1).map(decode);
    // a channel's address (`<address>:<n>`, as occulited's Status page and Logic know a channel)
    // names its device
    const address = (parts[1] ?? '').replace(/:\d+$/, '');
    const device = page === 'devices' && parts.length === 2 && parts[0] && address ? `${parts[0]}/${address}` : '';
    const taxonomy = page === 'devices' && parts.length === 1 && parts[0] === 'rooms';
    const teachIn = page === 'devices' && parts.length === 1 && parts[0] === 'teach-in';
    const groups = page === 'devices' && parts.length === 1 && parts[0] === 'groups';
    const firmware = page === 'devices' && parts.length === 1 && parts[0] === 'firmware';
    const p = new URLSearchParams(search);
    const f = p.get('filter') ?? 'all';
    return {
        page,
        device,
        ...(taxonomy ? {taxonomy} : {}),
        ...(teachIn ? {teachIn} : {}),
        ...(groups ? {groups} : {}),
        ...(firmware ? {firmware} : {}),
        query: {
            q: p.get('q') ?? '',
            filter: (FILTERS as readonly string[]).includes(f) ? (f as Filter) : 'all',
            room: p.get('room') ?? '',
            func: p.get('func') ?? '',
        },
        rooms: p.get('view') === 'rooms',
    };
}

/** Writes an address; what is at its default is left out. A device's address keeps the list's query. */
export function format(r: Route): string {
    if (r.page !== 'devices') return routeHash(r.page);
    if (r.taxonomy) return TAXONOMY_HASH;
    if (r.groups) return GROUPS_HASH;
    if (r.firmware) return FIRMWARE_HASH;
    const p = new URLSearchParams();
    if (r.query.q) p.set('q', r.query.q);
    if (r.query.filter !== 'all') p.set('filter', r.query.filter);
    if (r.query.room) p.set('room', r.query.room);
    if (r.query.func) p.set('func', r.query.func);
    if (r.rooms) p.set('view', 'rooms');
    const s = p.toString();
    let path = r.teachIn ? '#/devices/teach-in' : '#/devices';
    if (r.device) {
        const [iface = '', address = ''] = r.device.split('/');
        path += `/${encodeURIComponent(iface)}/${encodeURIComponent(address)}`;
    }
    return s ? `${path}?${s}` : path;
}

/** The address of a device's page, opened from the list as `from` shows it. */
export const deviceHash = (id: string, from?: Route) =>
    format({page: 'devices', device: id, query: from?.query ?? NO_QUERY, rooms: from?.rooms ?? false});

/** The address of the list a device's page leads back to. */
export const listHash = (r: Route) =>
    format({...r, page: 'devices', device: '', taxonomy: false, teachIn: false, groups: false, firmware: false});

/** The address of the teach-in dialog over the list as `from` shows it. */
export const teachInHash = (from: Route) =>
    format({...from, page: 'devices', device: '', taxonomy: false, groups: false, firmware: false, teachIn: true});

/** The address of the editor of the rooms and functions. */
export const TAXONOMY_HASH = '#/rooms';

/** The address of the heating groups. */
export const GROUPS_HASH = '#/groups';

/** The address of the device firmware. */
export const FIRMWARE_HASH = '#/devices/firmware';
