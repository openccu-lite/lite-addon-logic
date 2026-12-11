import {expect, test} from '@playwright/test';

import {BASE, expertMode} from './devices-system.js';

test.use({baseURL: BASE});

// A device's direct links on its page, read-only, from the links' own model: each leads into its
// editor in the links area, "Show in the links" into the link list narrowed to the device
// (#/links?device=<interface>/<address>); the device's own internal link only the expert view shows.

const DIMMER = './#/devices/HmIP-RF/00000000000006';
// the access point: no links at all
const NONE = './#/devices/HmIP-RF/00000000000005';

test("a device's links on its page, read-only, each leading into its editor", async ({page}) => {
    await page.goto(DIMMER);
    const links = page.getByTestId('device-links');
    await expect(links).toHaveAttribute('data-loaded', '');
    // the two keys of the remote on the dimmer; the dimmer's own internal link is the expert's
    await expect(links.getByTestId('device-link')).toHaveCount(2);
    // (as the links' model names them: the channel's name where the system has one, else its address)
    await expect(links.getByTestId('device-link').first()).toContainText('00000000000011:1 → 00000000000006:3');
    await expect(links.getByTestId('device-link').first().locator('a')).toHaveAttribute(
        'href',
        '#/links/HmIP-RF/00000000000011:1/00000000000006:3',
    );
    await expertMode(page, true);
    try {
        await expect(links.getByTestId('device-link')).toHaveCount(3);
        await expect(links.getByTestId('device-link').filter({hasText: 'Expert'})).toContainText(
            '00000000000006:1 → 00000000000006:3',
        );
    } finally {
        await expertMode(page, false);
    }
    await links.getByTestId('device-link').first().locator('a').click();
    await expect(page).toHaveURL(/#\/links\/HmIP-RF\/00000000000011:1\/00000000000006:3$/);
    await page.goBack();
    await page.getByTestId('device-links-logic').click();
    await expect(page).toHaveURL(/#\/links\?device=HmIP-RF%2F00000000000006$/);
    // a device without any
    await page.goto(NONE);
    await expect(page.getByTestId('device-links-none')).toHaveText('The device has no direct device connections.');
});

test('in German', async ({page}) => {
    await page.addInitScript(() => localStorage.setItem('logic.language', 'de'));
    await page.goto(DIMMER);
    const links = page.getByTestId('device-links');
    await expect(links).toContainText('Direkte Verknüpfungen');
    await expect(links.getByTestId('device-links-logic')).toHaveText('In den Verknüpfungen zeigen');
    await page.goto(NONE);
    await expect(page.getByTestId('device-links-none')).toHaveText('Das Gerät hat keine direkten Verknüpfungen.');
});
