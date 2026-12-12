import {expect, test, type APIRequestContext, type Page} from '@playwright/test';

import {BASE, copyOf, scenario, SYSTEM, unteach} from './devices-system.js';
import {place} from './nav';

test.use({baseURL: BASE});

// "Gruppen" (D-10): the heating groups as the WebUI's page has them - listed, created with a
// name, a type and its thermostats, edited, deleted after a question; the group's virtual device
// comes into the device list and goes with it. The simulated system is shared by the four
// projects: every group a test creates it deletes again.

const run = (name: string) => ['desktop-light', 'desktop-dark', 'phone-light', 'phone-dark'].indexOf(name) + 1;

async function open(page: Page, name = 'Groups') {
    // (the groups are a place of the navigation; the address is their own)
    await page.goto('./#/devices');
    await place(page, name).click();
    await expect(page).toHaveURL(/#\/groups$/);
    await expect(page.getByTestId('page-title')).toHaveText(name);
    await expect(page.getByTestId('groups')).toHaveAttribute('data-loaded', '');
}

/** Deletes what a failed test left: the groups but the seeded one. */
async function cleanup(request: APIRequestContext) {
    const res = await request.get(`${SYSTEM}/api/system/v1/groups`);
    for (const g of ((await res.json()) as {groups: {id: number}[]}).groups)
        if (g.id !== 1) await request.delete(`${SYSTEM}/api/system/v1/groups/${g.id}`);
}

const row = (page: Page, name: string) =>
    page.getByTestId('group-row').filter({has: page.getByTestId('group-name').getByText(name, {exact: true})});

test('the groups are listed with their type and virtual device', async ({page}, info) => {
    await open(page);
    const r = row(page, 'Heizung Obergeschoss');
    if (info.project.name.startsWith('phone')) {
        // a phone shows type and device under the name
        await expect(r).toContainText('HmIP heating control · INT0000001');
        return;
    }
    await expect(r.getByTestId('group-type')).toHaveText('HmIP heating control');
    await r.getByTestId('group-device').click();
    await expect(page).toHaveURL(/#\/devices\/VirtualDevices\/INT0000001$/);
    // a group's page leads back to the groups as well as to the list
    await page.getByTestId('back-groups').click();
    await expect(page).toHaveURL(/#\/groups$/);
    await expect(page.getByTestId('group-row').first()).toBeVisible();
    await page.goBack();
    await expect(page.getByTestId('back-groups')).toBeVisible();
    await page.goBack();
    await expect(page).toHaveURL(/#\/groups$/);
    await expect(page.getByTestId('group-row').first()).toBeVisible();
    // an address from before the groups had a place of their own is put right
    await page.goto('./#/devices/groups');
    await expect(page).toHaveURL(/#\/groups$/);
    await expect(place(page, 'Groups')).toHaveAttribute('aria-current', 'page');
});

test('a Homematic heating group: created with a thermostat, edited, deleted', async ({page, request}, info) => {
    const name = `Bad ${run(info.project.name)}`;
    try {
        await open(page);
        await page.getByTestId('group-new').click();
        const dialog = page.getByTestId('group-dialog');
        await expect(page.getByTestId('group-save')).toBeDisabled();
        await dialog.getByTestId('group-input-name').fill(name);
        await dialog.getByTestId('group-input-type').selectOption('HomeMatic.heating');
        await expect(dialog.getByTestId('group-members')).toContainText('There are no devices in the group');
        const candidate = dialog.locator('[data-testid="group-candidate"][data-id="LAB0000001"]');
        await expect(candidate).toContainText('Thermostat Bad');
        await candidate.getByTestId('group-member-add').click();
        await expect(dialog.locator('[data-testid="group-member"][data-id="LAB0000001"]')).toHaveCount(1);
        await page.getByTestId('group-save').click();
        await expect(page.getByTestId('notice')).toContainText(`The group "${name}" has been created.`);
        const r = row(page, name);
        await expect(r).toContainText('Heating control');
        // its virtual device is in the device list, named after the group
        const device = (await r.getByTestId('group-device').textContent())!.trim();
        // edited: renamed, the thermostat taken out
        await r.getByTestId('group-edit').click();
        await expect(dialog.getByTestId('group-input-type')).toBeDisabled();
        await dialog.getByTestId('group-input-name').fill(`${name} oben`);
        await dialog
            .locator('[data-testid="group-member"][data-id="LAB0000001"]')
            .getByTestId('group-member-remove')
            .click();
        await page.getByTestId('group-save').click();
        await expect(page.getByTestId('notice')).toContainText(`The group "${name} oben" has been saved.`);
        await place(page, 'Devices').click();
        await page.getByTestId('device-search').fill(device);
        await expect(page.getByTestId('device-name')).toHaveText(`${name} oben ${device}`);
        // deleted after the question
        await place(page, 'Groups').click();
        await row(page, `${name} oben`).getByTestId('group-delete').click();
        await expect(page.getByTestId('group-delete-dialog')).toContainText('virtual device is deleted with it');
        await page.getByTestId('group-delete-confirm').click();
        await expect(page.getByTestId('notice')).toContainText('has been deleted');
        await expect(row(page, `${name} oben`)).toHaveCount(0);
    } finally {
        await cleanup(request);
    }
});

test('a Homematic IP group takes the HmIP thermostats; a refusal is said', async ({page, request}, info) => {
    const address = `00000000E0000${run(info.project.name)}`;
    const d = await copyOf(request, 'hmip', '00000000000006', address);
    d[0]!.TYPE = 'HmIP-eTRV-2';
    await scenario(request, 'addDevice', 'hmip', ...d);
    try {
        await open(page);
        await page.getByTestId('group-new').click();
        const dialog = page.getByTestId('group-dialog');
        await dialog.getByTestId('group-input-type').selectOption('hmip.heating.group');
        await dialog
            .locator(`[data-testid="group-candidate"][data-id="${address}"]`)
            .getByTestId('group-member-add')
            .click();
        await expect(dialog.locator('[data-testid="group-candidate"][data-id="LAB0000001"]')).toHaveCount(0);
        // a name of spaces only cannot be saved
        await dialog.getByTestId('group-input-name').fill('   ');
        await expect(page.getByTestId('group-save')).toBeDisabled();
        await dialog.getByTestId('group-input-name').fill('Wohnen');
        await page.getByTestId('group-save').click();
        await expect(row(page, 'Wohnen')).toContainText('HmIP heating control');
        // the thermostat is in a group now: a second one cannot take it
        await page.getByTestId('group-new').click();
        await dialog.getByTestId('group-input-type').selectOption('hmip.heating.group');
        await expect(dialog.locator(`[data-testid="group-candidate"][data-id="${address}"]`)).toHaveCount(0);
        await page.getByTestId('group-cancel').click();
        // the overflow of a phone
        const overflow = await page.evaluate(() =>
            Math.max(
                document.documentElement.scrollWidth - document.documentElement.clientWidth,
                document.querySelector('[data-testid="page-devices"]')!.scrollWidth -
                    document.querySelector('[data-testid="page-devices"]')!.clientWidth,
            ),
        );
        expect(overflow).toBeLessThanOrEqual(0);
    } finally {
        await cleanup(request);
        await unteach(request, 'HmIP-RF', 'hmip', address);
    }
});

test("German: the WebUI's words", async ({page}) => {
    await page.addInitScript(() => localStorage.setItem('logic.language', 'de'));
    await open(page, 'Gruppen');
    await expect(page.getByTestId('groups-table').locator('th')).toHaveText([
        'Gruppenname',
        'Gruppentyp',
        'Virtuelles Gerät',
        'Aktion',
    ]);
    await page.getByTestId('group-new').click();
    await expect(page.getByTestId('group-dialog')).toContainText('Hinzufügbare Geräte');
    await expect(page.getByTestId('group-dialog')).toContainText('Gruppengeräte');
    await expect(page.getByTestId('help-device-groups')).toHaveAttribute('href', 'docs/de/#device-groups');
});
