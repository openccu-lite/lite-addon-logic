import {expect, test, type Page} from '@playwright/test';

import {BASE} from './devices-system.js';

test.use({baseURL: BASE});

// What Logic itself keeps for a device, in the devices area: a device helper (a mark in the list
// row, the helper named in its tooltip, the mark leading to its variable), the system variables
// assigned to a channel (a count in the row; on the device's page under their channel with their
// value) and the programs that use the device. From e2e/devices-seed: the helper "Energie
// Esstisch" on the dimmer, the variable "Fenster Küche offen" on the window contact's channel 1,
// the program "Esstisch abends" switching the dimmer.

const row = (page: Page, name: string) =>
    page.getByTestId('device-row').filter({has: page.getByTestId('device-name').filter({hasText: name})});

test('the list marks the devices Logic keeps something for', async ({page}) => {
    await page.goto('./#/devices');
    const dimmer = row(page, 'Dimmer Esstisch');
    await expect(dimmer.getByTestId('helper-mark')).toHaveText('Helper');
    await expect(dimmer.getByTestId('helper-mark')).toHaveAttribute('title', 'Device helper: Energy: Energie Esstisch');
    await expect(dimmer.getByTestId('helper-mark')).toHaveAttribute('href', '#/variables/energie-esstisch');
    // (a helper's variable counts as assigned to its channel)
    await expect(dimmer.getByTestId('variables-mark')).toHaveText('1 system variable assigned');
    const contact = row(page, 'Fensterkontakt Küche');
    await expect(contact.getByTestId('variables-mark')).toHaveText('1 system variable assigned');
    await expect(contact.getByTestId('variables-mark')).toHaveAttribute('title', 'Fenster Küche offen');
    await expect(contact.getByTestId('helper-mark')).toHaveCount(0);
    // a device Logic keeps nothing for has no mark
    await expect(row(page, 'Rollladen Wohnzimmer').locator('.dev-mark')).toHaveCount(0);
    // the variables mark opens the device's page
    await contact.getByTestId('variables-mark').click();
    await expect(page.getByTestId('device-title')).toContainText('Fensterkontakt Küche');
});

test("the device's page: its helper, its channels' variables with their values, the programs that use it", async ({
    page,
}) => {
    await page.goto('./#/devices/BidCos-RF/LAB0000003');
    const refs = page.getByTestId('device-refs');
    await expect(refs.getByTestId('device-var-channel')).toHaveText([/^Channel 1/]);
    const v = refs.getByTestId('device-variable');
    await expect(v).toHaveCount(1);
    await expect(v.locator('a')).toHaveText('Fenster Küche offen');
    await expect(v.locator('a')).toHaveAttribute('href', '#/variables/fenster-kueche');
    await expect(v.getByTestId('device-variable-value')).toHaveText('offen');
    await expect(page.getByTestId('device-programs')).toHaveCount(0);

    await page.goto('./#/devices/HmIP-RF/00000000000006');
    await expect(page.getByTestId('device-helper')).toContainText('Energie Esstisch');
    await expect(page.getByTestId('device-helper')).toContainText('Energy');
    await expect(page.getByTestId('device-helper').locator('a')).toHaveAttribute('href', '#/variables/energie-esstisch');
    await expect(page.getByTestId('device-var-channel')).toHaveText([/^Channel 6/]);
    await expect(page.getByTestId('device-variable').locator('a')).toHaveText('Energie Esstisch');
    const programs = page.getByTestId('device-programs');
    await expect(programs.getByTestId('device-program')).toHaveText(['Esstisch abends']);
    await expect(programs.getByTestId('device-program').locator('a')).toHaveAttribute('href', '#/programs/esstisch-abends');
    await programs.getByTestId('device-programs-all').click();
    await expect(page).toHaveURL(/#\/programs\?device=HmIP-RF\/00000000000006$/);
    await expect(page.getByTestId('device-filter')).toContainText('Dimmer Esstisch');
});

test.describe('in German', () => {
    test.use({locale: 'de-DE'});
    test('the marks and the sections', async ({page}) => {
        await page.addInitScript(() => localStorage.setItem('logic.language', 'de'));
        await page.goto('./#/devices');
        await expect(row(page, 'Dimmer Esstisch').getByTestId('helper-mark')).toHaveText('Helfer');
        await expect(row(page, 'Dimmer Esstisch').getByTestId('helper-mark')).toHaveAttribute(
            'title',
            'Gerätehelfer: Energie: Energie Esstisch',
        );
        await expect(row(page, 'Fensterkontakt Küche').getByTestId('variables-mark')).toHaveText(
            '1 Systemvariable zugeordnet',
        );
        await page.goto('./#/devices/HmIP-RF/00000000000006');
        await expect(page.getByTestId('device-refs')).toContainText('Gerätehelfer');
        await expect(page.getByTestId('device-programs')).toContainText('Programme');
        await expect(page.getByTestId('device-programs-all')).toHaveText('In den Programmen zeigen');
    });
});
