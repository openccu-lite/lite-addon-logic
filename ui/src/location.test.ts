import {describe, expect, it} from 'vitest';

import {MESSAGES} from './messages.js';
import {
    DACH,
    GEO_MESSAGES,
    GEO_OPTIONS,
    TILE_ATTRIBUTION,
    TILE_URL,
    askBrowser,
    fieldsOf,
    formatCoordinate,
    geoEnvironment,
    geoFailure,
    geoState,
    parseCoordinate,
    pointOf,
    samePoint,
    standaloneLabel,
    standaloneUrl,
    wrapLongitude,
    type GeoEnvironment,
} from './location.js';

const env = (over: Partial<GeoEnvironment> = {}): GeoEnvironment => ({api: true, secure: true, allowed: undefined, framed: false, ...over});

describe('the fields of the location', () => {
    it('read numbers with a point or a comma', () => {
        expect(parseCoordinate('52.52')).toBe(52.52);
        expect(parseCoordinate(' 13,405 ')).toBe(13.405);
        expect(parseCoordinate('-0.5')).toBe(-0.5);
        expect(parseCoordinate('')).toBeNaN();
        expect(parseCoordinate('north')).toBeNaN();
    });
    it('name a point only when both are numbers on the globe', () => {
        expect(pointOf('52,52', '13.405')).toEqual({latitude: 52.52, longitude: 13.405});
        expect(pointOf('-90', '180')).toEqual({latitude: -90, longitude: 180});
        expect(pointOf('', '13')).toBeNull();
        expect(pointOf('52', 'east')).toBeNull();
        expect(pointOf('90.1', '13')).toBeNull();
        expect(pointOf('-91', '13')).toBeNull();
        expect(pointOf('52', '180.5')).toBeNull();
        expect(pointOf('52', '-181')).toBeNull();
        expect(pointOf('Infinity', '1')).toBeNull();
    });
    it('hold five decimals', () => {
        expect(formatCoordinate(52.520008123)).toBe('52.52001');
        expect(formatCoordinate(13)).toBe('13');
        expect(formatCoordinate(-0.000004)).toBe('0');
    });
    it('take a point of the map, whichever copy of the world was clicked', () => {
        expect(wrapLongitude(13.4)).toBe(13.4);
        expect(wrapLongitude(373.4)).toBeCloseTo(13.4, 10);
        expect(wrapLongitude(-346.6)).toBeCloseTo(13.4, 10);
        expect(wrapLongitude(180)).toBe(180);
        expect(wrapLongitude(-180)).toBe(-180);
        expect(wrapLongitude(190)).toBe(-170);
        expect(fieldsOf(47.123456789, 368.5)).toEqual({latitude: '47.12346', longitude: '8.5'});
        expect(fieldsOf(91, 0)).toEqual({latitude: '90', longitude: '0'});
        expect(fieldsOf(-95, 0)).toEqual({latitude: '-90', longitude: '0'});
    });
    it('compare points as the fields hold them', () => {
        expect(samePoint(null, null)).toBe(true);
        expect(samePoint({latitude: 1, longitude: 2}, null)).toBe(false);
        expect(samePoint(null, {latitude: 1, longitude: 2})).toBe(false);
        expect(samePoint({latitude: 1.000001, longitude: 2}, {latitude: 1, longitude: 2.000004})).toBe(true);
        expect(samePoint({latitude: 1.0001, longitude: 2}, {latitude: 1, longitude: 2})).toBe(false);
        expect(samePoint({latitude: 1, longitude: 2.0001}, {latitude: 1, longitude: 2})).toBe(false);
    });
});

describe('the map', () => {
    it('shows Germany, Austria and Switzerland while no location is set', () => {
        const [[south, west], [north, east]] = DACH;
        // Flensburg, Görlitz, Geneva, the south of Ticino, the east of Burgenland
        for (const [lat, lon] of [[54.8, 9.4], [51.15, 15], [46.2, 6.1], [45.82, 9], [47.9, 17.1]] as const) {
            expect(lat).toBeGreaterThan(south);
            expect(lat).toBeLessThan(north);
            expect(lon).toBeGreaterThan(west);
            expect(lon).toBeLessThan(east);
        }
    });
    it('takes its tiles from OpenStreetMap over HTTPS and says so', () => {
        expect(TILE_URL).toBe('https://tile.openstreetmap.org/{z}/{x}/{y}.png');
        expect(TILE_ATTRIBUTION).toContain('https://www.openstreetmap.org/copyright');
        expect(TILE_ATTRIBUTION).toContain('OpenStreetMap');
    });
});

