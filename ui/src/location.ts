// The location on the settings tab: the fields' numbers, the browser's location (the Geolocation
// API and why it may not be available) and what the map needs to know. The map itself is
// LocationMap.svelte; nothing here touches the network.

export interface Point {
    latitude: number;
    longitude: number;
}

/** The view of the map while no location is set: Germany, Austria and Switzerland ([south, west], [north, east]). */
export const DACH: [[number, number], [number, number]] = [
    [45.7, 5.8],
    [55.1, 17.2],
];

/** The zoom a set location is shown at: a town with its surroundings. */
export const POINT_ZOOM = 12;

/** Where the map's tiles come from: OpenStreetMap's own tile server, which the browser asks only once the map is open. */
export const TILE_HOST = 'tile.openstreetmap.org';
export const TILE_URL = `https://${TILE_HOST}/{z}/{x}/{y}.png`;
export const TILE_MAX_ZOOM = 19;
/** The attribution OpenStreetMap asks for (https://www.openstreetmap.org/copyright), shown on the map. */
export const TILE_ATTRIBUTION = '&copy; <a href="https://www.openstreetmap.org/copyright" target="_blank" rel="noopener">OpenStreetMap</a>';

/** A field's text as a number: a comma is a decimal point; anything else is NaN. */
export function parseCoordinate(s: string): number {
    const text = s.trim().replace(',', '.');
    return text === '' ? NaN : Number(text);
}

/** The point two fields name, or null while they do not name one on the globe. */
export function pointOf(latitude: string, longitude: string): Point | null {
    const lat = parseCoordinate(latitude);
    const lon = parseCoordinate(longitude);
    if (!Number.isFinite(lat) || !Number.isFinite(lon)) return null;
    if (lat < -90 || lat > 90 || lon < -180 || lon > 180) return null;
    return {latitude: lat, longitude: lon};
}

/** A longitude brought into -180…180: the map repeats the world to both sides. */
export function wrapLongitude(lon: number): number {
    if (lon >= -180 && lon <= 180) return lon;
    return ((((lon + 180) % 360) + 360) % 360) - 180;
}

/** A coordinate as the fields hold it: five decimals, about a metre, without trailing zeros. */
export function formatCoordinate(n: number): string {
    return String(Math.round(n * 1e5) / 1e5);
}

/** A point picked on the map or told by the browser, as the two fields' texts. */
export function fieldsOf(latitude: number, longitude: number): {latitude: string; longitude: string} {
    return {latitude: formatCoordinate(Math.max(-90, Math.min(90, latitude))), longitude: formatCoordinate(wrapLongitude(longitude))};
}

export function samePoint(a: Point | null, b: Point | null): boolean {
    if (!a || !b) return a === b;
    return formatCoordinate(a.latitude) === formatCoordinate(b.latitude) && formatCoordinate(a.longitude) === formatCoordinate(b.longitude);
}

/** What the page knows about asking the browser for its location before it asks. */
export interface GeoEnvironment {
    /** the Geolocation API is there */
    api: boolean;
    /** the page is a secure context (HTTPS, or the machine itself) */
    secure: boolean;
    /** what the document's permissions policy says, where the browser tells (Chromium); undefined where it does not */
    allowed: boolean | undefined;
    /** the page is shown inside another page (openccu-lite's) */
    framed: boolean;
}

/**
 * Whether the browser can be asked: `insecure` - the page is open over plain HTTP, and browsers
 * give a location to secure pages only; `policy` - the page around this one forbids it for
 * everything inside it; `unsupported` - the browser has no Geolocation API.
 */
export type GeoState = 'ok' | 'insecure' | 'policy' | 'unsupported';

export function geoState(env: GeoEnvironment): GeoState {
    // (a browser hides the API from an insecure page or not, depending on its age: the reason is the same)
    if (!env.secure) return 'insecure';
    if (!env.api) return 'unsupported';
    if (env.allowed === false) return 'policy';
    return 'ok';
}

/** Why the browser did not give its location, from the error's code (GeolocationPositionError). */
export type GeoFailure = 'denied' | 'policy' | 'unavailable' | 'timeout';

export function geoFailure(code: number, message: string): GeoFailure {
    if (code === 3) return 'timeout';
    if (code === 2) return 'unavailable';
    // a refusal by the surrounding page's policy comes as the user's refusal; Chromium's message
    // names the policy
    if (/permissions? policy|feature policy/i.test(message)) return 'policy';
    return 'denied';
}

/** The message for a state or a failure, as a key of the page's strings. */
export const GEO_MESSAGES: Record<Exclude<GeoState, 'ok'> | GeoFailure, string> = {
    insecure: "The browser's location needs HTTPS; this page is open over HTTP.",
    policy: "Inside the system's page the browser cannot tell its location.",
    unsupported: 'This browser cannot tell its location.',
    denied: "The browser refused its location: allow it for this page in the browser's settings.",
    unavailable: 'The browser could not find out its location.',
    timeout: 'The browser did not answer in time: try again.',
};

/**
 * The way out of `insecure` and `policy`, as an address to open in a tab of its own. Out of
 * `policy` it is the page itself, on its own instead of inside the system's page. Out of
 * `insecure` it is the same host and path over HTTPS - null where the address has a port of its
 * own, because the HTTPS port cannot be guessed from it.
 */
export function standaloneUrl(loc: {protocol: string; host: string; hostname: string; port: string; pathname: string}, reason: 'insecure' | 'policy'): string | null {
    if (reason === 'policy') return `${loc.protocol}//${loc.host}${loc.pathname}#/settings`;
    if (loc.port !== '') return null;
    return `https://${loc.hostname}${loc.pathname}#/settings`;
}

/** The link's words: over HTTPS when the page is not, a tab of its own otherwise. */
export function standaloneLabel(state: 'insecure' | 'policy'): string {
    return state === 'insecure' ? 'Open over HTTPS' : 'Open Logic in a tab of its own';
}

/** How long the browser gets to answer; it is asked anew each time. */
export const GEO_OPTIONS = {enableHighAccuracy: false, timeout: 15_000, maximumAge: 0} as const;

/** Asks the browser once; resolves with the point or the reason it gave none. */
export function askBrowser(geo: Pick<Geolocation, 'getCurrentPosition'>): Promise<{point: Point} | {failure: GeoFailure}> {
    return new Promise((resolve) => {
        try {
            geo.getCurrentPosition(
                (p) => resolve({point: {latitude: p.coords.latitude, longitude: p.coords.longitude}}),
                (e) => resolve({failure: geoFailure(e.code, e.message ?? '')}),
                GEO_OPTIONS,
            );
        } catch {
            resolve({failure: 'unavailable'});
        }
    });
}

/** What the page is in, read from the browser. */
export function geoEnvironment(w: Window = window): GeoEnvironment {
    const policy = (w.document as Document & {featurePolicy?: {allowsFeature(name: string): boolean}}).featurePolicy;
    let framed = false;
    try {
        framed = w.self !== w.top;
    } catch {
        framed = true;
    }
    return {
        api: 'geolocation' in w.navigator && !!w.navigator.geolocation,
        secure: w.isSecureContext,
        allowed: policy ? policy.allowsFeature('geolocation') : undefined,
        framed,
    };
}
