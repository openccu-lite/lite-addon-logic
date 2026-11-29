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

/** The tabs that can name a program after them. */
const WITH_ITEM = ['programs', 'history'];

function decode(part: string): string {
    try {
        return decodeURIComponent(part);
    } catch {
        return '';
    }
}

/** The route a hash such as `#/import`, `#import` or `#/programs/licht-aus` names, or null for none the page has. */
export function parseRoute(hash: string, tabs: readonly string[]): Route | null {
    const [tab = '', item = ''] = hash.replace(/^#\/?/, '').replace(/\?.*$/, '').split('/');
    if (!tabs.includes(tab)) return null;
    return {tab, item: WITH_ITEM.includes(tab) ? decode(item) : ''};
}

/** The hash for a route. */
export function routeHash(route: Route): string {
    return `#/${route.tab}` + (route.item && WITH_ITEM.includes(route.tab) ? '/' + encodeURIComponent(route.item) : '');
}

export const sameRoute = (a: Route, b: Route) => routeHash(a) === routeHash(b);