describe("the browser's location", () => {
    it('can be asked on a secure page with the API, unless a policy forbids it', () => {
        expect(geoState(env())).toBe('ok');
        expect(geoState(env({allowed: true, framed: true}))).toBe('ok');
        expect(geoState(env({secure: false}))).toBe('insecure');
        expect(geoState(env({secure: false, api: false}))).toBe('insecure');
        expect(geoState(env({api: false}))).toBe('unsupported');
        expect(geoState(env({allowed: false, framed: true}))).toBe('policy');
    });
    it('names why the browser gave none', () => {
        expect(geoFailure(1, 'User denied Geolocation')).toBe('denied');
        expect(geoFailure(1, 'Geolocation has been disabled in this document by permissions policy.')).toBe('policy');
        expect(geoFailure(1, 'disabled by Feature Policy')).toBe('policy');
        expect(geoFailure(2, '')).toBe('unavailable');
        expect(geoFailure(3, 'Timeout expired')).toBe('timeout');
    });
    it('has a message for every reason, in both languages', () => {
        for (const key of Object.values(GEO_MESSAGES)) {
            const e = MESSAGES[key] as {de?: string; en?: string} | undefined;
            expect(e?.de, key).toBeTruthy();
            expect(e?.en, key).toBeTruthy();
        }
        for (const s of ['insecure', 'policy'] as const) expect(MESSAGES[standaloneLabel(s)], s).toBeTruthy();
        expect(standaloneLabel('insecure')).not.toBe(standaloneLabel('policy'));
    });
    it('knows the way out: the page on its own, over HTTPS', () => {
        const at = (protocol: string, port = '') => ({protocol, hostname: 'ccu.lan', host: 'ccu.lan' + (port ? ':' + port : ''), port, pathname: '/addons/logic/'});
        expect(standaloneUrl(at('http:'), 'insecure')).toBe('https://ccu.lan/addons/logic/#/settings');
        expect(standaloneUrl(at('http:', '8080'), 'insecure')).toBeNull();
        expect(standaloneUrl(at('https:'), 'policy')).toBe('https://ccu.lan/addons/logic/#/settings');
        expect(standaloneUrl(at('https:', '8443'), 'policy')).toBe('https://ccu.lan:8443/addons/logic/#/settings');
        expect(standaloneUrl(at('http:', '18301'), 'policy')).toBe('http://ccu.lan:18301/addons/logic/#/settings');
    });
    it('asks once and resolves with the point', async () => {
        let options: unknown;
        const geo = {
            getCurrentPosition: (ok: PositionCallback, _no?: PositionErrorCallback | null, o?: PositionOptions) => {
                options = o;
                ok({coords: {latitude: 48.137, longitude: 11.575}} as GeolocationPosition);
            },
        };
        expect(await askBrowser(geo)).toEqual({point: {latitude: 48.137, longitude: 11.575}});
        expect(options).toEqual(GEO_OPTIONS);
        expect(GEO_OPTIONS.timeout).toBeGreaterThan(0);
    });
    it('resolves with the reason when the browser gives none', async () => {
        const failing = (code: number, message?: string) => ({
            getCurrentPosition: (_ok: PositionCallback, no?: PositionErrorCallback | null) => no?.({code, message} as GeolocationPositionError),
        });
        expect(await askBrowser(failing(1, 'User denied Geolocation'))).toEqual({failure: 'denied'});
        expect(await askBrowser(failing(1))).toEqual({failure: 'denied'});
        expect(await askBrowser(failing(2, 'no fix'))).toEqual({failure: 'unavailable'});
        expect(await askBrowser(failing(3, 'late'))).toEqual({failure: 'timeout'});
        const throwing = {
            getCurrentPosition: () => {
                throw new Error('gone');
            },
        };
        expect(await askBrowser(throwing)).toEqual({failure: 'unavailable'});
    });
    it('reads what the page is in from the browser', () => {
        const win = (over: Record<string, unknown>) => {
            const w: Record<string, unknown> = {document: {}, navigator: {geolocation: {}}, isSecureContext: true, ...over};
            w.self = w;
            if (!('top' in w)) w.top = w;
            return w as unknown as Window;
        };
        expect(geoEnvironment(win({}))).toEqual({api: true, secure: true, allowed: undefined, framed: false});
        expect(geoEnvironment(win({isSecureContext: false, navigator: {}}))).toEqual({api: false, secure: false, allowed: undefined, framed: false});
        expect(geoEnvironment(win({top: {}, document: {featurePolicy: {allowsFeature: (n: string) => n !== 'geolocation'}}}))).toEqual({api: true, secure: true, allowed: false, framed: true});
        expect(geoEnvironment(win({document: {featurePolicy: {allowsFeature: () => true}}})).allowed).toBe(true);
        // a frame of another origin may not even look at its top
        const sealed = win({});
        Object.defineProperty(sealed, 'top', {
            get() {
                throw new Error('cross-origin');
            },
        });
        expect(geoEnvironment(sealed).framed).toBe(true);
        // the page's own window
        expect(geoEnvironment().framed).toBe(false);
    });
});
