import {expect, test, type Page} from '@playwright/test';

import {BASE, call, copyOf, scenario, unteach} from './devices-system.js';

test.use({baseURL: BASE});

// The QR scanner of "Geräte anlernen" (plan §9.8): occulite-ui's QrScanner in the Homematic IP
// section - a photo of the code, the live viewfinder for one sticker after another, and over plain
// HTTP the link to the HTTPS address. The reading itself is the kit's and tested there; here the
// browser's BarcodeDetector is a stand-in that answers the texts a test queues, so the specs see
// what the dialog does with a code.

// a camera for the live viewfinder: Chromium's fake one, allowed without asking
test.use({
    launchOptions: {args: ['--use-fake-device-for-media-stream', '--use-fake-ui-for-media-stream']},
    permissions: ['camera'],
});

const section = (page: Page, id: string) => page.locator(`[data-testid="ti-section"][data-section="${id}"]`);
const run = (name: string) => ['desktop-light', 'desktop-dark', 'phone-light', 'phone-dark'].indexOf(name) + 1;

// a PNG of one pixel: something createImageBitmap reads, for the stand-in detector to "find" a code in
const PIXEL = Buffer.from(
    'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNkYAAAAAYAAjCB0C8AAAAASUVORK5CYII=',
    'base64',
);

/** The stand-in BarcodeDetector: every detect() answers the next queued text, then nothing. */
async function detector(page: Page) {
    await page.addInitScript(() => {
        const w = window as unknown as {qrQueue: string[]; BarcodeDetector: unknown};
        w.qrQueue = [];
        w.BarcodeDetector = class {
            static getSupportedFormats() {
                return Promise.resolve(['qr_code']);
            }
            detect() {
                const text = w.qrQueue.shift();
                return Promise.resolve(text === undefined ? [] : [{rawValue: text}]);
            }
        };
    });
}

const queue = (page: Page, ...texts: string[]) =>
    page.evaluate((t) => (window as unknown as {qrQueue: string[]}).qrQueue.push(...t), texts);

async function open(page: Page) {
    await page.goto('./#/devices');
    await page.getByTestId('teach-in-open').click();
    await expect(page.getByTestId('teach-in-body')).toHaveAttribute('data-loaded', '');
}

test('a photo of the code: a code of something else is said, an HmIP code joins the list and pairs', async ({
    page,
    request,
}, info) => {
    const n = run(info.project.name);
    const sgtin = `3014F711A0000000000C${n}0${n}0`.slice(0, 24).padEnd(24, '0');
    const address = `0001D3C99CC${n}0${n}`.slice(0, 14);
    const key = '00112233445566778899AABBCCDDEEFF';
    await scenario(request, 'scriptInclusion', 'hmip', sgtin, {
        key,
        devices: await copyOf(request, 'hmip', '00000000000006', address),
    });
    await detector(page);
    try {
        await open(page);
        const hmip = section(page, 'hmip');
        const scan = hmip.getByTestId('ti-scan');
        // the scanner comes before the typed code
        const scanBox = (await scan.boundingBox())!;
        const formBox = (await hmip.getByTestId('ti-sgtin').boundingBox())!;
        expect(scanBox.y).toBeLessThan(formBox.y);
        await expect(hmip.getByTestId('ti-qr-photo')).toHaveText('Take a photo of the code');
        // the page is on localhost, a secure context: the live viewfinder is offered, no HTTPS link
        await expect(hmip.getByTestId('ti-qr-camera')).toContainText('Scan the code');
        await expect(hmip.getByTestId('ti-https')).toHaveCount(0);
        const note = hmip.getByTestId('ti-scan-note');
        const noteBox = (await note.boundingBox())!;

        await queue(page, 'WIFI:S:Gast;T:WPA;P:geheim;;');
        await hmip.getByTestId('ti-qr-file').setInputFiles({name: 'code.png', mimeType: 'image/png', buffer: PIXEL});
        await expect(note).toHaveText('That is no Homematic IP code.');
        await expect(hmip.getByTestId('ti-code')).toHaveCount(0);
        // the note keeps its box from one state to the next
        expect((await note.boundingBox())?.height).toBe(noteBox.height);

        await queue(page, `EQ01SG${sgtin}DLK${key}`);
        await hmip.getByTestId('ti-qr-file').setInputFiles({name: 'code.png', mimeType: 'image/png', buffer: PIXEL});
        const grouped = sgtin.replace(/(.{4})(?=.)/g, '$1 ');
        await expect(note).toHaveText(`Code ${grouped} added.`);
        const code = hmip.locator(`[data-testid="ti-code"][data-sgtin="${sgtin}"]`);
        await expect(code.getByTestId('ti-code-state')).toHaveText('Code recorded - waiting for the device');
        await hmip.getByTestId('ti-start').click();
        await expect(code).toHaveAttribute('data-state', 'paired');
        await expect(
            page.getByTestId('teach-in').locator(`[data-testid="inbox-item"][data-id="HmIP-RF/${address}"]`),
        ).toHaveCount(1);
        await page.getByTestId('ti-close').click();
    } finally {
        await call(request, 'HmIP-RF', 'setInstallMode', false);
        await scenario(request, 'removeInclusion', 'hmip', sgtin);
        await unteach(request, 'HmIP-RF', 'hmip', address);
    }
});

