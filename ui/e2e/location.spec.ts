import {expect, test, type BrowserContext, type Page} from '@playwright/test';

// The location on the settings tab by the browser's location and on a map (task 63). The map's
// tiles come from a third party, so the first thing held here is that nothing is fetched before
// the map is opened; no test lets a request leave the machine: the tile server is answered here,
// anything else outside is refused and counted.
test.describe.configure({mode: 'serial'});
// logic.test is this machine: opened by that name instead of 127.0.0.1 the page is, to the browser,
// a page over plain HTTP on the network - as a system opened at http://<its name>/ is
test.use({launchOptions: {args: ['--host-resolver-rules=MAP logic.test 127.0.0.1']}});

const BASE = 'http://127.0.0.1:18301/addons/logic/';
const H = {'X-CCU-Addon-Request': '1'};
// a 1x1 PNG
const TILE = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNkYPhfDwAChwGA60e6kgAAAABJRU5ErkJggg==', 'base64');

interface Net {
    tiles: string[];
    referers: (string | undefined)[];
    strangers: string[];
}

async function fence(context: BrowserContext, tiles: 'answer' | 'fail' = 'answer'): Promise<Net> {
    const net: Net = {tiles: [], referers: [], strangers: []};
    await context.route(/^https?:\/\/(?!127\.0\.0\.1[:/]|logic\.test[:/])/, async (route) => {
        const url = route.request().url();
        if (/^https:\/\/tile\.openstreetmap\.org\/\d+\/\d+\/\d+\.png$/.test(url)) {
            net.tiles.push(url);
            net.referers.push(route.request().headers()['referer']);
            if (tiles === 'fail') return route.abort('internetdisconnected');
            return route.fulfill({status: 200, contentType: 'image/png', body: TILE});
        }
        net.strangers.push(url);
        return route.abort();
    });
    return net;
}

async function settings(page: Page, url = './#/settings') {
    await page.goto(url);
    await expect(page.getByTestId('page-settings')).toBeVisible();
}

async function openMap(page: Page) {
    await page.getByTestId('toggle-map').click();
    const map = page.getByTestId('location-map');
    await expect(map).toHaveAttribute('data-ready', '1');
    return map;
}

const view = async (page: Page) => {
    const [zoom, lat, lon] = ((await page.getByTestId('location-map').getAttribute('data-view')) ?? '').split('/').map(Number);
    return {zoom: zoom!, lat: lat!, lon: lon!};
};

async function setLocation(request: import('@playwright/test').APIRequestContext, location?: {latitude: number; longitude: number}) {
    const current = (await (await request.get(BASE + 'api/v1/overview')).json()).settings;
    expect((await request.put(BASE + 'api/v1/settings', {headers: H, data: {...current, location}})).ok()).toBeTruthy();
}

test.afterAll(async ({request}) => {
    await setLocation(request, undefined);
});

test('nothing is fetched from outside before the map is opened; opened, it shows Germany, Austria and Switzerland', async ({page, context, request}) => {
    await setLocation(request, undefined);
    const net = await fence(context);
    await settings(page);
    await expect(page.getByTestId('map-note')).toContainText('tile.openstreetmap.org');
    await expect(page.getByTestId('location-map')).toHaveCount(0);
    // the page was looked at for a while: still nothing
    await page.getByTestId('latitude').fill('48');
    await page.getByTestId('latitude').fill('');
    await page.waitForTimeout(500);
    expect(net.tiles).toEqual([]);
    // (not even the map's code and styles are in the page yet)
    expect(await page.evaluate(() => document.querySelectorAll('.leaflet-container').length)).toBe(0);

    const toggle = page.getByTestId('toggle-map');
    await expect(toggle).toHaveAttribute('aria-expanded', 'false');
    const size = await toggle.boundingBox();
    const map = await openMap(page);
    await expect(toggle).toHaveAttribute('aria-expanded', 'true');
    // the button keeps its box, open or closed
    expect(await toggle.boundingBox()).toEqual(size);
    await expect.poll(() => net.tiles.length).toBeGreaterThan(0);
    // the tile server gets the page's origin as the referrer it asks for, never the path
    expect(new Set(net.referers)).toEqual(new Set(['http://127.0.0.1:18301/']));

    // no marker; Flensburg, Geneva, the Burgenland and Görlitz are in sight
    await expect(map).toHaveAttribute('data-marker', '');
    const inSight = await page.evaluate(() => {
        const box = document.querySelector('[data-testid="location-map"] .leaflet-container')!.getBoundingClientRect();
        return {width: box.width, height: box.height};
    });
    const v = await view(page);
    expect(v.lat).toBeGreaterThan(48);
    expect(v.lat).toBeLessThan(53);
    expect(v.lon).toBeGreaterThan(9);
    expect(v.lon).toBeLessThan(14);
    // the three countries and their neighbours' edges, not half of Europe - at a phone's width too
    expect(v.zoom).toBe(5);
    // Web Mercator: the width of the view in degrees at this zoom
    const degreesWide = (inSight.width / 256) * (360 / 2 ** v.zoom);
    expect(v.lon - degreesWide / 2).toBeLessThan(5.9);
    expect(v.lon + degreesWide / 2).toBeGreaterThan(17.1);

    // the attribution OpenStreetMap asks for, on the map
    const credit = map.locator('.leaflet-control-attribution');
    await expect(credit).toContainText('OpenStreetMap');
    await expect(credit.locator('a[href="https://www.openstreetmap.org/copyright"]')).toBeVisible();

    // closed again: the map is gone, and with it its requests
    await toggle.click();
    await expect(page.getByTestId('location-map')).toHaveCount(0);
    expect(net.strangers).toEqual([]);
});

