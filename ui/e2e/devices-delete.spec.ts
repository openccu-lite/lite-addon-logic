import {expect, test, type APIRequestContext, type Page} from '@playwright/test';

import {BASE, call, copyOf, expertMode, meta, object, scenario, unteach} from './devices-system.js';

test.use({baseURL: BASE});

// "Gerät löschen und zurücksetzen" and "Tauschen" against the simulated system: the device's
// direct device connections named before the click, the WebUI's options (no "Gerät ablernen" on
// Homematic IP), the two ways out offered at once for a device that cannot be reached, a deferred
// delete said on the device's page and cancelled there, the exchange of an unreachable device for
// a new one with the names moving over. Every device a test deletes is a copy it added itself;
// the simulated system is shared by the four projects, so each copy has the project's number.

const run = (name: string) => ['desktop-light', 'desktop-dark', 'phone-light', 'phone-dark'].indexOf(name) + 1;

/** Adds a copy of a simulated device under another address (its channels with it). */
async function add(request: APIRequestContext, simIface: string, from: string, to: string) {
    await scenario(request, 'addDevice', simIface, await copyOf(request, simIface, from, to));
    // the daemon has it (a message of the device before that would not find it)
    const iface = simIface === 'hmip' ? 'HmIP-RF' : 'BidCos-RF';
    await expect.poll(async () => (await request.get(`api/v1/devices/${iface}/${to}`)).status()).toBe(200);
}

async function openPage(page: Page, id: string) {
    await page.goto(`./#/devices/${id}`);
    await expect(page.getByTestId('device-title')).toBeVisible();
}

async function action(page: Page, what: 'Delete' | 'Exchange') {
    await page.getByTestId('device-menu').click();
    await page.getByTestId('device-menu-list').getByRole('menuitem', {name: what}).click();
}

async function openDelete(page: Page) {
    await action(page, 'Delete');
    await expect(page.getByTestId('delete-body')).toHaveAttribute('data-loaded', '');
}

