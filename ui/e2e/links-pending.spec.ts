import {expect, test, type APIRequestContext, type Locator, type Page} from '@playwright/test';

// Config pending where Logic writes (task 98): homematic-device-config's notice on the link page,
// the output view and a new link's result, the list's pill with what to do as its tooltip - each
// device named, fed live from hm-simulator's CONFIG_PENDING (setConfigPending, clearConfigPending),
// so the notice says "transmitted" by itself, in the same box. In English and German. On the
// daemon with hm-simulator behind it (e2e/links.spec.ts): the office's wall switch waits (the
// seed), and every test leaves it waiting and nothing else.

const BASE = 'http://127.0.0.1:18306/addons/logic/';
const SYS = 'http://127.0.0.1:18086/';
const API = BASE + 'api/v1/';
const HDR = {'X-CCU-Addon-Request': '1'};
test.use({baseURL: BASE});
test.describe.configure({mode: 'serial'});

const OFFICE = '00000000000009'; // Wandtaster Büro (HMIP-WRC2, battery)
const BLIND = '00000000000004'; // Jalousie Büro (HmIP-BBL, mains)
const ACTUATOR = '00000000000014'; // Schaltaktor Verteiler (HmIPW-DRS8, wired)
const SENDER = '00000000000010:2'; // Wandtaster Flur rechts
const STAIRS = '00000000000014:6'; // Licht Treppe

async function pending(request: APIRequestContext, device: string, on: boolean) {
    const res = on
        ? await request.post(SYS + 'dev/scenario/setConfigPending', {data: ['hmip', device, {sticky: true}]})
        : await request.post(SYS + 'dev/scenario/clearConfigPending', {data: ['hmip', device]});
    expect(res.ok()).toBeTruthy();
}

test.afterEach(async ({request}) => {
    await pending(request, OFFICE, true);
    for (const d of [BLIND, ACTUATOR, SENDER.split(':')[0]!]) await pending(request, d, false);
    await request.delete(`${API}links/HmIP-RF/${SENDER}/${STAIRS}`, {headers: HDR});
});

const box = async (l: Locator) => {
    const b = (await l.boundingBox())!;
    return {width: Math.round(b.width), height: Math.round(b.height)};
};

/** The notice says "transmitted" in the box it had while it waited. */
async function clearsInPlace(request: APIRequestContext, notice: Locator, devices: string[], done: string) {
    const before = await box(notice);
    for (const d of devices) await pending(request, d, false);
    await expect(notice).toHaveAttribute('data-state', 'done', {timeout: 10_000});
    await expect(notice).toContainText(done);
    expect(await box(notice)).toEqual(before);
}

const officeLink = (page: Page) => page.goto(`./#/links/HmIP-RF/${OFFICE}:1/${BLIND}:4`);