test('a click sets the point, the marker is dragged, the fields and the marker follow each other; saved and removed', async ({page, context, request}) => {
    await setLocation(request, undefined);
    const net = await fence(context);
    await settings(page);
    const map = await openMap(page);
    const box = (await map.locator('.leaflet-container').boundingBox())!;

    // a click: the marker is there and the fields have its numbers
    await page.mouse.click(box.x + box.width * 0.5, box.y + box.height * 0.5);
    await expect(map.locator('.lgc-map-pin')).toBeVisible();
    await expect(page.getByTestId('settings-message')).toHaveText('The point is entered: Save keeps it.');
    const lat1 = Number(await page.getByTestId('latitude').inputValue());
    const lon1 = Number(await page.getByTestId('longitude').inputValue());
    const v = await view(page);
    expect(Math.abs(lat1 - v.lat)).toBeLessThan(0.5);
    expect(Math.abs(lon1 - v.lon)).toBeLessThan(0.5);
    await expect(map).toHaveAttribute('data-marker', `${lat1},${lon1}`);
    // five decimals at most
    expect(await page.getByTestId('latitude').inputValue()).toMatch(/^-?\d+(\.\d{1,5})?$/);

    // the marker is dragged to the right and down: east and south of where it was
    const pin = (await map.locator('.lgc-map-pin').boundingBox())!;
    await page.mouse.move(pin.x + pin.width / 2, pin.y + pin.height / 2);
    await page.mouse.down();
    await page.mouse.move(pin.x + pin.width / 2 + 30, pin.y + pin.height / 2 + 20, {steps: 5});
    await page.mouse.move(pin.x + pin.width / 2 + 60, pin.y + pin.height / 2 + 40, {steps: 5});
    await page.mouse.up();
    await expect.poll(async () => Number(await page.getByTestId('longitude').inputValue())).toBeGreaterThan(lon1);
    const lat2 = Number(await page.getByTestId('latitude').inputValue());
    const lon2 = Number(await page.getByTestId('longitude').inputValue());
    expect(lat2).toBeLessThan(lat1);
    await expect(map).toHaveAttribute('data-marker', `${lat2},${lon2}`);

    // typed into the fields: the marker goes there, and the view with it (Zürich)
    await page.getByTestId('latitude').fill('47,3769');
    await page.getByTestId('longitude').fill('8.5417');
    await expect(map).toHaveAttribute('data-marker', '47.3769,8.5417');
    await expect.poll(async () => (await view(page)).zoom).toBe(12);
    const z = await view(page);
    expect(z.lat).toBeCloseTo(47.377, 2);
    expect(z.lon).toBeCloseTo(8.542, 2);
    // a field that is no number: the marker waits, nothing breaks
    await page.getByTestId('latitude').fill('47,');
    await page.getByTestId('latitude').fill('north');
    await expect(map).toHaveAttribute('data-marker', '');
    await page.getByTestId('latitude').fill('47.3769');
    await expect(map).toHaveAttribute('data-marker', '47.3769,8.5417');

    // saved: the daemon has it
    await page.getByTestId('save-location').click();
    await expect(page.getByTestId('settings-message')).toHaveText('The location was saved.');
    expect((await (await request.get(BASE + 'api/v1/overview')).json()).settings.location).toEqual({latitude: 47.3769, longitude: 8.5417});
    await expect(map).toHaveAttribute('data-marker', '47.3769,8.5417');

    // removed: no marker, the fields empty, the three countries again
    await page.getByTestId('clear-location').click();
    await expect(page.getByTestId('settings-message')).toHaveText('The location was removed.');
    await expect(page.getByTestId('latitude')).toHaveValue('');
    await expect(map).toHaveAttribute('data-marker', '');
    await expect(map.locator('.lgc-map-pin')).toHaveCount(0);
    await expect.poll(async () => (await view(page)).zoom).toBeLessThan(8);
    expect((await (await request.get(BASE + 'api/v1/overview')).json()).settings.location).toBeUndefined();
    expect(net.strangers).toEqual([]);
});

