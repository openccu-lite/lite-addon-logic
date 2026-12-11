import {expect, test, type APIRequestContext, type Page} from '@playwright/test';

import {BASE, call} from './devices-system.js';

test.use({baseURL: BASE});

// A thermostat's week profile is a device setting: the heating group of the fake system (an HmIP
// heating control, INT0000001) has its profiles in its MASTER paramset, and the device's settings
// page shows homematic-device-config's week editor in the simple view; a changed slot is written
// with "Apply" and nothing else. What the spec writes it puts back.

const GROUP = 'INT0000001';
const editor = (page: Page) => page.locator('[data-editor="week-profile"]');

async function master(request: APIRequestContext): Promise<Record<string, unknown>> {
    return (await call(request, 'VirtualDevices', 'getParamset', `${GROUP}:1`, 'MASTER')) as Record<string, unknown>;
}

test("a thermostat group's week profile: shown on its settings page, a slot changed and written", async ({
    page,
    request,
}) => {
    const before = await master(request);
    const key = 'P1_TEMPERATURE_MONDAY_1';
    expect(before[key]).toBeDefined();
    const next = Number(before[key]) === 21.5 ? 20.5 : 21.5;
    try {
        await page.goto(`./#/devices/VirtualDevices/${GROUP}`);
        await expect(page.getByTestId('settings')).toHaveAttribute('data-loaded', '');
        await expect(editor(page)).toBeVisible();
        // no parameter ids in the simple view
        await expect(editor(page)).not.toContainText('P1_ENDTIME');
        const temperature = editor(page).locator('input[aria-label$=" 1"]').nth(1);
        await temperature.fill(String(next));
        await temperature.blur();
        await expect(page.getByTestId('settings-apply')).toBeEnabled();
        await page.getByTestId('settings-apply').click();
        await expect.poll(async () => Number((await master(request))[key])).toBe(next);
        // only that slot changed
        const after = await master(request);
        const changed = Object.keys(after).filter((k) => JSON.stringify(after[k]) !== JSON.stringify(before[k]));
        expect(changed).toEqual([key]);
    } finally {
        await call(request, 'VirtualDevices', 'putParamset', `${GROUP}:1`, 'MASTER', {[key]: {double: Number(before[key])}});
    }
});
