import {expect, test, type Page} from '@playwright/test';

import {BASE, object} from './devices-system.js';
import {place} from './nav';

test.use({baseURL: BASE});

// The rooms and functions: created, renamed and deleted in the editor (deleting asks in the
// page's dialog and says how many devices lose the assignment), and assigned to many devices at
// once from the list - each undone from the notice. The simulated system is shared: what a spec
// changes it puts back.

const node = (page: Page, name: string) =>
    page.getByTestId('node').filter({has: page.getByTestId('node-name').filter({hasText: new RegExp(`^${name}$`)})});
const row = (page: Page, name: string) =>
    page.getByTestId('device-row').filter({has: page.getByTestId('device-name').filter({hasText: name})});

test('a room is created, renamed and deleted; each undone', async ({page}) => {
    await page.goto('./#/devices');
    // (the rooms and functions are a place of the navigation; the address is their own)
    await place(page, 'Rooms and functions').click();
    await expect(page).toHaveURL(/#\/rooms$/);
    await expect(page.getByTestId('page-title')).toHaveText('Rooms and functions');
    const rooms = page.getByTestId('taxonomy-room');
    await expect(rooms.getByTestId('node')).toHaveCount(6);
    await expect(rooms.getByTestId('node-add')).toBeDisabled();
    await rooms.getByTestId('node-new').fill('Garage');
    await rooms.getByTestId('node-add').click();
    await expect(page.getByTestId('notice')).toContainText('"Garage" has been created.');
    await expect(node(page, 'Garage')).toHaveAttribute('data-id', 'room/garage');
    await expect(node(page, 'Garage').getByTestId('node-count')).toHaveText('0 devices');
    // renamed (in both languages, as it was the same in both); Escape leaves the field
    await node(page, 'Garage').getByTestId('node-rename').click();
    await page.getByTestId('node-input').press('Escape');
    await node(page, 'Garage').getByTestId('node-rename').click();
    await page.getByTestId('node-input').fill('Carport');
    await page.getByTestId('node-input').press('Enter');
    await expect(page.getByTestId('notice')).toContainText('"Carport" has been renamed.');
    await expect(node(page, 'Carport')).toHaveAttribute('data-id', 'room/garage');
    await page.getByTestId('notice-undo').click();
    await expect(node(page, 'Garage')).toHaveCount(1);
    // deleted after the question; cancelled first
    await node(page, 'Garage').getByTestId('node-delete').click();
    await expect(page.getByTestId('delete-text')).toHaveText('No device is assigned to it.');
    await page.getByTestId('delete-cancel').click();
    await expect(node(page, 'Garage')).toHaveCount(1);
    await node(page, 'Garage').getByTestId('node-delete').click();
    await page.getByTestId('delete-confirm').click();
    await expect(page.getByTestId('notice')).toContainText('"Garage" has been deleted.');
    await expect(node(page, 'Garage')).toHaveCount(0);
    await page.getByTestId('notice-undo').click();
    await expect(node(page, 'Garage')).toHaveCount(1);
    // the creation undone: gone again
    await node(page, 'Garage').getByTestId('node-delete').click();
    await page.getByTestId('delete-confirm').click();
    await expect(node(page, 'Garage')).toHaveCount(0);
    await expect(rooms.getByTestId('node')).toHaveCount(6);
    // back to the list
    await place(page, 'Devices').click();
    await expect(page).toHaveURL(/#\/devices$/);
});

test('deleting a room says how many devices lose it; undone, they have it again', async ({page, request}) => {
    await page.goto('./#/devices/rooms');
    await expect(node(page, 'Basement').getByTestId('node-count')).toHaveText('3 devices');
    await node(page, 'Basement').getByTestId('node-delete').click();
    await expect(page.getByTestId('delete-text')).toContainText('3 devices are assigned to it');
    await page.getByTestId('delete-confirm').click();
    await expect(node(page, 'Basement')).toHaveCount(0);
    expect((await object(request, 'HmIP-RF.00000000000014'))?.enums).toEqual(['function/licht']);
    await page.getByTestId('notice-undo').click();
    await expect(node(page, 'Basement').getByTestId('node-count')).toHaveText('3 devices');
    expect((await object(request, 'HmIP-RF.00000000000014'))?.enums).toEqual(['room/keller', 'function/licht']);
    // one device: the singular
    await expect(node(page, 'Kitchen').getByTestId('node-count')).toHaveText('1 device');
    await node(page, 'Kitchen').getByTestId('node-delete').click();
    await expect(page.getByTestId('delete-text')).toContainText('One device is assigned to it');
    await page.getByTestId('delete-cancel').click();
});

test('a room and a function for several devices at once, with their channels; undone', async ({
    page,
    request,
}, info) => {
    await page.goto('./#/devices?q=light');
    await expect(page.getByTestId('assign-bar')).toHaveCount(0);
    await row(page, 'Dimmer Esstisch').getByTestId('device-check').check();
    await row(page, 'Wandtaster Diele').getByTestId('device-check').check();
    await expect(page.getByTestId('assign-count')).toHaveText('2 selected');
    await expect(page.getByTestId('assign-apply')).toBeDisabled();
    await page.getByTestId('assign-room').selectOption({label: 'Kitchen'});
    await page.getByTestId('assign-apply').click();
    await expect(page.getByTestId('notice')).toContainText('The assignment of 2 devices has been changed.');
    await expect(page.getByTestId('assign-bar')).toHaveCount(0);
    expect((await object(request, 'HmIP-RF.00000000000006'))?.enums).toEqual(['function/licht', 'room/kueche']);
    expect((await object(request, 'HmIP-RF.00000000000009:1'))?.enums).toEqual(['room/kueche']);
    await page.getByTestId('notice-undo').click();
    await expect(page.getByTestId('notice')).toContainText('Undone.');
    expect((await object(request, 'HmIP-RF.00000000000006'))?.enums).toEqual(['room/wohnzimmer', 'function/licht']);
    expect(await object(request, 'HmIP-RF.00000000000009:1')).toBeNull();
    // the box in the head selects every device shown (a phone has no table head)
    if (!info.project.name.startsWith('phone')) {
        await page.getByTestId('select-all').check();
        await expect(page.getByTestId('assign-count')).toHaveText('4 selected');
        await page.getByTestId('select-all').uncheck();
        await expect(page.getByTestId('assign-bar')).toHaveCount(0);
    }
    await row(page, 'Schaltaktor Keller').getByTestId('device-check').check();
    // the device alone, a function taken away
    await page.getByTestId('assign-channels').uncheck();
    await page.getByTestId('assign-function').selectOption({label: 'No function'});
    await page.getByTestId('assign-apply').click();
    await expect(page.getByTestId('notice')).toContainText('The assignment of one device has been changed.');
    expect((await object(request, 'HmIP-RF.00000000000014'))?.enums).toEqual(['room/keller']);
    await page.getByTestId('notice-undo').click();
    await expect(page.getByTestId('notice')).toContainText('Undone.');
    expect((await object(request, 'HmIP-RF.00000000000014'))?.enums).toEqual(['room/keller', 'function/licht']);
    await row(page, 'Dimmer Esstisch').getByTestId('device-check').check();
    await page.getByTestId('assign-clear').click();
    await expect(page.getByTestId('assign-bar')).toHaveCount(0);
});