test("what of Logic names the device is named before the click, each a link", async ({page}) => {
    // the dimmer: the program of e2e/devices-seed sets its level, its energy counter is a device helper
    await openPage(page, 'HmIP-RF/00000000000006');
    await openDelete(page);
    await expect(page.getByTestId('delete-programs')).toContainText('One program uses the device and has to be adapted afterwards:');
    await expect(page.getByTestId('delete-program')).toHaveText(['Esstisch abends']);
    await expect(page.getByTestId('delete-helpers')).toContainText('These device helpers of Logic use the device:');
    await expect(page.getByTestId('delete-helper')).toHaveText(['Energie Esstisch']);
    // the helper's own variable is not named again as a variable
    await expect(page.getByTestId('delete-variables')).toHaveCount(0);
    await page.getByTestId('delete-cancel').click();
    await expect(page.getByTestId('delete-dialog')).toHaveCount(0);
    // the window contact: a variable assigned to its channel; the link leads to the variable
    await openPage(page, 'BidCos-RF/LAB0000003');
    await openDelete(page);
    await expect(page.getByTestId('delete-programs')).toHaveCount(0);
    await expect(page.getByTestId('delete-variable')).toHaveText(['Fenster Küche offen']);
    await page.getByTestId('delete-variable').getByRole('link').click();
    await expect(page).toHaveURL(/#\/variables\/fenster-kueche$/);
});

test('a reachable device: its links named first, then reset and deleted, its names going with it', async ({
    page,
    request,
}, info) => {
    const address = `DEL000000${run(info.project.name)}`;
    await add(request, 'rfd', 'LAB0000002', address);
    await meta(request, `BidCos-RF.${address}`, {name: `Löschgerät ${address}`});
    await call(request, 'BidCos-RF', 'addLink', 'LAB0000003:1', `${address}:1`, 'Taster Flur', '');
    try {
        await openPage(page, `BidCos-RF/${address}`);
        await openDelete(page);
        const dialog = page.getByTestId('delete-dialog');
        await expect(dialog).toContainText(`Do you really want to delete the device "Löschgerät ${address}"?`);
        await expect(dialog).toContainText('Deleting cannot be undone.');
        await expect(page.getByTestId('delete-links')).toContainText(
            'The device is used in one direct device connection:',
        );
        await expect(page.getByTestId('delete-link')).toHaveCount(1);
        await expect(page.getByTestId('delete-link')).toContainText('Taster Flur');
        // the WebUI's two options, reset preselected; no way out for a device that answers
        await expect(page.getByTestId('delete-reset').locator('input')).toBeChecked();
        await expect(page.getByTestId('delete-remove')).toContainText('Teach-out device');
        await expect(page.getByTestId('delete-unreachable')).toHaveCount(0);
        // the call is expert mode's
        await expect(page.getByTestId('delete-call')).toHaveCount(0);
        await page.getByTestId('delete-confirm').click();
        // back in the list, which says it
        await expect(page).toHaveURL(/#\/devices$/);
        await expect(page.getByTestId('notice')).toHaveText(new RegExp(`"Löschgerät ${address}" has been deleted\\.`));
        await expect(page.locator(`[data-testid="device-row"][data-id="BidCos-RF/${address}"]`)).toHaveCount(0);
        expect(await scenario(request, 'getDevice', 'rfd', address)).toBeFalsy();
        await expect.poll(() => object(request, `BidCos-RF.${address}`)).toBeNull();
    } finally {
        await unteach(request, 'BidCos-RF', 'rfd', address);
    }
});

test('a device that cannot be reached: "delete automatically later" at once, said on its page and cancelled there', async ({
    page,
    request,
}, info) => {
    const address = `DEF000000${run(info.project.name)}`;
    await add(request, 'rfd', 'LAB0000002', address);
    await scenario(request, 'setReachable', 'rfd', address, false);
    try {
        await openPage(page, `BidCos-RF/${address}`);
        await openDelete(page);
        await expect(page.getByTestId('delete-unreachable')).toContainText('cannot be reached');
        await expect(page.getByTestId('delete-defer').locator('input')).toBeChecked();
        await expect(page.getByTestId('delete-force')).toContainText('Delete from Homematic CCU');
        await expect(page.getByTestId('delete-retry')).toHaveCount(0);
        await page.getByTestId('delete-confirm').click();
        await expect(page.getByTestId('delete-dialog')).toBeHidden();
        await expect(page.getByTestId('delete-deferred')).toContainText(
            'The device is deleted as soon as it can be reached again.',
        );
        await expect(page.getByTestId('notice')).toContainText('is deleted as soon as it can be reached again.');
        expect(await scenario(request, 'getPendingDeletes', 'rfd')).toEqual([{address, flags: 5}]);
        // cancelled: the device stays
        const abort = page.getByTestId('delete-abort');
        await abort.click();
        await expect(page.getByTestId('delete-deferred')).toHaveCount(0);
        await expect(page.getByTestId('notice')).toContainText('has been cancelled.');
        expect(await scenario(request, 'getPendingDeletes', 'rfd')).toEqual([]);
        // deferred again, then the device answers: it goes
        await openDelete(page);
        await page.getByTestId('delete-confirm').click();
        await expect(page.getByTestId('delete-deferred')).toBeVisible();
        await scenario(request, 'setReachable', 'rfd', address, true);
        await expect(page.getByTestId('no-device')).toBeVisible();
        expect(await scenario(request, 'getDevice', 'rfd', address)).toBeFalsy();
    } finally {
        await unteach(request, 'BidCos-RF', 'rfd', address);
    }
});

test('"delete from Homematic CCU" deletes a device that cannot be reached at once; expert mode shows the call', async ({
    page,
    request,
}, info) => {
    const address = `FRC000000${run(info.project.name)}`;
    await add(request, 'rfd', 'LAB0000002', address);
    await scenario(request, 'setReachable', 'rfd', address, false);
    try {
        await openPage(page, `BidCos-RF/${address}`);
        await expertMode(page, true);
        await openDelete(page);
        await expect(page.getByTestId('delete-call')).toContainText(`deleteDevice("${address}", 5)`);
        await page.getByTestId('delete-force').click();
        await page.getByTestId('delete-remove').click();
        await expect(page.getByTestId('delete-call')).toContainText(`deleteDevice("${address}", 2)`);
        await page.getByTestId('delete-confirm').click();
        await expect(page).toHaveURL(/#\/devices$/);
        expect(await scenario(request, 'getDevice', 'rfd', address)).toBeFalsy();
    } finally {
        await unteach(request, 'BidCos-RF', 'rfd', address);
        await page.goto('./#/devices');
        await expertMode(page, false);
    }
});

test('Homematic IP: reset only, no exchange; cancel leaves the device', async ({page, request}, info) => {
    const address = `0002D3C99CE0${run(info.project.name)}`.slice(0, 14);
    await add(request, 'hmip', '00000000000006', address);
    try {
        await openPage(page, `HmIP-RF/${address}`);
        await page.getByTestId('device-menu').click();
        await expect(page.getByTestId('device-menu-list').getByRole('menuitem')).toHaveText(['Delete']);
        await page.getByTestId('device-menu-list').getByRole('menuitem', {name: 'Delete'}).click();
        await expect(page.getByTestId('delete-body')).toHaveAttribute('data-loaded', '');
        await expect(page.getByTestId('delete-reset')).toBeVisible();
        await expect(page.getByTestId('delete-remove')).toHaveCount(0);
        await page.getByTestId('delete-cancel').click();
        await expect(page.getByTestId('delete-dialog')).toBeHidden();
        expect(await scenario(request, 'getDevice', 'hmip', address)).toBeTruthy();
    } finally {
        await unteach(request, 'HmIP-RF', 'hmip', address);
    }
});

test('a group has no delete here: the groups page deletes it', async ({page}) => {
    await openPage(page, 'VirtualDevices/INT0000001');
    await expect(page.getByTestId('device-menu')).toHaveCount(0);
});

test('exchange: a new device takes the place of an unreachable one of its type, with its names', async ({
    page,
    request,
}, info) => {
    const n = run(info.project.name);
    const old = `XCO000000${n}`;
    const fresh = `XCN000000${n}`;
    await add(request, 'rfd', 'LAB0000002', old);
    await add(request, 'rfd', 'LAB0000002', fresh);
    await meta(request, `BidCos-RF.${old}`, {name: `Alte Steckdose ${n}`, enums: ['room/kueche']});
    await meta(request, `BidCos-RF.${fresh}`, {name: `Neue Steckdose ${n}`});
    await scenario(request, 'setReachable', 'rfd', old, false);
    try {
        await openPage(page, `BidCos-RF/${fresh}`);
        await action(page, 'Exchange');
        await expect(page.getByTestId('replace-body')).toHaveAttribute('data-loaded', '');
        const candidate = page.locator(`[data-testid="replace-candidate"][data-id="BidCos-RF/${old}"]`);
        await expect(candidate).toContainText(`Alte Steckdose ${n}`);
        const confirm = page.getByTestId('replace-confirm');
        await expect(confirm).toBeDisabled();
        const summary = page.getByTestId('replace-summary');
        const before = await summary.boundingBox();
        await candidate.click();
        await expect(summary).toHaveText(`"Neue Steckdose ${n}" replaces "Alte Steckdose ${n}".`);
        expect((await summary.boundingBox())?.height).toBe(before?.height);
        await confirm.click();
        await expect(page.getByTestId('replace-dialog')).toBeHidden();
        await expect(page.getByTestId('notice')).toContainText('The devices have been exchanged');
        // the old device is gone, the new one has its names and rooms
        await expect(page.getByTestId('device-title')).toContainText(`Alte Steckdose ${n}`);
        await expect(page.getByTestId('device-room-select').locator('option:checked')).toHaveText('Kitchen');
        expect(await scenario(request, 'getDevice', 'rfd', old)).toBeFalsy();
        // a device of another type with nothing to replace
        await openPage(page, 'BidCos-RF/LAB0000003');
        await action(page, 'Exchange');
        await expect(page.getByTestId('replace-none')).toHaveText('There are no appropriate devices available.');
        await page.getByTestId('replace-cancel').click();
    } finally {
        await unteach(request, 'BidCos-RF', 'rfd', old);
        await unteach(request, 'BidCos-RF', 'rfd', fresh);
    }
});

test('a delete the system refuses offers the ways out then, with "repeat"; the button keeps its box', async ({
    page,
    request,
}, info) => {
    const address = `RFS000000${run(info.project.name)}`;
    await add(request, 'rfd', 'LAB0000002', address);
    await scenario(request, 'injectFault', {iface: 'rfd', method: 'deleteDevice', fault: 'notReachable'});
    try {
        await openPage(page, `BidCos-RF/${address}`);
        await openDelete(page);
        const confirm = page.getByTestId('delete-confirm');
        const before = await confirm.boundingBox();
        await confirm.click();
        await expect(page.getByTestId('delete-refused')).toContainText('could not be deleted');
        await expect(confirm).toHaveText('Delete again');
        expect((await confirm.boundingBox())?.width).toBe(before?.width);
        await expect(page.getByTestId('delete-retry').locator('input')).toBeChecked();
        await expect(page.getByTestId('delete-defer')).toBeVisible();
        // the fault was for one call: repeating deletes it
        await confirm.click();
        await expect(page).toHaveURL(/#\/devices$/);
        expect(await scenario(request, 'getDevice', 'rfd', address)).toBeFalsy();
    } finally {
        await scenario(request, 'clearFaults');
        await unteach(request, 'BidCos-RF', 'rfd', address);
    }
});