test('the link page: the device that waits, named, with what to do; transmitted in the same box', async ({page, request}) => {
    await officeLink(page);
    const notice = page.getByTestId('link-pending');
    await expect(notice).toHaveAttribute('data-state', 'pending');
    await expect(notice).toContainText('Configuration data ready for transmission');
    await expect(notice.getByTestId('help-links-pending')).toHaveAttribute('href', /docs\/en\/#links-pending$/);
    const rows = notice.locator('.hdc-pending-row');
    // only the switch waits; the blind took everything
    await expect(rows).toHaveCount(1);
    await expect(rows.first()).toHaveAttribute('data-kind', 'key');
    await expect(rows.first()).toContainText('Wandtaster Büro:');
    await expect(rows.first()).toContainText('Press a key on the device; it then takes the data.');
    await expect(rows.first()).toContainText('If that does not help, briefly press the system button on the device.');
    // the marks say the same as the notice
    await expect(page.getByTestId('flag-pending')).toHaveText('waiting for device');
    // now the blind waits too: a mains HmIP device listens all the time
    await pending(request, BLIND, true);
    await expect(rows).toHaveCount(2, {timeout: 10_000});
    await expect(rows.nth(1)).toHaveAttribute('data-kind', 'always');
    await expect(rows.nth(1)).toContainText('Jalousie Büro:');
    await clearsInPlace(request, notice, [OFFICE, BLIND], 'Configuration data transmitted');
    await expect(rows.first()).toHaveAttribute('data-state', 'done');
    await expect(page.getByTestId('flag-pending')).toHaveText('transmitted');
});

test('the list: the pill tells what to do, and says transmitted when the device took it', async ({page, request}) => {
    await page.goto('./#/links');
    const office = page.locator('.hmm-tr', {has: page.locator(`[data-testid=\"link-open\"][data-link=\"HmIP-RF/${OFFICE}:1/${BLIND}:4\"]`)});
    await expect(office.getByTestId('flag-pending')).toHaveText('waiting for device');
    await expect(office.getByTestId('marks')).toHaveAttribute('title', /Wandtaster Büro: Press a key on the device; it then takes the data\./);
    const pill = await box(office.getByTestId('flag-pending'));
    await pending(request, OFFICE, false);
    await expect(office.getByTestId('flag-pending')).toHaveText('transmitted', {timeout: 10_000});
    await expect(office.getByTestId('marks')).toHaveAttribute('title', /Wandtaster Büro: transmitted/);
    expect(await box(office.getByTestId('flag-pending'))).toEqual(pill);
});

test('the output view names the actuator that waits; a wired device takes it by itself', async ({page, request}) => {
    await pending(request, ACTUATOR, true);
    await page.goto(`./#/outputs/HmIP-RF/${ACTUATOR}:1`);
    const notice = page.getByTestId('output-pending');
    await expect(notice).toHaveAttribute('data-state', 'pending');
    const rows = notice.locator('.hdc-pending-row');
    await expect(rows).toHaveCount(1);
    await expect(rows.first()).toHaveAttribute('data-kind', 'wired');
    await expect(rows.first()).toContainText('Schaltaktor Verteiler:');
    await expect(rows.first()).toContainText('The device takes the data by itself within a few seconds.');
    await clearsInPlace(request, notice, [ACTUATOR], 'Configuration data transmitted');
    // an output whose devices took everything shows no notice
    await page.goto(`./#/outputs/HmIP-RF/${ACTUATOR}:5`);
    await expect(page.getByTestId('output-channels')).toBeVisible();
    await expect(page.getByTestId('output-pending')).toHaveCount(0);
});

test('a new link: the result names the sender that has not taken it yet', async ({page, request}) => {
    await page.goto('./#/links');
    await page.getByTestId('links-new').click();
    await page.getByTestId('link-new-sender-search').fill('Flur rechts');
    await page.locator(`[data-testid="link-new-sender-option"][data-address="HmIP-RF/${SENDER}"]`).click();
    await page.locator(`[data-testid="link-new-receiver"][data-address="${STAIRS}"]`).check();
    await page.getByRole('radio', {name: /^Switch - on \/ off/}).click();
    // the battery sender has not taken its part when the apply is done
    await pending(request, SENDER.split(':')[0]!, true);
    await page.getByTestId('link-new-apply').click();
    await expect(page.getByTestId('link-results')).toBeVisible();
    const notice = page.getByTestId('link-new-pending');
    await expect(notice).toHaveAttribute('data-state', 'pending', {timeout: 10_000});
    await expect(notice.locator('.hdc-pending-row')).toHaveCount(1);
    await expect(notice).toContainText('Wandtaster Flur:');
    await expect(notice).toContainText('Press a key on the device');
    await clearsInPlace(request, notice, [SENDER.split(':')[0]!], 'Configuration data transmitted');
});

test.describe('in German', () => {
    test.use({locale: 'de-DE'});
    test('the notice and the pill say it in German', async ({page, request}) => {
        await officeLink(page);
        const notice = page.getByTestId('link-pending');
        await expect(notice).toContainText('Konfigurationsdaten stehen zur Übertragung an');
        await expect(notice.getByTestId('help-links-pending')).toHaveAttribute('href', /docs\/de\/#links-pending$/);
        await expect(notice).toContainText('Wandtaster Büro:');
        await expect(notice).toContainText('Drücken Sie eine Taste am Gerät; dann übernimmt es die Daten.');
        await expect(notice).toContainText('Hilft das nicht, kurz die Systemtaste am Gerät drücken.');
        await expect(page.getByTestId('flag-pending')).toHaveText('wartet auf Gerät');
        await clearsInPlace(request, notice, [OFFICE], 'Konfigurationsdaten übertragen');
        await expect(page.getByTestId('flag-pending')).toHaveText('übertragen');
    });
});
