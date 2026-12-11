import {expect, test, type APIRequestContext, type Page} from '@playwright/test';

import {BASE, copyOf, scenario, SYSTEM, unteach} from './devices-system.js';

test.use({baseURL: BASE});

// "Geräte-Firmware" (D-8): the state of every device in plain words, Homematic offered and
// updated, a Homematic IP transfer with its percent, then installed; the batch waits while the
// radio is busy and can be emptied; a newer version at eQ-3 sends the user to the system page.
// The simulated system is shared by the four projects, one after the other: each test brings its
// own devices (an address per project) and takes them away again.

const run = (name: string) => ['desktop-light', 'desktop-dark', 'phone-light', 'phone-dark'].indexOf(name) + 1;

/** A Homematic device that can be updated, under its own address. */
async function bidcos(request: APIRequestContext, address: string) {
    const d = await copyOf(request, 'rfd', 'LAB0000002', address);
    d[0]!.UPDATABLE = 1;
    await scenario(request, 'addDevice', 'rfd', ...d);
}

/** A Homematic IP device, under its own address. */
async function hmip(request: APIRequestContext, address: string) {
    await scenario(request, 'addDevice', 'hmip', ...(await copyOf(request, 'hmip', '00000000000006', address)));
}

/** What the system would report of a device's firmware (its transfer, eQ-3's newest version). */
async function firmware(request: APIRequestContext, iface: string, address: string, state: Record<string, unknown>) {
    const res = await request.put(`${SYSTEM}/dev/firmware/${iface}/${address}`, {data: state});
    expect(res.ok()).toBe(true);
}

async function open(page: Page) {
    await page.goto('./#/devices/firmware');
    await expect(page.getByTestId('firmware')).toHaveAttribute('data-ready', '');
    await page.getByTestId('fw-chip-all').click();
}

const row = (page: Page, id: string) => page.locator(`[data-testid="fw-row"][data-id="${id}"]`);

test('Homematic: an offered version is updated from the selection', async ({page, request}, info) => {
    const address = `FWB000000${run(info.project.name)}`;
    await bidcos(request, address);
    try {
        await open(page);
        const r = row(page, `BidCos-RF/${address}`);
        await expect(r.getByTestId('fw-state')).toHaveText('Up to date');
        await expect(r.getByTestId('fw-check')).toBeDisabled();
        await scenario(request, 'offerFirmware', 'rfd', address, '2.0');
        await expect(r.getByTestId('fw-state')).toHaveText('Update available');
        await expect(r.getByTestId('fw-available')).toHaveText('2.0');
        await expect(r.getByTestId('fw-hint')).toContainText('configuration button');
        // the button and the count keep their place while the selection changes
        const before = await page.getByTestId('fw-update-selected').boundingBox();
        await r.getByTestId('fw-check').check();
        await expect(page.getByTestId('fw-selected')).toHaveText('1 selected');
        expect(await page.getByTestId('fw-update-selected').boundingBox()).toEqual(before);
        await page.getByTestId('fw-update-selected').click();
        await expect(r.getByTestId('fw-state')).toHaveText('Up to date');
        await expect(r.getByTestId('fw-version')).toHaveText('2.0');
    } finally {
        await unteach(request, 'BidCos-RF', 'rfd', address);
    }
});

test('Homematic IP: the transfer with its percent and the time left, then installed', async ({page, request}, info) => {
    const address = `00000000F0000${run(info.project.name)}`;
    const id = `HmIP-RF/${address}`;
    await hmip(request, address);
    try {
        await open(page);
        const r = row(page, id);
        await scenario(request, 'offerFirmware', 'hmip', address, '2.9.0');
        await expect(r.getByTestId('fw-state')).toHaveText('Waits for the transfer');
        await firmware(request, 'HmIP-RF', address, {
            update_state: 'DELIVER_FIRMWARE_IMAGE',
            transfer: {state: 'running', percent: 37, eta_seconds: 3600},
        });
        await expect(r.getByTestId('fw-state')).toHaveText('Being transferred · 37 %');
        await expect(r.getByTestId('fw-hint')).toHaveText('about 60 min left');
        await expect(r.getByTestId('fw-check')).toBeDisabled();
        await expect(r.getByTestId('fw-state')).toHaveAttribute('data-tone', 'info');
        // the pill keeps its width whatever it says
        const w = (await r.getByTestId('fw-state').boundingBox())!.width;
        await firmware(request, 'HmIP-RF', address, {
            update_state: 'DELIVER_FIRMWARE_IMAGE',
            transfer: {state: 'paused', percent: 40, reason: 'duty-cycle'},
        });
        await expect(r.getByTestId('fw-state')).toHaveText('Transfer paused');
        expect((await r.getByTestId('fw-state').boundingBox())!.width).toBe(w);
        await firmware(request, 'HmIP-RF', address, {update_state: 'READY_FOR_UPDATE'});
        await expect(r.getByTestId('fw-state')).toHaveText('Ready to install');
        // on a phone the row's own button is left out: the selection updates it
        if (info.project.name.startsWith('phone')) {
            await r.getByTestId('fw-check').check();
            await page.getByTestId('fw-update-selected').click();
        } else {
            await r.getByTestId('fw-update').click();
        }
        await expect(r.getByTestId('fw-state')).toHaveText('Up to date');
        await expect(r.getByTestId('fw-version')).toHaveText('2.9.0');
    } finally {
        await unteach(request, 'HmIP-RF', 'hmip', address);
    }
});