test('over plain HTTP: a photo, and the link to the HTTPS address for the live scanner', async ({page}) => {
    await detector(page);
    await page.addInitScript(() => Object.defineProperty(window, 'isSecureContext', {get: () => false}));
    await open(page);
    const hmip = section(page, 'hmip');
    await expect(hmip.getByTestId('ti-qr-camera')).toHaveCount(0);
    await expect(hmip.getByTestId('ti-qr-photo')).toBeVisible();
    const link = hmip.getByTestId('ti-https');
    await expect(link).toHaveText('Open the HTTPS address for the live scanner');
    await expect(link).toHaveAttribute('href', /^https:\/\/127\.0\.0\.1\/addons\/logic\/#\/devices\/teach-in$/);
    await expect(link).toHaveAttribute('target', '_top');
});

test('in German', async ({page}) => {
    await detector(page);
    await page.addInitScript(() => localStorage.setItem('logic.language', 'de'));
    await open(page);
    const hmip = section(page, 'hmip');
    await expect(hmip.getByTestId('ti-qr-photo')).toHaveText('Foto des Codes aufnehmen');
    await expect(hmip.getByTestId('ti-qr-camera')).toContainText('Code scannen');
    await queue(page, 'nichts');
    await hmip.getByTestId('ti-qr-file').setInputFiles({name: 'code.png', mimeType: 'image/png', buffer: PIXEL});
    await expect(hmip.getByTestId('ti-scan-note')).toHaveText('Das ist kein Homematic IP Code.');
});

test('on a phone the scanner is the main way: its buttons span the dialog, nothing runs out of it', async ({
    page,
}, info) => {
    test.skip(!info.project.name.startsWith('phone'), 'the phone layout');
    await detector(page);
    await open(page);
    const hmip = section(page, 'hmip');
    const photo = (await hmip.getByTestId('ti-qr-photo').boundingBox())!;
    const body = (await page.getByTestId('teach-in-body').boundingBox())!;
    expect(photo.width).toBeGreaterThan(body.width * 0.9);
    expect(photo.height).toBeGreaterThanOrEqual(44);
    const over = await page.getByTestId('teach-in-body').evaluate((e) => e.scrollWidth - e.clientWidth);
    expect(over).toBeLessThanOrEqual(0);
});

test.describe('the live viewfinder', () => {
    test('takes one sticker after another and stays open until closed', async ({page}, info) => {
        const n = run(info.project.name);
        const first = `3014F711A0000000000D${n}0${n}1`.slice(0, 24).padEnd(24, '0');
        const second = `3014F711A0000000000D${n}0${n}2`.slice(0, 24).padEnd(24, '0');
        await detector(page);
        await open(page);
        const hmip = section(page, 'hmip');
        const camera = hmip.getByTestId('ti-qr-camera');
        const before = (await camera.boundingBox())!;
        await camera.click();
        await expect(hmip.getByTestId('ti-qr-video')).toBeVisible();
        await expect(camera).toHaveAttribute('aria-pressed', 'true');
        // the button keeps its box with its other word
        expect((await camera.boundingBox())?.width).toBe(before.width);
        await queue(page, `EQ01SG${first}DLK00112233445566778899AABBCCDDEEFF`);
        await expect(hmip.locator(`[data-testid="ti-code"][data-sgtin="${first}"]`)).toHaveCount(1);
        await queue(page, first, second);
        await expect(hmip.locator(`[data-testid="ti-code"][data-sgtin="${second}"]`)).toHaveCount(1);
        await expect(hmip.getByTestId('ti-code')).toHaveCount(2);
        // still open for the next one
        await expect(hmip.getByTestId('ti-qr-video')).toBeVisible();
        await camera.click();
        await expect(hmip.getByTestId('ti-qr-video')).toHaveCount(0);
        for (const sgtin of [first, second])
            await hmip.locator(`[data-testid="ti-code"][data-sgtin="${sgtin}"]`).getByTestId('ti-code-remove').click();
        await expect(hmip.getByTestId('ti-code')).toHaveCount(0);
        await page.getByTestId('ti-close').click();
    });
});
