import {expect, test, type Page} from '@playwright/test';

import {BASE, call, copyOf, expertMode, scenario, SYSTEM, unteach} from './devices-system.js';

test.use({baseURL: BASE});

// "Geräte anlernen" (D-16): a section per radio type, each with its own teach-in mode; the HmIP
// codes, a declined key and a refused pairing said in the system's words; the BidCos security key
// prompt; the wired search; the devices found named in the dialog. The simulated system is shared
// by the four projects, which run one after the other: every device a test teaches in it takes
// away again, and every scripted HmIP device has an SGTIN of its project.

const section = (page: Page, id: string) => page.locator(`[data-testid="ti-section"][data-section="${id}"]`);

// a number per project, so the scripted SGTINs and serials of one run do not meet another's
const run = (name: string) => ['desktop-light', 'desktop-dark', 'phone-light', 'phone-dark'].indexOf(name) + 1;

async function open(page: Page) {
    await page.goto('./#/devices');
    await page.getByTestId('teach-in-open').click();
    await expect(page).toHaveURL(/#\/devices\/teach-in$/);
    await expect(page.getByTestId('teach-in-body')).toHaveAttribute('data-loaded', '');
}

test('a section per radio type, each started and ended on its own; closing ends them', async ({page, request}) => {
    await open(page);
    await expect(page.getByTestId('ti-section')).toHaveCount(3);
    await expect(page.getByTestId('ti-section').locator('h3')).toHaveText([
        'Homematic IP',
        'Homematic',
        'Homematic Wired',
    ]);
    const bidcos = section(page, 'bidcos');
    await expect(bidcos.getByTestId('ti-remaining')).toHaveText('Teach-in mode not active');
    const start = bidcos.getByTestId('ti-start');
    await expect(start).toHaveText('Teach-in HM device');
    const before = await start.boundingBox();
    await start.click();
    await expect(bidcos.getByTestId('ti-remaining')).toHaveText(/^Teach-in mode (60|59|58) s active$/);
    // the button keeps its box with its other word
    await expect(start).toHaveText('Extend');
    expect((await start.boundingBox())?.width).toBe(before?.width);
    expect(await scenario(request, 'getInstallMode', 'rfd')).toBeGreaterThan(50);
    expect(await scenario(request, 'getInstallMode', 'hmip')).toBe(0);
    // the countdown runs
    await expect(bidcos.getByTestId('ti-remaining')).toHaveText(/^Teach-in mode 5[0-7] s active$/, {timeout: 12_000});
    await bidcos.getByTestId('ti-stop').click();
    await expect(bidcos.getByTestId('ti-remaining')).toHaveText('Teach-in mode not active');
    expect(await scenario(request, 'getInstallMode', 'rfd')).toBe(0);
    // HmIP on its own; closing the dialog ends it and leads back to the list
    await section(page, 'hmip').getByTestId('ti-start').click();
    await expect(section(page, 'hmip').getByTestId('ti-remaining')).toHaveText(/active$/);
    expect(await scenario(request, 'getInstallMode', 'hmip')).toBeGreaterThan(50);
    await page.getByTestId('ti-close').click();
    await expect(page.getByTestId('teach-in')).toHaveCount(0);
    await expect(page).toHaveURL(/#\/devices$/);
    await expect.poll(() => scenario(request, 'getInstallMode', 'hmip')).toBe(0);
});

test('a BidCos device found is named in the dialog; it leaves the inbox', async ({page, request}, info) => {
    const address = `TCH000000${run(info.project.name)}`;
    await scenario(request, 'scriptNewDevices', 'rfd', await copyOf(request, 'rfd', 'LAB0000002', address), 300);
    try {
        await open(page);
        await section(page, 'bidcos').getByTestId('ti-start').click();
        const found = page.getByTestId('teach-in').getByTestId('inbox-item');
        await expect(found).toHaveCount(1);
        await expect(page.getByTestId('teach-in').getByTestId('inbox')).toContainText('Found');
        await found.getByTestId('inbox-name').fill('Steckdose Flur');
        await found.getByTestId('inbox-done').click();
        await expect(page.getByTestId('ti-notice')).toContainText('"Steckdose Flur" is done.');
        await expect(page.getByTestId('ti-done')).toHaveText('Taught in: Steckdose Flur');
        await page.getByTestId('ti-close').click();
        await expect(page.locator(`[data-testid="device-row"][data-id="BidCos-RF/${address}"]`)).toContainText(
            'Steckdose Flur',
        );
    } finally {
        await unteach(request, 'BidCos-RF', 'rfd', address);
    }
});

test('HmIP codes: a declined key is said as such, the right one pairs; a refused device is named with its reason', async ({
    page,
    request,
}, info) => {
    const n = run(info.project.name);
    const sgtin = `3014F711A00000000000E${n}0${n}`.slice(0, 24).padEnd(24, '0');
    const refused = `3014F711A00000000000F${n}0${n}`.slice(0, 24).padEnd(24, '0');
    const address = `0001D3C99CE${n}0${n}`.slice(0, 14);
    const key = '00112233445566778899AABBCCDDEEFF';
    await scenario(request, 'scriptInclusion', 'hmip', sgtin, {
        key,
        devices: await copyOf(request, 'hmip', '00000000000006', address),
    });
    try {
        await open(page);
        const hmip = section(page, 'hmip');
        // not a code
        await hmip.getByTestId('ti-sgtin').fill('3014');
        await hmip.getByTestId('ti-add').click();
        await expect(page.getByTestId('ti-code-error')).toContainText('That is no SGTIN');
        // a wrong key: declined
        await hmip.getByTestId('ti-sgtin').fill(sgtin.replace(/(.{4})/g, '$1-').replace(/-$/, ''));
        await hmip.getByTestId('ti-key').fill('FF112233445566778899AABBCCDDEEFF');
        await hmip.getByTestId('ti-add').click();
        const code = hmip.locator(`[data-testid="ti-code"][data-sgtin="${sgtin}"]`);
        await expect(code.getByTestId('ti-code-state')).toHaveText('Code recorded - waiting for the device');
        await hmip.getByTestId('ti-start').click();
        await expect(code).toHaveAttribute('data-state', 'failed');
        await expect(code.getByTestId('ti-code-state')).toContainText('the key given to the system for it');
        // the whole QR text pasted into one field replaces the code's key: it pairs
        await hmip.getByTestId('ti-key').fill(`EQ01SG${sgtin}DLK${key}`);
        await hmip.getByTestId('ti-add').click();
        await expect(
            page.getByTestId('teach-in').locator(`[data-testid="inbox-item"][data-id="HmIP-RF/${address}"]`),
        ).toHaveCount(1);
        await expect(code).toHaveAttribute('data-state', 'paired');
        await expect(code.getByTestId('ti-code-state')).toHaveText('Taught in');
        await code.getByTestId('ti-code-remove').click();
        await expect(code).toHaveCount(0);

        // without a code: the key server refuses the device, and the dialog says why
        await scenario(request, 'scriptInclusion', 'hmip', refused, {refuse: 'key-server'});
        await hmip.getByTestId('ti-start').click();
        await expect(page.locator(`[data-testid="ti-failure"][data-sgtin="${refused}"]`)).toContainText(
            "eQ-3's key server did not accept the device",
        );
        await page.getByTestId('ti-close').click();
    } finally {
        await call(request, 'HmIP-RF', 'setInstallMode', false);
        // a scripted device left in reach would join the next spec's install mode
        await scenario(request, 'removeInclusion', 'hmip', sgtin);
        await scenario(request, 'removeInclusion', 'hmip', refused);
        await unteach(request, 'HmIP-RF', 'hmip', address);
    }
});

test('the system without a key server says that a device needs its code', async ({page, request}) => {
    await request.put(`${SYSTEM}/dev/keyserver-mode/LOCAL`);
    try {
        await open(page);
        await expect(section(page, 'hmip')).toContainText('without the key server');
    } finally {
        await request.put(`${SYSTEM}/dev/keyserver-mode/KEYSERVER_LOCAL`);
    }
});

test('a BidCos device with another security key: the prompt, the key, the device', async ({page, request}, info) => {
    const serial = `KEY000000${run(info.project.name)}`;
    // a key per project: the simulator keeps the last temporary key and does not tell the install
    // modes apart, so the previous project's key would pair the device at once
    const key = `their-key-${run(info.project.name)}`;
    await scenario(request, 'scriptKeyMismatch', 'rfd', serial, {
        key,
        devices: await copyOf(request, 'rfd', 'LAB0000003', serial),
    });
    try {
        await open(page);
        const bidcos = section(page, 'bidcos');
        await bidcos.getByTestId('ti-start').click();
        await expect(bidcos.getByTestId('ti-mismatch')).toContainText(
            `Maybe an unknown security key is allocated to the device ${serial}`,
        );
        await bidcos.getByTestId('ti-temp-key').fill(key);
        await bidcos.getByTestId('ti-temp-key-set').click();
        await expect(
            page.getByTestId('teach-in').locator(`[data-testid="inbox-item"][data-id="BidCos-RF/${serial}"]`),
        ).toHaveCount(1);
        await expect(bidcos.getByTestId('ti-mismatch')).toHaveCount(0);
        await page.getByTestId('ti-close').click();
    } finally {
        await unteach(request, 'BidCos-RF', 'rfd', serial);
    }
});

test("teach-in by serial number is expert mode's, and says when it fails", async ({page}) => {
    await open(page);
    await expect(section(page, 'bidcos').getByTestId('ti-serial-box')).toHaveCount(0);
    await page.getByTestId('ti-close').click();
    await expertMode(page, true);
    try {
        await open(page);
        const bidcos = section(page, 'bidcos');
        await expect(bidcos.getByTestId('ti-serial-box')).toContainText('Expert');
        await bidcos.getByTestId('ti-serial').fill('NOPE000001');
        await bidcos.getByTestId('ti-serial-add').click();
        await expect(bidcos.getByTestId('ti-serial-error')).toContainText('Teaching in with the serial number failed');
        await page.getByTestId('ti-close').click();
    } finally {
        await expertMode(page, false);
    }
});

test('the wired search finds the devices on the bus', async ({page, request}, info) => {
    const address = `WIR000000${run(info.project.name)}`;
    await scenario(request, 'scriptNewDevices', 'wired', await copyOf(request, 'rfd', 'LAB0000002', address));
    try {
        await open(page);
        const wired = section(page, 'wired');
        await wired.getByTestId('ti-search').click();
        await expect(wired.getByTestId('ti-searched')).toHaveText('One device found.');
        await expect(
            page.getByTestId('teach-in').locator(`[data-testid="inbox-item"][data-id="BidCos-Wired/${address}"]`),
        ).toHaveCount(1);
    } finally {
        await unteach(request, 'BidCos-Wired', 'wired', address);
    }
});

test('the dialog is an address of its own; on a phone the button floats', async ({page}, info) => {
    await page.goto('./#/devices/teach-in');
    await expect(page.getByTestId('teach-in-body')).toHaveAttribute('data-loaded', '');
    await page.reload();
    await expect(page.getByTestId('teach-in-body')).toHaveAttribute('data-loaded', '');
    await page.keyboard.press('Escape');
    await expect(page.getByTestId('teach-in')).toHaveCount(0);
    await expect(page).toHaveURL(/#\/devices$/);
    const button = await page.getByTestId('teach-in-open').boundingBox();
    const viewport = page.viewportSize();
    if (info.project.name.startsWith('phone')) {
        expect(button && viewport && button.y + button.height > viewport.height - 40).toBe(true);
    } else {
        expect(button && button.y < 120).toBe(true);
    }
});
