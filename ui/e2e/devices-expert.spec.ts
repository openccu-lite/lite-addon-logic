import {expect, test} from '@playwright/test';

import {BASE, expertMode} from './devices-system.js';

test.use({baseURL: BASE});

// The expert view in the devices area: the one switch of Settings (kept with the account), "Expert"
// at everything only it shows - the list's serial number, interface and transmission mode, the
// device page's serial number, interface, transmission mode and reception. Off, none of it is there.

test("Settings' expert view shows the expert columns and facts; off, none", async ({page}) => {
    await page.goto('./#/devices');
    await expertMode(page, false);
    await expect(page.getByTestId('device-table')).toBeVisible();
    await expect(page.getByTestId('col-serial')).toHaveCount(0);
    await expertMode(page, true);
    try {
        // the list's columns of the expert
        await expect(page.getByTestId('col-serial')).toContainText('Serial number');
        const row = page.locator('[data-testid="device-row"][data-id="HmIP-RF/00000000000004"]');
        await expect(row.getByTestId('device-serial')).toHaveText('00000000000004');
        await expect(row.getByTestId('device-interface')).toHaveText('HmIP-RF');
        await expect(row.getByTestId('device-transmit')).toHaveText('Secured');
        await expect(
            page.locator('[data-testid="device-row"][data-id="BidCos-RF/LAB0000002"]').getByTestId('device-transmit'),
        ).toHaveText(/^(Standard|Secured)$/);
        // the device page's
        await page.goto('./#/devices/HmIP-RF/00000000000004');
        await expect(page.getByTestId('device-serial')).toHaveText('00000000000004');
        await expect(page.getByTestId('device-interface')).toHaveText('HmIP-RF');
        await expect(page.getByTestId('device-transmit')).toHaveText('Secured');
        await expect(page.getByTestId('device-rssi')).not.toHaveText('…');
        // the expert facts do not push a phone's page wider than its screen
        expect(
            await page.evaluate(
                () =>
                    document.documentElement.scrollWidth <= document.documentElement.clientWidth &&
                    document.querySelector('[data-testid="page-devices"]')!.scrollWidth <=
                        document.querySelector('[data-testid="page-devices"]')!.clientWidth,
            ),
        ).toBe(true);
        // a reload keeps it
        await page.reload();
        await expect(page.getByTestId('device-serial')).toHaveText('00000000000004');
    } finally {
        await expertMode(page, false);
    }
    await expect(page.getByTestId('device-serial')).toHaveCount(0);
    await expect(page.getByTestId('device-rssi')).toHaveCount(0);
});

test('in German: "Experte", "Seriennummer", "Übertragungsmodus"', async ({page}) => {
    await page.addInitScript(() => localStorage.setItem('logic.language', 'de'));
    await page.goto('./#/devices');
    await expertMode(page, true);
    try {
        await expect(page.getByTestId('col-serial')).toContainText('Seriennummer');
        await expect(page.getByTestId('col-transmit')).toContainText('Übertragungsmodus');
        await expect(
            page.locator('[data-testid="device-row"][data-id="HmIP-RF/00000000000004"]').getByTestId('device-transmit'),
        ).toHaveText('Gesichert');
    } finally {
        await expertMode(page, false);
    }
});