test('with a location set the map opens on it', async ({page, context, request}) => {
    await setLocation(request, {latitude: 48.2082, longitude: 16.3738});
    await fence(context);
    await settings(page);
    await expect(page.getByTestId('latitude')).toHaveValue('48.2082');
    const map = await openMap(page);
    await expect(map).toHaveAttribute('data-marker', '48.2082,16.3738');
    const v = await view(page);
    expect(v.zoom).toBe(12);
    expect(v.lat).toBeCloseTo(48.208, 2);
    expect(v.lon).toBeCloseTo(16.374, 2);
    // the marker stands in the middle of the map
    const box = (await map.locator('.leaflet-container').boundingBox())!;
    const pin = (await map.locator('.lgc-map-pin').boundingBox())!;
    expect(Math.abs(pin.x + pin.width / 2 - (box.x + box.width / 2))).toBeLessThan(3);
    expect(Math.abs(pin.y + pin.height - (box.y + box.height / 2))).toBeLessThan(4);
    await setLocation(request, undefined);
});

test("the browser's location, allowed: it is entered, the map goes there, Save keeps it", async ({page, context, request}) => {
    await setLocation(request, undefined);
    const net = await fence(context);
    await context.grantPermissions(['geolocation']);
    await context.setGeolocation({latitude: 53.5510846, longitude: 9.9936818});
    await settings(page);
    const button = page.getByTestId('browser-location');
    await expect(button).toHaveText("Use the browser's location");
    const size = await button.boundingBox();
    const section = await page.getByTestId('settings').boundingBox();
    await button.click();
    await expect(page.getByTestId('settings-message')).toHaveText("The browser's location is entered: Save keeps it.");
    await expect(page.getByTestId('latitude')).toHaveValue('53.55108');
    await expect(page.getByTestId('longitude')).toHaveValue('9.99368');
    // nothing moved, and asking the browser fetched no map
    expect(await button.boundingBox()).toEqual(size);
    expect(await page.getByTestId('settings').boundingBox()).toEqual(section);
    expect(net.tiles).toEqual([]);
    // not kept before Save
    expect((await (await request.get(BASE + 'api/v1/overview')).json()).settings.location).toBeUndefined();

    // the map, opened now, stands on it; asked again elsewhere, it follows
    const map = await openMap(page);
    await expect(map).toHaveAttribute('data-marker', '53.55108,9.99368');
    expect((await view(page)).zoom).toBe(12);
    await context.setGeolocation({latitude: 47.0707, longitude: 15.4395});
    await button.click();
    await expect(map).toHaveAttribute('data-marker', '47.0707,15.4395');
    await expect.poll(async () => (await view(page)).lon).toBeCloseTo(15.44, 1);

    await page.getByTestId('save-location').click();
    await expect(page.getByTestId('settings-message')).toHaveText('The location was saved.');
    expect((await (await request.get(BASE + 'api/v1/overview')).json()).settings.location).toEqual({latitude: 47.0707, longitude: 15.4395});
    await setLocation(request, undefined);
});

