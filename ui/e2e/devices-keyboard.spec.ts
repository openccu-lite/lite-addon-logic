import {expect, test} from '@playwright/test';

import {BASE, object} from './devices-system.js';

test.use({baseURL: BASE});

// Undo, keyboard and deep links (plan §5.4, §6 flows 10 and 12): a device's name, room and
// function are changed on its page and undone from the notice that confirms them; "/" focuses the
// search, Enter opens, Esc closes or empties; occulited's Status page and Logic link a device - or
// one of its channels - by its address. The simulated system is shared: what a spec writes it undoes.

const DIMMER = './#/devices/HmIP-RF/00000000000006';
const REF = 'HmIP-RF.00000000000006';

test('renames a device on its page, its channels follow; undone from the notice', async ({page, request}) => {
    const before = await object(request, REF);
    const channel = await object(request, REF + ':3');
    expect(before?.name).toBe('Dimmer Esstisch');
    await page.goto(DIMMER);
    await expect(page.getByTestId('device-title')).toContainText('Dimmer Esstisch');
    await page.getByTestId('rename').click();
    const input = page.getByTestId('name-input');
    await expect(input).toHaveValue('Dimmer Esstisch');
    await expect(input).toBeFocused();
    // Esc leaves it as it was
    await input.fill('Nicht so');
    await input.press('Escape');
    await expect(page.getByTestId('name-input')).toHaveCount(0);
    await expect(page.getByTestId('device-title')).toContainText('Dimmer Esstisch');
    // an empty name is not one
    await page.getByTestId('rename').click();
    await input.fill('  ');
    await expect(page.getByTestId('name-apply')).toBeDisabled();
    // Enter writes it
    await input.fill('Dimmer Kueche');
    await input.press('Enter');
    await expect(page.getByTestId('notice')).toContainText('"Dimmer Esstisch" is now called "Dimmer Kueche".');
    await expect(page.getByTestId('device-title')).toContainText('Dimmer Kueche');
    expect((await object(request, REF))?.name).toBe('Dimmer Kueche');
    expect((await object(request, REF + ':3'))?.name).toBe('Dimmer Kueche:3');
    await page.getByTestId('notice-undo').click();
    await expect(page.getByTestId('notice')).toContainText('Undone.');
    await expect(page.getByTestId('device-title')).toContainText('Dimmer Esstisch');
    expect(await object(request, REF)).toEqual(before);
    expect(await object(request, REF + ':3')).toEqual(channel);
});

test("a device's room and function on its page; each undone from the notice", async ({page, request}) => {
    const before = await object(request, REF);
    const channel = await object(request, REF + ':3');
    await page.goto(DIMMER);
    const room = page.getByTestId('device-room-select');
    await room.selectOption({label: 'Upper floor › Bathroom'});
    await expect(page.getByTestId('notice')).toContainText('The room of "Dimmer Esstisch" has been changed.');
    expect((await object(request, REF))?.enums).toContain('room/og/bad');
    expect((await object(request, REF + ':3'))?.enums).toContain('room/og/bad');
    await page.getByTestId('notice-undo').click();
    await expect(page.getByTestId('notice')).toContainText('Undone.');
    expect(await object(request, REF)).toEqual(before);
    expect(await object(request, REF + ':3')).toEqual(channel);
    await page.getByTestId('device-function-select').selectOption({label: 'Heating'});
    await expect(page.getByTestId('notice')).toContainText('The function of "Dimmer Esstisch" has been changed.');
    expect((await object(request, REF))?.enums).toEqual(['function/heizung', 'room/wohnzimmer']);
    await page.getByTestId('notice-undo').click();
    await expect(page.getByTestId('notice')).toContainText('Undone.');
    expect(await object(request, REF)).toEqual(before);
    expect(await object(request, REF + ':3')).toEqual(channel);
});

test('"/" focuses the search, Enter opens the one device found or moves to the first, Esc empties it', async ({
    page,
}) => {
    await page.goto('./#/devices');
    const search = page.getByTestId('device-search');
    await expect(page.getByTestId('device-row').first()).toBeVisible();
    await page.locator('body').press('/');
    await expect(search).toBeFocused();
    await expect(search).toHaveValue('');
    await page.keyboard.type('Dimmer Esstisch');
    await expect(page.getByTestId('device-row')).toHaveCount(1);
    await page.keyboard.press('Enter');
    await expect(page.getByTestId('device-title')).toContainText('Dimmer Esstisch');
    // back to the list as it was left
    await page.getByTestId('back').click();
    await expect(search).toHaveValue('Dimmer Esstisch');
    await search.press('Escape');
    await expect(search).toHaveValue('');
    await expect(page).toHaveURL(/#\/devices$/);
    // several found: Enter goes to the first, Enter on it opens it
    await search.fill('HmIP');
    const first = page.getByTestId('device-name').first();
    const name = (await first.textContent())!.trim();
    await search.press('Enter');
    await expect(first).toBeFocused();
    await page.keyboard.press('Enter');
    await expect(page.getByTestId('device-title')).toContainText(name);
});

test('"/" leaves a field alone', async ({page}) => {
    await page.goto('./#/devices/rooms');
    const field = page.getByTestId('taxonomy-room').getByTestId('node-new');
    await field.click();
    await page.keyboard.press('/');
    await expect(field).toHaveValue('/');
    await expect(field).toBeFocused();
});

test('an open dialog keeps "/" from the search; Esc closes the dialog', async ({page}) => {
    await page.goto('./#/devices/teach-in');
    await expect(page.getByTestId('teach-in')).toBeVisible();
    await page.keyboard.press('/');
    await expect(page.getByTestId('device-search')).not.toBeFocused();
    await page.keyboard.press('Escape');
    await expect(page.getByTestId('teach-in')).toHaveCount(0);
    await expect(page).toHaveURL(/#\/devices$/);
});

test("a channel's address opens its device (occulited's Status page, Logic)", async ({page}) => {
    await page.goto(DIMMER + ':3');
    await expect(page.getByTestId('device-title')).toContainText('Dimmer Esstisch');
    await page.goto('./#/devices/HmIP-RF/00000000000006%3A0');
    await expect(page.getByTestId('device-title')).toContainText('Dimmer Esstisch');
});
