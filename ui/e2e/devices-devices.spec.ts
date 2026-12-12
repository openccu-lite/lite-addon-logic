import {expect, test, type APIRequestContext, type Page} from '@playwright/test';

import {BASE, call, meta, scenario} from './devices-system.js';

test.use({baseURL: BASE});

// The device list against the simulated system: every device of every interface and the
// groups, by its name from the system's metadata, with the system's pictures and the WebUI's
// words; search, chips, rooms and functions, the grouping by room, each in the address; what the
// list does when a device changes, a part of the system goes down, a device goes - live, without
// a reload. The simulator is shared by every spec and project: what a spec changes it puts back.

const row = (page: Page, name: string | RegExp) =>
    page.getByTestId('device-row').filter({has: page.getByTestId('device-name').filter({hasText: name})});

test("lists the devices of every interface and the groups, the unnamed by the WebUI's default name", async ({page}) => {
    await page.goto('./#/devices');
    const table = page.getByTestId('device-table');
    // BidCos-RF, HmIP-RF (with its wired devices) and the heating group of VirtualDevices
    await expect(row(page, 'Rollladen Wohnzimmer')).toContainText('HmIP-BBL');
    await expect(row(page, 'Fensterkontakt Küche')).toContainText('HM-Sec-SC');
    await expect(row(page, 'Schaltaktor Keller')).toContainText('HmIPW-DRS8');
    await expect(row(page, 'Heizung Obergeschoss')).toContainText('HmIP-HEATING');
    // a device nobody named: its type and serial number, as the WebUI names it
    await expect(row(page, 'HmIP-RFUSB 00000000000007')).toHaveCount(1);
    // the radio modules' virtual remote controls are not devices of the list
    await expect(table).not.toContainText('HM-RCV-50');
    await expect(table).not.toContainText('HmIP-RCV-50');
    // the description (Bezeichnung), rooms and functions from the system
    await expect(row(page, 'Rollladen Wohnzimmer')).toContainText('Blind actuator');
    await expect(row(page, 'Rollladen Wohnzimmer').getByTestId('device-rooms')).toHaveText('Living room');
    // a room assigned to a channel counts for its device, as on a CCU
    await expect(row(page, 'Steckdose Stehlampe').getByTestId('device-rooms')).toHaveText('Living room');
    await expect(row(page, 'Thermostat Bad').getByTestId('device-rooms')).toHaveText('Upper floor › Bathroom');
    // the system's pictures, through the addon; a type without one gets the neutral drawing
    const img = row(page, 'Rollladen Wohnzimmer').locator('img');
    await expect(img).toHaveAttribute('src', 'img/250/4_hmip-bbl.png');
    await expect.poll(() => img.evaluate((i: HTMLImageElement) => i.naturalWidth)).toBe(250);
    // every picture in one square box, cut out in both themes: dark lines in light, turned round in
    // dark, the file's ground - transparent or white - blended into the row
    const look = await img.evaluate((i) => {
        const s = getComputedStyle(i);
        const b = i.parentElement!.getBoundingClientRect();
        return {filter: s.filter, blend: s.mixBlendMode, w: b.width, h: b.height, dark: matchMedia('(prefers-color-scheme: dark)').matches};
    });
    expect([look.w, look.h]).toEqual([36, 36]);
    expect(look.blend).toBe(look.dark ? 'screen' : 'multiply');
    if (look.dark) expect(look.filter).toContain('invert(1)');
    else expect(look.filter).toBe('none');
    const noPicture = await row(page, 'HmIP-RFUSB 00000000000007').getByTestId('picture').locator('.hmm-lineart').boundingBox();
    expect([noPicture!.width, noPicture!.height]).toEqual([36, 36]);
    await expect(row(page, 'HmIP-RFUSB 00000000000007').getByTestId('no-picture')).toBeVisible();
    await expect(page.getByTestId('missing-family')).toHaveCount(0);
    await expect(page.getByTestId('count-all')).toHaveText('16');
});

