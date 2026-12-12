import {expect, test, type Page} from '@playwright/test';

import {BASE, forget, meta, object, scenario} from './devices-system.js';

test.use({baseURL: BASE});

// The Posteingang: the devices without a name as a section on top of the list - a name, room and
// function, the channels taking them over or having their own, the function test, "Fertig" and
// "Alle fertig", each undone from the notice. The simulated system is shared: what a spec
// writes it undoes, and what it forgets it puts back.

const item = (page: Page, id: string) => page.locator(`[data-testid="inbox-item"][data-id="${id}"]`);

test('names a new device, its channels take the name and room over, one keeps its own; undone', async ({
    page,
    request,
}) => {
    await page.goto('./#/devices?filter=inbox');
    await expect(page.getByTestId('inbox-item')).toHaveCount(5);
    const it = item(page, 'HmIP-RF/00000000000010');
    await expect(it).toContainText('HMIP-WRC2');
    await expect(it.getByTestId('inbox-name')).toHaveAttribute('placeholder', 'HMIP-WRC2 00000000000010');
    await it.getByTestId('inbox-name').fill('Taster Bad');
    await it.getByTestId('inbox-room').selectOption({label: 'Upper floor › Bathroom'});
    await it.getByTestId('inbox-channels-toggle').click();
    const channels = it.getByTestId('inbox-channel');
    await expect(channels).toHaveCount(2);
    // what a channel will be called, as it is typed
    await expect(channels.nth(0).getByTestId('inbox-channel-name')).toHaveAttribute('placeholder', 'Taster Bad:1');
    await expect(channels.nth(0).getByTestId('inbox-channel-room')).toHaveValue('*');
    await channels.nth(1).getByTestId('inbox-channel-name').fill('Taster unten');
    await channels.nth(1).getByTestId('inbox-channel-function').selectOption({label: 'Light'});
    await it.getByTestId('inbox-done').click();
    await expect(page.getByTestId('notice')).toContainText('"Taster Bad" is done.');
    await expect(it).toHaveCount(0);
    await expect(page.getByTestId('count-inbox')).toHaveText('4');
    expect(await object(request, 'HmIP-RF.00000000000010')).toEqual({name: 'Taster Bad', enums: ['room/og/bad']});
    expect(await object(request, 'HmIP-RF.00000000000010:0')).toEqual({name: 'Taster Bad:0'});
    expect(await object(request, 'HmIP-RF.00000000000010:1')).toEqual({name: 'Taster Bad:1', enums: ['room/og/bad']});
    expect(await object(request, 'HmIP-RF.00000000000010:2')).toEqual({
        name: 'Taster unten',
        enums: ['function/licht', 'room/og/bad'],
    });
    // in the list by its new name, in its room
    await page.getByTestId('chip-all').click();
    await expect(page.getByTestId('device-row').filter({hasText: 'Taster Bad'})).toHaveCount(1);
    // undone from the notice: new again, nothing left in the metadata
    await page.getByTestId('notice-undo').click();
    await expect(page.getByTestId('notice')).toContainText('Undone.');
    await expect(item(page, 'HmIP-RF/00000000000010')).toHaveCount(1);
    expect(await object(request, 'HmIP-RF.00000000000010')).toBeNull();
    expect(await object(request, 'HmIP-RF.00000000000010:2')).toBeNull();
    await page.getByTestId('notice-close').click();
    await expect(page.getByTestId('notice')).toHaveCount(0);
});

test("without inheritance the channels keep what they have; an empty name keeps the WebUI's", async ({
    page,
    request,
}) => {
    await page.goto('./#/devices');
    const it = item(page, 'HmIP-RF/00000000000011');
    await it.getByTestId('inbox-function').selectOption({label: 'Light'});
    await it.getByTestId('inbox-channels-toggle').click();
    await it.getByTestId('inbox-inherit').uncheck();
    await expect(it.getByTestId('inbox-channel').first().getByTestId('inbox-channel-name')).toHaveAttribute(
        'placeholder',
        'HMIP-WRC2 00000000000011:1',
    );
    await it.getByTestId('inbox-name').press('Enter');
    await expect(page.getByTestId('notice')).toContainText('"HMIP-WRC2 00000000000011" is done.');
    expect(await object(request, 'HmIP-RF.00000000000011')).toEqual({
        name: 'HMIP-WRC2 00000000000011',
        enums: ['function/licht'],
    });
    expect(await object(request, 'HmIP-RF.00000000000011:1')).toBeNull();
    await page.getByTestId('notice-undo').click();
    await expect(page.getByTestId('notice')).toContainText('Undone.');
    expect(await object(request, 'HmIP-RF.00000000000011')).toBeNull();
});