test('a busy radio holds the batch; emptying the queue takes it out', async ({page, request}, info) => {
    const address = `FWC000000${run(info.project.name)}`;
    const id = `BidCos-RF/${address}`;
    await bidcos(request, address);
    await scenario(request, 'offerFirmware', 'rfd', address, '2.0');
    await request.put(`${SYSTEM}/dev/radio-busy/BidCos-RF`);
    try {
        await open(page);
        const r = row(page, id);
        await r.getByTestId('fw-check').check();
        await page.getByTestId('fw-update-selected').click();
        await expect(r.getByTestId('fw-state')).toHaveText('Waits for the radio');
        await expect(page.getByTestId('fw-busy')).toContainText('The radio of Homematic is busy');
        await page.getByTestId('fw-chip-running').click();
        await expect(r).toHaveCount(1);
        await page.getByTestId('fw-cancel').click();
        await expect(r).toHaveCount(0);
        await page.getByTestId('fw-chip-all').click();
        await expect(r.getByTestId('fw-state')).toHaveText('Update available');
        await expect(page.getByTestId('fw-busy')).toHaveCount(0);
        await expect(r.getByTestId('fw-version')).toHaveText('1.9');
    } finally {
        await request.put(`${SYSTEM}/dev/radio-busy/none`);
        await unteach(request, 'BidCos-RF', 'rfd', address);
    }
});

test('a newer version at eQ-3 sends the user to the system page; the groups are left out', async ({
    page,
    request,
}, info) => {
    const address = `00000000F0010${run(info.project.name)}`;
    await hmip(request, address);
    await firmware(request, 'HmIP-RF', address, {latest: '3.0.0'});
    try {
        await open(page);
        const r = row(page, `HmIP-RF/${address}`);
        await expect(r.getByTestId('fw-state')).toHaveText('Newer at eQ-3');
        await expect(r.getByTestId('fw-available')).toHaveText('3.0.0');
        await expect(r.getByTestId('fw-hint')).toContainText('Updates');
        await expect(page.getByTestId('fw-source')).toContainText('The system downloads new device firmware itself.');
        await expect(page.getByTestId('fw-updates-link')).toHaveAttribute('href', '/system/updates#device-firmware');
        await expect(page.locator('[data-testid="fw-row"][data-id^="VirtualDevices/"]')).toHaveCount(0);
        // the page does not overflow a phone
        const overflow = await page.evaluate(() =>
            Math.max(
                document.documentElement.scrollWidth - document.documentElement.clientWidth,
                document.querySelector('[data-testid="page-devices"]')!.scrollWidth -
                    document.querySelector('[data-testid="page-devices"]')!.clientWidth,
            ),
        );
        expect(overflow).toBeLessThanOrEqual(0);
    } finally {
        await unteach(request, 'HmIP-RF', 'hmip', address);
    }
});

test("German: the WebUI's words", async ({page}) => {
    await page.addInitScript(() => localStorage.setItem('logic.language', 'de'));
    await open(page);
    await expect(page.getByTestId('fw-update-selected')).toHaveText('Ausgewählte aktualisieren');
    await expect(page.getByTestId('fw-table').locator('th')).toHaveText([
        '',
        'Bild',
        'Name',
        'Typenbezeichnung',
        'Firmware',
        'Verfügbare Version',
        'Status',
        'Aktion',
    ]);
    await expect(page.getByTestId('fw-chip-update')).toContainText('Update verfügbar');
    await expect(page.getByTestId('help-device-firmware')).toHaveAttribute('href', 'docs/de/#device-firmware');
});