for (const [locale, words] of [
    ['en-GB', {button: "Use the browser's location", denied: "The browser refused its location: allow it for this page in the browser's settings.", timeout: 'The browser did not answer in time: try again.', unavailable: 'The browser could not find out its location.', unsupported: 'This browser cannot tell its location.'}],
    ['de-DE', {button: 'Standort des Browsers übernehmen', denied: 'Der Browser hat den Standort verweigert: in seinen Einstellungen für diese Seite erlauben.', timeout: 'Der Browser hat nicht rechtzeitig geantwortet: noch einmal versuchen.', unavailable: 'Der Browser konnte seinen Standort nicht ermitteln.', unsupported: 'Dieser Browser kann seinen Standort nicht nennen.'}],
] as const) {
    test.describe(`the browser's location refused or not to be had (${locale})`, () => {
        test.use({locale});

        test('refused: the page says so, nothing moves, the fields stay as they were', async ({page, context, request}) => {
            await setLocation(request, undefined);
            await fence(context);
            // (no permission granted: the browser refuses)
            await settings(page);
            await page.getByTestId('latitude').fill('50');
            const button = page.getByTestId('browser-location');
            await expect(button).toHaveText(words.button);
            const size = await button.boundingBox();
            const section = await page.getByTestId('settings').boundingBox();
            await button.click();
            const problem = page.getByTestId('geo-problem');
            await expect(problem).toHaveAttribute('data-reason', 'denied');
            await expect(problem).toHaveText(words.denied);
            // on its own page there is no other way to offer
            await expect(page.getByTestId('geo-way-out')).toHaveCount(0);
            await expect(page.getByTestId('latitude')).toHaveValue('50');
            expect(await button.boundingBox()).toEqual(size);
            expect(await page.getByTestId('settings').boundingBox()).toEqual(section);
            await expect(button).toBeEnabled();
        });

        test('no answer in time, no position, no such thing in the browser: each is said', async ({page, context, request}) => {
            await setLocation(request, undefined);
            await fence(context);
            await page.addInitScript(() => {
                const w = window as unknown as {__geo: number};
                w.__geo = 3;
                Object.defineProperty(navigator, 'geolocation', {
                    configurable: true,
                    get: () =>
                        w.__geo === 0
                            ? undefined
                            : {getCurrentPosition: (_ok: unknown, no: (e: {code: number; message: string}) => void) => setTimeout(() => no({code: w.__geo, message: ''}), 300)},
                });
            });
            await settings(page);
            const button = page.getByTestId('browser-location');
            const section = await page.getByTestId('settings').boundingBox();
            await button.click();
            // while the browser is asked the button waits and keeps its words
            await expect(button).toBeDisabled();
            await expect(button).toHaveText(words.button);
            const problem = page.getByTestId('geo-problem');
            await expect(problem).toHaveText(words.timeout);
            await expect(button).toBeEnabled();
            await page.evaluate(() => ((window as unknown as {__geo: number}).__geo = 2));
            await button.click();
            await expect(problem).toHaveText(words.unavailable);
            await page.evaluate(() => ((window as unknown as {__geo: number}).__geo = 0));
            await button.click();
            await expect(problem).toHaveText(words.unsupported);
            expect(await page.getByTestId('settings').boundingBox()).toEqual(section);
        });
    });
}

test.describe('over plain HTTP', () => {
    for (const locale of ['en-GB', 'de-DE'] as const) {
        test(`the browser's location cannot be asked, and the page says why (${locale})`, async ({browser, request}) => {
            await setLocation(request, undefined);
            const context = await browser.newContext({locale, permissions: ['geolocation'], geolocation: {latitude: 1, longitude: 2}});
            const net = await fence(context);
            const page = await context.newPage();
            await settings(page, 'http://logic.test:18301/addons/logic/#/settings');
            expect(await page.evaluate(() => window.isSecureContext)).toBe(false);
            const button = page.getByTestId('browser-location');
            const section = await page.getByTestId('settings').boundingBox();
            await button.click();
            const problem = page.getByTestId('geo-problem');
            await expect(problem).toHaveAttribute('data-reason', 'insecure');
            await expect(problem).toHaveText(locale === 'de-DE' ? 'Der Standort des Browsers braucht HTTPS; diese Seite ist über HTTP geöffnet.' : "The browser's location needs HTTPS; this page is open over HTTP.");
            // an address with a port of its own: where HTTPS is cannot be guessed, so no link
            await expect(page.getByTestId('geo-way-out')).toHaveCount(0);
            await expect(page.getByTestId('latitude')).toHaveValue('');
            expect(await page.getByTestId('settings').boundingBox()).toEqual(section);

            // the fields and the map work all the same
            const map = await openMap(page);
            const box = (await map.locator('.leaflet-container').boundingBox())!;
            await page.mouse.click(box.x + box.width / 2, box.y + box.height / 2);
            await expect(page.getByTestId('latitude')).not.toHaveValue('');
            expect(new Set(net.referers)).toEqual(new Set(['http://logic.test:18301/']));
            expect(net.strangers).toEqual([]);
            await context.close();
        });
    }
});