test('"All done" names every new device at once; undone', async ({page}) => {
    await page.goto('./#/devices?filter=inbox');
    await expect(page.getByTestId('inbox-item')).toHaveCount(5);
    await page.getByTestId('inbox-all-done').click();
    await expect(page.getByTestId('notice')).toContainText('5 devices are done.');
    await expect(page.getByTestId('inbox')).toHaveCount(0);
    await expect(page.getByTestId('inbox-empty')).toBeVisible();
    await expect(page.getByTestId('count-inbox')).toHaveText('0');
    await page.getByTestId('notice-undo').click();
    await expect(page.getByTestId('inbox-item')).toHaveCount(5);
    // the inbox is not shown over a search
    await page.getByTestId('device-search').fill('wrc2');
    await expect(page.getByTestId('inbox')).toHaveCount(0);
});

test('the function test switches an actuator and back', async ({page, request}) => {
    // the switch actuator without its names is new
    await forget(request, 'BidCos-RF.LAB0000002');
    await forget(request, 'BidCos-RF.LAB0000002:1');
    try {
        await page.goto('./#/devices');
        const it = item(page, 'BidCos-RF/LAB0000002');
        const button = it.getByTestId('inbox-test');
        const before = await button.boundingBox();
        await button.click();
        await expect(it.getByTestId('inbox-test-result')).toHaveText('Answer received');
        // the button keeps its box whatever the state
        expect((await button.boundingBox())?.width).toBe(before?.width);
        // no test for a device without channels to watch
        await expect(item(page, 'HmIP-RF/00000000000007').getByTestId('inbox-test')).toHaveCount(0);
    } finally {
        await meta(request, 'BidCos-RF.LAB0000002', {name: 'Steckdose Stehlampe'});
        await meta(request, 'BidCos-RF.LAB0000002:1', {
            name: 'Steckdose Stehlampe:1',
            enums: ['room/wohnzimmer', 'function/licht'],
        });
    }
});

test('the function test of a remote waits for it to be operated; cancelled, it ends', async ({page}) => {
    await page.goto('./#/devices');
    const it = item(page, 'HmIP-RF/00000000000011');
    await it.getByTestId('inbox-test').click();
    await expect(it.getByTestId('inbox-test-result')).toHaveText('Please operate the device.');
    await expect(it.getByTestId('inbox-test')).toHaveText('Cancel');
    await it.getByTestId('inbox-test').click();
    await expect(it.getByTestId('inbox-test-result')).toHaveText('');
    await it.getByTestId('inbox-test').click();
    await expect(it.getByTestId('inbox-test-result')).toHaveText('Please operate the device.');
    // (pressed until the daemon, which waits from its own moment on, has heard it)
    await expect(async () => {
        await scenario(page.request, 'fireEvent', 'hmip', '00000000000011:1', 'PRESS_SHORT', true);
        await expect(it.getByTestId('inbox-test-result')).toHaveText('Answer received', {timeout: 1000});
    }).toPass();
});

// The devices that were there when the addon first looked are not the inbox's, named or not: the
// direct links' daemon (playwright.config.ts, 18306) starts on hm-simulator's devices without a
// seeded first reading, and none of them has a name in the metadata.
test('devices that were paired before the addon was installed are not in the inbox', async ({page, request}) => {
    const base = 'http://127.0.0.1:18306/addons/logic/';
    const view = (await (await request.get(base + 'api/v1/devices/view')).json()) as {
        devices: {name: string; new?: boolean; group?: boolean}[];
    };
    expect(view.devices.filter((d) => !d.name && !d.group).length).toBeGreaterThan(0);
    expect(view.devices.filter((d) => d.new)).toEqual([]);
    await page.goto(base + '#/devices');
    await expect(page.getByTestId('device-row').first()).toBeVisible();
    await expect(page.getByTestId('count-inbox')).toHaveText('0');
    await expect(page.getByTestId('inbox-item')).toHaveCount(0);
});