test('searches name, type, serial number, description, room and function; the address keeps it', async ({page}) => {
    await page.goto('./#/devices?q=keller');
    await expect(page.getByTestId('device-search')).toHaveValue('keller');
    // by name (the room is "Basement" in English)
    await expect(page.getByTestId('device-row')).toHaveCount(2);
    await page.getByTestId('device-search').fill('basement');
    await expect(page.getByTestId('device-row')).toHaveCount(3);
    await page.getByTestId('device-search').fill('wrc2');
    await expect(page.getByTestId('device-row')).toHaveCount(3);
    await expect(page).toHaveURL(/#\/devices\?q=wrc2$/);
    await page.getByTestId('device-search').fill('00000000000004');
    await expect(page.getByTestId('device-row')).toHaveCount(1);
    await page.getByTestId('device-search').fill('blind actuator');
    await expect(page.getByTestId('device-row')).toHaveText([/Rollladen Wohnzimmer/]);
    await page.getByTestId('device-search').fill('light hall');
    await expect(page.getByTestId('device-row')).toHaveText([/Wandtaster Diele/]);
    await page.reload();
    await expect(page.getByTestId('device-search')).toHaveValue('light hall');
    await expect(page.getByTestId('device-row')).toHaveCount(1);
    await page.getByTestId('device-search').fill('gibt es nicht');
    await expect(page.getByTestId('no-match')).toBeVisible();
});

test('the chips: Service messages and Update available follow the devices live', async ({page, request}) => {
    await page.goto('./#/devices');
    await expect(page.getByTestId('device-table')).toBeVisible();
    await expect(page.getByTestId('count-inbox')).toHaveText('5');
    const service = Number(await page.getByTestId('count-service').textContent());
    const update = Number(await page.getByTestId('count-update').textContent());
    const chip = (await page.getByTestId('chip-service').boundingBox())!.width;
    await scenario(request, 'setLowBattery', 'hmip', '00000000000006', true);
    await scenario(request, 'offerFirmware', 'hmip', '00000000000009', '1.99.0');
    try {
        // no reload: the daemon's stream says the model changed
        await expect(row(page, 'Dimmer Esstisch').getByTestId('state')).toHaveText('Battery status low');
        await expect(row(page, 'Wandtaster Diele').getByTestId('state')).toHaveText('Update available');
        // a device an earlier spec left behind may join meanwhile: each chip counts what its filter shows
        await expect
            .poll(async () => Number(await page.getByTestId('count-service').textContent()))
            .toBeGreaterThan(service);
        await expect
            .poll(async () => Number(await page.getByTestId('count-update').textContent()))
            .toBeGreaterThan(update);
        // the chip keeps its width as its count changes
        expect((await page.getByTestId('chip-service').boundingBox())!.width).toBe(chip);
        await page.getByTestId('chip-service').click();
        await expect(page).toHaveURL(/filter=service/);
        await expect(page.getByTestId('device-row').filter({hasText: 'Dimmer Esstisch'})).toHaveCount(1);
        await expect
            .poll(
                async () =>
                    (await page.getByTestId('device-row').count()) ===
                    Number(await page.getByTestId('count-service').textContent()),
            )
            .toBe(true);
        for (const s of await page.getByTestId('state').allTextContents()) expect(s).not.toBe('OK');
        await page.getByTestId('chip-update').click();
        await expect(page.getByTestId('device-row').filter({hasText: 'Wandtaster Diele'})).toHaveCount(1);
        await expect
            .poll(
                async () =>
                    (await page.getByTestId('device-row').count()) ===
                    Number(await page.getByTestId('count-update').textContent()),
            )
            .toBe(true);
        await page.reload();
        await expect(page.getByTestId('chip-update')).toHaveAttribute('aria-pressed', 'true');
        await page.getByTestId('chip-inbox').click();
        await expect(page.getByTestId('inbox-item')).toHaveCount(5); // the Posteingang in the list's place
        await page.goBack();
        await expect(page.getByTestId('chip-update')).toHaveAttribute('aria-pressed', 'true');
    } finally {
        await scenario(request, 'setLowBattery', 'hmip', '00000000000006', false);
        await call(request, 'HmIP-RF', 'installFirmware', '00000000000009');
    }
    await page.getByTestId('chip-all').click();
    await expect(row(page, 'Dimmer Esstisch').getByTestId('state')).toHaveText('OK');
});

test("every state pill has one width; the state is the WebUI's words", async ({page, request}) => {
    await scenario(request, 'setReachable', 'rfd', 'LAB0000003', false);
    try {
        await page.goto('./#/devices');
        const pill = row(page, 'Fensterkontakt Küche').getByTestId('state');
        await expect(pill).toHaveText('Device communication disturbed');
        // every message is in the tooltip
        await expect(pill).toHaveAttribute('title', /Device communication disturbed/);
        const widths = await page
            .getByTestId('state')
            .evaluateAll((els) => els.map((e) => Math.round(e.getBoundingClientRect().width)));
        expect(new Set(widths).size).toBe(1);
    } finally {
        await scenario(request, 'setReachable', 'rfd', 'LAB0000003', true);
        await call(request, 'BidCos-RF', 'setValue', 'LAB0000003:0', 'STICKY_UNREACH', false);
    }
    // the sticky message stays until it is acknowledged (above), then the device is fine again
    await expect(row(page, 'Fensterkontakt Küche').getByTestId('state')).toHaveText('OK');
});

test('a room and a function narrow the list; "by room" groups it', async ({page}) => {
    await page.goto('./#/devices');
    await page.getByTestId('room-filter').selectOption({label: 'Basement'});
    await expect(page).toHaveURL(/room=room%2Fkeller/);
    await expect(page.getByTestId('device-row')).toHaveCount(3);
    await page.getByTestId('function-filter').selectOption({label: 'Light'});
    await expect(page.getByTestId('device-row')).toHaveText([/Schaltaktor Keller/]);
    await page.getByTestId('room-filter').selectOption({label: 'Room: all'});
    await page.getByTestId('function-filter').selectOption({label: 'Function: all'});
    await page.getByTestId('view-rooms').click();
    await expect(page).toHaveURL(/view=rooms/);
    const groups = page.getByTestId('room-group');
    await expect(groups.locator('h2 > span:first-child')).toHaveText([
        'Living room',
        'Kitchen',
        'Hall',
        'Basement',
        'Upper floor',
        'Upper floor › Bathroom',
        'Without a room',
    ]);
    await expect(groups.filter({hasText: 'Living room'}).getByTestId('device-row')).toHaveCount(3);
    await expect(groups.last().getByTestId('device-row')).toHaveCount(5);
    await page.reload();
    await expect(page.getByTestId('view-rooms')).toHaveAttribute('aria-pressed', 'true');
    await page.getByTestId('view-table').click();
    await expect(page.getByTestId('device-table')).toBeVisible();
});

test('a part of the system that is down: a notice, its devices greyed from the last reading', async ({
    page,
    request,
}) => {
    await page.goto('./#/devices');
    await expect(row(page, 'Rollladen Wohnzimmer')).toBeVisible();
    await scenario(request, 'stopInterface', 'hmip');
    try {
        await expect(page.getByTestId('missing-family')).toHaveText([
            'Homematic IP cannot be reached at the moment. Its devices are those of the last reading.',
        ]);
        await expect(row(page, 'Rollladen Wohnzimmer')).toHaveAttribute('aria-disabled', 'true');
        await expect(row(page, 'Rollladen Wohnzimmer').getByTestId('state')).toHaveText('Unknown');
        await expect(row(page, 'Fensterkontakt Küche')).not.toHaveAttribute('aria-disabled', 'true');
        // a reload keeps them: they are the addon's, not the page's
        await page.reload();
        await expect(row(page, 'Rollladen Wohnzimmer')).toHaveAttribute('aria-disabled', 'true');
    } finally {
        await scenario(request, 'startInterface', 'hmip');
    }
    await expect(page.getByTestId('missing-family')).toHaveCount(0);
    await expect(row(page, 'Rollladen Wohnzimmer')).not.toHaveAttribute('aria-disabled', 'true');
});

test('a device the system deletes goes, a new one comes - live', async ({page, request}) => {
    const all = (await call(request, 'BidCos-RF', 'listDevices')) as {ADDRESS: string}[];
    const descs = all.filter((d) => d.ADDRESS === 'LAB0000002' || d.ADDRESS.startsWith('LAB0000002:'));
    expect(descs.length).toBeGreaterThan(1);
    await page.goto('./#/devices');
    await expect(row(page, 'Steckdose Stehlampe')).toHaveCount(1);
    await scenario(request, 'removeDevice', 'rfd', 'LAB0000002');
    try {
        await expect(row(page, 'Steckdose Stehlampe')).toHaveCount(0);
    } finally {
        await scenario(request, 'addDevice', 'rfd', ...descs);
        // the system removed its names with it (as occulited does): the fixture's back
        await meta(request, 'BidCos-RF.LAB0000002', {name: 'Steckdose Stehlampe'});
        await meta(request, 'BidCos-RF.LAB0000002:1', {
            name: 'Steckdose Stehlampe:1',
            enums: ['room/wohnzimmer', 'function/licht'],
        });
    }
    await expect(row(page, 'Steckdose Stehlampe')).toHaveCount(1);
});

test('a name and a room changed in the system show at once', async ({page, request}, info) => {
    await page.goto('./#/devices');
    await expect(row(page, 'Dimmer Esstisch')).toHaveCount(1);
    await meta(request, 'HmIP-RF.00000000000006', {name: 'Dimmer Küche', enums: ['room/kueche', 'function/licht']});
    try {
        await expect(
            row(page, 'Dimmer Küche').getByTestId(info.project.name.startsWith('phone') ? 'phone-sub' : 'device-rooms'),
        ).toContainText('Kitchen');
    } finally {
        await meta(request, 'HmIP-RF.00000000000006', {
            name: 'Dimmer Esstisch',
            enums: ['room/wohnzimmer', 'function/licht'],
        });
    }
    await expect(
        row(page, 'Dimmer Esstisch').getByTestId(info.project.name.startsWith('phone') ? 'phone-sub' : 'device-rooms'),
    ).toContainText('Living room');
});

test("a device's page is an address of its own", async ({page}) => {
    await page.goto('./#/devices?q=rollladen');
    // "Einstellen" on a desktop; on a phone the row's name (the button column is left out there)
    const r = row(page, 'Rollladen Wohnzimmer');
    if (await r.getByTestId('device-set').isVisible()) await r.getByTestId('device-set').click();
    else await r.getByTestId('device-name').click();
    await expect(page).toHaveURL(/#\/devices\/HmIP-RF\/00000000000004\?q=rollladen$/);
    await expect(page.getByTestId('device-title')).toContainText('Rollladen Wohnzimmer');
    await expect(page.getByTestId('device-type')).toHaveText('HmIP-BBL · Blind actuator · Firmware 1.0.2');
    // the room and the function, changed here (an administrator's page)
    await expect(page.getByTestId('device-room-select').locator('option:checked')).toHaveText('Living room');
    await expect(page.getByTestId('device-function-select').locator('option:checked')).toHaveText('Closure');
    await expect(page.getByTestId('device-page').locator('img')).toHaveAttribute('src', 'img/250/4_hmip-bbl.png');
    // back to the list as it was left
    await page.getByTestId('back').click();
    await expect(page).toHaveURL(/#\/devices\?q=rollladen$/);
    await expect(page.getByTestId('device-row')).toHaveCount(1);
    await page.goBack();
    await page.reload();
    await expect(page.getByTestId('device-title')).toContainText('Rollladen Wohnzimmer');
    // after the reload the way back still knows the list's search (B-1)
    await page.getByTestId('back').click();
    await expect(page).toHaveURL(/#\/devices\?q=rollladen$/);
    await expect(page.getByTestId('device-search')).toHaveValue('rollladen');
    await expect(page.getByTestId('device-row')).toHaveCount(1);
    await page.goto('./#/devices/HmIP-RF/NOPE');
    await expect(page.getByTestId('no-device')).toBeVisible();
});

test('on a phone the list is rows of picture, name with room and type, and state', async ({page}, info) => {
    test.skip(!info.project.name.startsWith('phone'), 'the phone layout');
    await page.goto('./#/devices');
    await expect(page.getByTestId('device-table')).toBeVisible();
    await expect(page.getByTestId('device-table').locator('thead')).toBeHidden();
    const r = row(page, 'Rollladen Wohnzimmer');
    await expect(r.locator('.dev-col-type')).toBeHidden();
    await expect(r.locator('.dev-col-action')).toBeHidden();
    await expect(r.getByTestId('device-rooms')).toBeHidden();
    await expect(r.getByTestId('phone-sub')).toHaveText('Living room · HmIP-BBL');
    await expect(row(page, 'HmIP-RFUSB 00000000000007').getByTestId('phone-sub')).toHaveText('HmIP-RFUSB');
    await expect(r.getByTestId('state')).toBeVisible();
    const over = await page.evaluate(() =>
        Math.max(
            document.documentElement.scrollWidth - document.documentElement.clientWidth,
            document.querySelector('[data-testid="page-devices"]')!.scrollWidth - document.querySelector('[data-testid="page-devices"]')!.clientWidth,
        ),
    );
    expect(over).toBeLessThanOrEqual(0);
    // the name opens the device's page
    await r.getByTestId('device-name').click();
    await expect(page.getByTestId('device-title')).toContainText('Rollladen Wohnzimmer');
});

test("German: the WebUI's words for the states and the grouping", async ({
    page,
    request,
}: {
    page: Page;
    request: APIRequestContext;
}) => {
    await page.addInitScript(() => localStorage.setItem('logic.language', 'de'));
    await scenario(request, 'setLowBattery', 'hmip', '00000000000006', true);
    try {
        await page.goto('./#/devices?view=rooms');
        await expect(row(page, 'Dimmer Esstisch').first().getByTestId('state')).toHaveText(
            'Batterieladezustand gering',
        );
        await expect(row(page, 'Rollladen Wohnzimmer').getByTestId('state')).toHaveText('In Ordnung');
        await expect(page.getByTestId('room-group').last().locator('h2')).toContainText('Ohne Raum');
        await expect(row(page, 'Rollladen Wohnzimmer')).toContainText('Jalousieaktor');
    } finally {
        await scenario(request, 'setLowBattery', 'hmip', '00000000000006', false);
    }
});