test("inside a page that forbids the location (the system's): the page says so and offers itself in a tab of its own", async ({page, context, request}) => {
    await setLocation(request, undefined);
    await fence(context);
    await context.grantPermissions(['geolocation']);
    await context.setGeolocation({latitude: 1, longitude: 2});
    // the system's page around the addon's: openccu-lite's shell sends this policy
    await page.route('**/addons/logic/shell.html', (route) =>
        route.fulfill({
            status: 200,
            contentType: 'text/html',
            headers: {'Permissions-Policy': 'camera=(self), microphone=(), geolocation=()'},
            body: '<!doctype html><title>shell</title><style>html,body,iframe{margin:0;border:0;width:100%;height:100vh;display:block}</style><iframe src="./#/settings" title="Logic"></iframe>',
        }),
    );
    await page.goto('./shell.html');
    const frame = page.frameLocator('iframe');
    await expect(frame.getByTestId('page-settings')).toBeVisible();
    const section = await frame.getByTestId('settings').boundingBox();
    await frame.getByTestId('browser-location').click();
    const problem = frame.getByTestId('geo-problem');
    await expect(problem).toHaveAttribute('data-reason', 'policy');
    await expect(problem).toHaveText("Inside the system's page the browser cannot tell its location.");
    const out = frame.getByTestId('geo-way-out');
    await expect(out).toHaveText('Open Logic in a tab of its own');
    await expect(out).toHaveAttribute('href', 'http://127.0.0.1:18301/addons/logic/#/settings');
    await expect(out).toHaveAttribute('target', '_blank');
    expect(await frame.getByTestId('settings').boundingBox()).toEqual(section);

    // the link's page, on its own: there the browser answers
    const [own] = await Promise.all([context.waitForEvent('page'), out.click()]);
    await expect(own.getByTestId('page-settings')).toBeVisible();
    await own.getByTestId('browser-location').click();
    await expect(own.getByTestId('latitude')).toHaveValue('1');
    await expect(own.getByTestId('longitude')).toHaveValue('2');
    await own.close();
});

test('without a way to the tile server the map says so and the page works: fields, marker, Save', async ({page, context, request}) => {
    await setLocation(request, undefined);
    const net = await fence(context, 'fail');
    await settings(page);
    const map = await openMap(page);
    const frame = await map.boundingBox();
    await expect(page.getByTestId('map-tiles-missing')).toContainText('tile.openstreetmap.org');
    // the note lies on the map: the map's frame is as large as before
    expect(await map.boundingBox()).toEqual(frame);
    expect(net.tiles.length).toBeGreaterThan(0);
    await page.getByTestId('latitude').fill('46.948');
    await page.getByTestId('longitude').fill('7.4474');
    await expect(map).toHaveAttribute('data-marker', '46.948,7.4474');
    await page.getByTestId('save-location').click();
    await expect(page.getByTestId('settings-message')).toHaveText('The location was saved.');
    await setLocation(request, undefined);
    expect(net.strangers).toEqual([]);
});

test('the map in the dark does not glare, and fits a phone', async ({page, context, request}, info) => {
    await setLocation(request, {latitude: 52.52, longitude: 13.405});
    await fence(context);
    await settings(page);
    const map = await openMap(page);
    const filter = await map.locator('.leaflet-tile-pane').evaluate((el) => getComputedStyle(el).filter);
    if (info.project.name.endsWith('dark')) expect(filter).toContain('invert(1)');
    else expect(filter).toBe('none');
    // nothing of the map or the buttons reaches beyond the page's width
    const width = page.viewportSize()!.width;
    for (const id of ['location-map', 'browser-location', 'toggle-map', 'map-note', 'save-location', 'clear-location']) {
        const box = (await page.getByTestId(id).boundingBox())!;
        expect(box.x, id).toBeGreaterThanOrEqual(0);
        expect(box.x + box.width, id).toBeLessThanOrEqual(width);
    }
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
    await setLocation(request, undefined);
});
