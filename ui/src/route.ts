// The page in the address (task 62; occulited B-184 began it): the hash names the tab and, where
// a tab shows one thing of many, which - `#/programs/<key>` is a program open, `#/history/<key>`
// the history of one program. The same shape as homematic-manager's `#/<interface>/<tab>`: a
// hash, so neither the system's web server nor its shell has to know. A reload stays where it
// was, a link opens it, back and forward walk through what was shown. openccu-lite links to the
// import as `/addons/logic/#/import` (the manifest's ui.regadom_import_url).

/** Where the page is: a tab, and the program it shows there ('' for none). */
export interface Route {
    tab: string;
    item: string;
}

/** The tabs that can name a program (or, `#/variables/<key>`, a variable) after them. */
const WITH_ITEM = ['programs', 'history', 'variables'];

/**
 * The areas that own what follows their name in the address: `#/devices/…` is the device area's
 * to read and to write. Its item is that rest as it stands (path and query), and the page never
 * puts it right - only the area knows its spelling.
 */
export const OWN_HASH: readonly string[] = ['devices', 'rooms', 'groups'];

/**
 * The rooms and functions and the groups were pages below the devices until they got places of
 * their own: `#/devices/rooms` is `#/rooms` now, `#/devices/groups` is `#/groups`. An old
 * address (a bookmark, a link of the system's pages) is put right in place.
 */
export function currentHash(hash: string): string {
    const m = /^#\/?devices\/(rooms|groups)(?=$|\?)/.exec(hash);
    return m ? '#/' + m[1] + hash.slice(m[0].length) : hash;
}

// The direct links (task 90): `#/links/<interface>/<sender>/<receiver>` is one link,
// `#/outputs/<interface>/<output>` the output view - shown in the links tab, so its item is
// `outputs/<interface>/<output>`. Their items have several parts, each encoded on its own.
// `#/links/new?sender=<iface/address>&receiver=…&profile=<id>` is the editor on a new link (task
// 91: lite-addon-devices' "make a link" and the assistant's "open in the editor" come here, so its
// query is part of the item), `#/links/journal` the record of the changes. `#/bridges` lists the
// bridges across interfaces, `#/bridges/new` makes one, `#/bridges/<id>` is one - also in the
// links tab, item `bridges`, `bridges/new`, `bridges/<id>`.

function decode(part: string): string {
    try {
        return decodeURIComponent(part);
    } catch {
        return '';
    }
}

/** The route a hash such as `#/import`, `#import` or `#/programs/licht-aus` names, or null for none the page has. */
export function parseRoute(hash: string, tabs: readonly string[]): Route | null {
    hash = currentHash(hash);
    const query = hash.includes('?') ? hash.slice(hash.indexOf('?')) : '';
    const [tab = '', item = '', ...more] = hash.replace(/^#\/?/, '').replace(/\?.*$/, '').split('/');
    if (tab === 'outputs' && tabs.includes('links')) {
        const parts = [item, ...more].map(decode);
        // (?rule=<address>: that channel's rule editor opens at once)
        const rule = new URLSearchParams(query).get('rule');
        const ok = parts.length === 2 && parts.every(Boolean);
        return {tab: 'links', item: ok ? ['outputs', ...parts].join('/') + (rule ? '?rule=' + rule : '') : ''};
    }
    if (tab === 'bridges' && tabs.includes('links')) {
        const id = decode(item);
        return {tab: 'links', item: more.length === 0 && (id || !item) ? (id ? 'bridges/' + id : 'bridges') : ''};
    }
    if (!tabs.includes(tab)) return null;
    if (OWN_HASH.includes(tab)) return {tab, item: hash.replace(/^#\/?/, '').slice(tab.length).replace(/^\//, '')};
    if (tab === 'links') {
        if (item === 'new' && more.length === 0) return {tab, item: 'new' + query};
        if (item === 'journal' && more.length === 0) return {tab, item: 'journal'};
        const parts = [item, ...more].map(decode);
        return {tab, item: parts.length === 3 && parts.every(Boolean) ? parts.join('/') : ''};
    }
    return {tab, item: WITH_ITEM.includes(tab) ? decode(item) : ''};
}

/** The hash for a route. */
export function routeHash(route: Route): string {
    if (OWN_HASH.includes(route.tab)) return `#/${route.tab}` + (route.item ? (route.item.startsWith('?') ? '' : '/') + route.item : '');
    if (route.tab === 'links' && (route.item === 'journal' || route.item === 'new' || route.item.startsWith('new?'))) return '#/links/' + route.item;
    if (route.tab === 'links' && route.item) {
        // (an address's colon stays as it is: `#/links/HmIP-RF/0001…:1/0002…:3`)
        const enc = (p: string) => encodeURIComponent(p).replace(/%3A/g, ':');
        const [path = '', query = ''] = route.item.split('?');
        const parts = path.split('/');
        if (route.item === 'bridges') return '#/bridges';
        if (parts[0] === 'bridges') return '#/bridges/' + enc(route.item.slice('bridges/'.length));
        if (parts[0] === 'outputs') return '#/outputs/' + parts.slice(1).map(enc).join('/') + (query ? '?' + query : '');
        return '#/links/' + parts.map(enc).join('/');
    }
    return `#/${route.tab}` + (route.item && WITH_ITEM.includes(route.tab) ? '/' + encodeURIComponent(route.item) : '');
}

export const sameRoute = (a: Route, b: Route) => routeHash(a) === routeHash(b);
