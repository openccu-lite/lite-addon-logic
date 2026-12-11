import {expect, test, type APIRequestContext, type Page} from '@playwright/test';

import {readFileSync} from 'node:fs';

import {BASE, call, copyOf, expertMode, scenario, unteach} from './devices-system.js';

test.use({baseURL: BASE});

// "Gerät einstellen" against the simulated system: the device and its channels on one page in the
// WebUI's forms (homematic-device-config), a save bar that names the changes and is always there,
// "Verwerfen", "Übernehmen" (and Ctrl+S) writing only what changed, "Wie Kanal 1 einstellen", the
// special editors and the expert view with every parameter (the config-pending notice at the top:
// pending.spec). What a spec writes it puts back.

const BLIND = '#/devices/HmIP-RF/00000000000004';
const block = (page: Page, address: string) =>
    page.locator(`[data-testid="settings-block"][data-address="${address}"]`);
const longPress = (page: Page, address: string) =>
    block(page, address).locator('[data-field="param:LONG_PRESS_TIME"] input[type=number]');

async function master(request: APIRequestContext, address: string): Promise<Record<string, unknown>> {
    return (await call(request, 'HmIP-RF', 'getParamset', address, 'MASTER')) as Record<string, unknown>;
}

async function restore(request: APIRequestContext) {
    for (const a of ['00000000000004:1', '00000000000004:2'])
        await call(request, 'HmIP-RF', 'putParamset', a, 'MASTER', {LONG_PRESS_TIME: {double: 0.4}});
}

test.beforeEach(async ({request}) => restore(request));
test.afterEach(async ({request}) => restore(request));

test("shows the device and its channels in the WebUI's forms, with a save bar that is always there", async ({page}) => {
    await page.goto(BLIND);
    await expect(page.getByTestId('settings')).toHaveAttribute('data-loaded', '');
    await expect(page.getByRole('heading', {name: /^Device( |$)/})).toBeVisible();
    await expect(block(page, '00000000000004:1')).toContainText('Channel 1');
    await expect(longPress(page, '00000000000004:1')).toHaveValue('0.4');
    // no parameter ids in the normal view
    await expect(page.getByTestId('settings')).not.toContainText('LONG_PRESS_TIME');
    await expect(page.getByTestId('expert-badge')).toHaveCount(0);
    // not a group: no way to the groups in the crumbs
    await expect(page.getByTestId('back-groups')).toHaveCount(0);
    // the actuator's week program is Logic's: a summary, no editor (D-21)
    await expect(block(page, '00000000000004:7').getByTestId('week-program')).toBeVisible();
    await expect(page.locator('[data-spec="switch-week-profile"]')).toHaveCount(0);
    const bar = page.getByTestId('save-bar');
    await expect(bar).toHaveAttribute('data-state', 'idle');
    await expect(page.getByTestId('save-summary')).toHaveText('No changes');
    await expect(page.getByTestId('settings-apply')).toBeDisabled();
    await expect(page.getByTestId('settings-discard')).toBeDisabled();
    // the bar keeps its box from one state to the next
    const before = await bar.boundingBox();
    await longPress(page, '00000000000004:1').fill('0.8');
    await longPress(page, '00000000000004:1').press('Tab');
    await expect(bar).toHaveAttribute('data-state', 'changed');
    expect((await bar.boundingBox())?.height).toBe(before?.height);
    await expect(page.getByTestId('save-summary')).toContainText('1 change: Channel 1:');
    await expect(page.getByTestId('save-summary')).toContainText('0.4 s → 0.8 s');
    // Verwerfen: back to what the device has
    await page.getByTestId('settings-discard').click();
    await expect(longPress(page, '00000000000004:1')).toHaveValue('0.4');
    await expect(bar).toHaveAttribute('data-state', 'idle');
});

test('writes only the changed parameter and says it was transmitted', async ({page, request}) => {
    await page.goto(BLIND);
    await expect(longPress(page, '00000000000004:1')).toHaveValue('0.4');
    const before = await master(request, '00000000000004:3');
    await longPress(page, '00000000000004:1').fill('0.8');
    await longPress(page, '00000000000004:1').press('Tab');
    await page.getByTestId('settings-apply').click();
    await expect(page.getByTestId('save-summary')).toHaveText('Transmitted');
    await expect(page.getByTestId('save-bar')).toHaveAttribute('data-state', 'done');
    await expect.poll(async () => (await master(request, '00000000000004:1')).LONG_PRESS_TIME).toBe(0.8);
    // the other paramsets were not touched
    expect(await master(request, '00000000000004:3')).toEqual(before);
    const log = (await scenario(request, 'getWriteLog')) as {address: string; values: Record<string, unknown>}[];
    expect(log.at(-1)).toMatchObject({address: '00000000000004:1', values: {LONG_PRESS_TIME: 0.8}});
    expect(Object.keys(log.at(-1)!.values)).toEqual(['LONG_PRESS_TIME']);
    // a reload shows what the device has now
    await page.reload();
    await expect(longPress(page, '00000000000004:1')).toHaveValue('0.8');
});

test('sets a channel like another one with the same description, and Ctrl+S applies', async ({page, request}) => {
    await page.goto(BLIND);
    await expect(longPress(page, '00000000000004:2')).toHaveValue('0.4');
    // only between identical descriptions: channel 2 like 1, not channel 3
    await expect(block(page, '00000000000004:2').getByTestId('settings-copy')).toHaveText('Set like channel 1');
    await expect(block(page, '00000000000004:3').getByTestId('settings-copy')).toHaveCount(0);
    await expect(block(page, '00000000000004:1').getByTestId('settings-copy')).toHaveCount(0);
    await longPress(page, '00000000000004:1').fill('1.2');
    await longPress(page, '00000000000004:1').press('Tab');
    await block(page, '00000000000004:2').getByTestId('settings-copy').click();
    await expect(longPress(page, '00000000000004:2')).toHaveValue('1.2');
    await expect(page.getByTestId('save-summary')).toContainText('2 changes');
    const bar = page.getByTestId('save-bar');
    const height = (await bar.boundingBox())?.height;
    await page.keyboard.press('Control+s');
    // the two paramsets go out one after another, paced for the radio, and the bar says how far
    await expect(page.getByTestId('save-progress')).toHaveText(/^Transmitting [12] of 2…$/);
    expect((await bar.boundingBox())?.height).toBe(height);
    await expect(page.getByTestId('save-summary')).toHaveText('Transmitted');
    await expect.poll(async () => (await master(request, '00000000000004:2')).LONG_PRESS_TIME).toBe(1.2);
    const log = (await scenario(request, 'getWriteLog')) as {address: string; ts: number}[];
    const [a, b] = log.slice(-2);
    expect([a?.address, b?.address]).toEqual(['00000000000004:1', '00000000000004:2']);
    expect(b!.ts - a!.ts).toBeGreaterThanOrEqual(300);
});

test("the expert view: every parameter with its id, range and default, and the channels' addresses", async ({page}) => {
    await page.goto(BLIND);
    await expect(longPress(page, '00000000000004:1')).toBeVisible();
    await expertMode(page, true);
    try {
        await expect(page.getByTestId('expert-badge').first()).toHaveText('Expert');
        await expect(block(page, '00000000000004:1').getByTestId('settings-tech')).toHaveText(
            '00000000000004:1 · KEY_TRANSCEIVER · hmip-bbl_1_master',
        );
        const row = block(page, '00000000000004:1').locator('[data-param="LONG_PRESS_TIME"]');
        await expect(row).toContainText('LONG_PRESS_TIME');
        await expect(row).toContainText('0.4');
        await expect(block(page, '00000000000004:1')).toContainText('Channel parameters');
        await expect(block(page, '00000000000004:0')).toContainText('Device parameters');
        // the special editors show their parameter ids here
        await expect(block(page, '00000000000004:3').locator('[data-spec="blind-calibration"]')).toContainText(
            'REFERENCE_RUNNING_TIME',
        );
        // the account keeps it: a reload is still in expert mode
        await page.reload();
        await expect(page.getByTestId('expert-badge').first()).toBeVisible();
    } finally {
        await expertMode(page, false);
    }
    await expect(page.getByTestId('expert-badge')).toHaveCount(0);
});

test("an actuator's week program: a summary and the way into the output view, which edits it", async ({
    page,
    request,
}) => {
    const week = (await master(request, '00000000000004:7')) as Record<string, unknown>;
    const used = Object.keys(week).filter((k) => /^\d\d_WP_WEEKDAY$/.test(k) && Number(week[k]) !== 0).length;
    await page.goto(BLIND);
    const summary = block(page, '00000000000004:7').getByTestId('week-program');
    await expect(summary.getByTestId('week-program-count')).toHaveText(
        used === 0 ? 'No switching times' : used === 1 ? '1 switching time' : `${used} switching times`,
    );
    // not even the expert gets the editor or its 750 parameters
    await expertMode(page, true);
    try {
        await expect(block(page, '00000000000004:7').getByTestId('week-program')).toBeVisible();
        await expect(page.locator('[data-spec="switch-week-profile"]')).toHaveCount(0);
        await expect(block(page, '00000000000004:7')).not.toContainText('01_WP_WEEKDAY');
    } finally {
        await expertMode(page, false);
    }
    const link = block(page, '00000000000004:7').getByTestId('week-program-logic');
    await expect(link).toHaveText('Edit the week program');
    await expect(link).toHaveAttribute('href', '#/outputs/HmIP-RF/00000000000004');
    await link.click();
    await expect(page).toHaveURL(/#\/outputs\/HmIP-RF\/00000000000004$/);
});

test("an actuator's week program in German", async ({page}) => {
    await page.addInitScript(() => localStorage.setItem('logic.language', 'de'));
    await page.goto(BLIND);
    const summary = block(page, '00000000000004:7').getByTestId('week-program');
    await expect(summary).toContainText('Wochenprogramm');
    await expect(summary.getByTestId('week-program-logic')).toHaveText('Wochenprogramm bearbeiten');
});

test('the week programme of a thermostat in its own editor', async ({page}) => {
    await page.goto('#/devices/BidCos-RF/LAB0000001');
    await expect(block(page, 'LAB0000001:2').locator('[data-spec="week-profile"]')).toBeVisible();
    await expect(page.getByTestId('settings')).not.toContainText('TEMPERATUR_MONDAY');
});

test("in German: the WebUI's words", async ({page}) => {
    await page.addInitScript(() => localStorage.setItem('logic.language', 'de'));
    await page.goto(BLIND);
    await expect(page.getByTestId('save-summary')).toHaveText('Keine Änderungen');
    await expect(page.getByTestId('settings-apply')).toHaveText('Übernehmen');
    await expect(page.getByTestId('settings-discard')).toHaveText('Verwerfen');
    await expect(block(page, '00000000000004:2').getByTestId('settings-copy')).toHaveText('Wie Kanal 1 einstellen');
    await expect(page.getByRole('heading', {name: /^Gerät( |$)/})).toBeVisible();
});

test('the blind calibration in the normal view, in words', async ({page}) => {
    await page.goto(BLIND);
    const editor = block(page, '00000000000004:3').locator('[data-spec="blind-calibration"]');
    await expect(editor).toBeVisible();
    await expect(editor).not.toContainText('REFERENCE_RUNNING_TIME');
    await expect(page.getByTestId('settings')).not.toContainText('_UNIT');
    // the 1.0.2 firmware has no automatic run (no ENDPOSITION_AUTO_DETECT in MASTER)
    await expect(page.locator('[data-editor="auto-calibration"]')).toHaveCount(0);
});

// a blind actuator on 1.6.2, whose MASTER has ENDPOSITION_AUTO_DETECT: a copy of the seeded one
const NEW_BLIND = '00000000000041';

test('the automatic calibration run: start, the device reports, the measured times are read', async ({
    page,
    request,
}) => {
    const d = await copyOf(request, 'hmip', '00000000000004', NEW_BLIND);
    d[0] = {...d[0], FIRMWARE: '1.6.2', VERSION: 3};
    await scenario(request, 'addDevice', 'hmip', ...d);
    try {
        await page.goto(`#/devices/HmIP-RF/${NEW_BLIND}`);
        const run = block(page, `${NEW_BLIND}:3`).locator('[data-editor="auto-calibration"]');
        await expect(run).toHaveAttribute('data-state', 'idle');
        // in words: no datapoint id outside expert mode
        await expect(run).not.toContainText('SELF_CALIBRATION');
        const button = run.getByRole('button');
        const box = await button.boundingBox();
        await button.click();
        const dialog = page.getByTestId('hdc-auto-calibration-dialog');
        await expect(dialog).toContainText('Channel 3');
        await expect(dialog).not.toContainText(NEW_BLIND);
        await dialog.getByRole('button', {name: 'Start calibration'}).click();
        await expect(run).toHaveAttribute('data-state', 'running');
        await expect(button).toHaveText('Stop calibration');
        // Start and Stop share the box
        expect((await button.boundingBox())?.width).toBe(box?.width);
        // the process keeps the enum's index: START is 1
        await expect
            .poll(async () => await call(request, 'HmIP-RF', 'getValue', `${NEW_BLIND}:3`, 'SELF_CALIBRATION'))
            .toBe(1);
        // the device measured new times and reports the end of the run
        await call(request, 'HmIP-RF', 'putParamset', `${NEW_BLIND}:3`, 'MASTER', {
            REFERENCE_RUNNING_TIME_BOTTOM_TOP_VALUE: 77,
        });
        await scenario(request, 'setValue', 'hmip', `${NEW_BLIND}:3`, 'SELF_CALIBRATION_RESULT', true);
        await expect(run).toHaveAttribute('data-state', 'success', {timeout: 20_000});
        await expect(run.getByRole('status')).toHaveText(
            'Calibration finished. The measured running times were read from the device.',
        );
        // the page shows them without a change of its own
        await expect(page.getByTestId('save-bar')).toHaveAttribute('data-state', 'idle');
    } finally {
        await unteach(request, 'HmIP-RF', 'hmip', NEW_BLIND);
    }
});

test('the automatic calibration waits for the flag to be written, and can be stopped', async ({page, request}) => {
    const d = await copyOf(request, 'hmip', '00000000000004', NEW_BLIND);
    d[0] = {...d[0], FIRMWARE: '1.6.2', VERSION: 3};
    await scenario(request, 'addDevice', 'hmip', ...d);
    try {
        await call(request, 'HmIP-RF', 'putParamset', `${NEW_BLIND}:3`, 'MASTER', {ENDPOSITION_AUTO_DETECT: false});
        await page.goto(`#/devices/HmIP-RF/${NEW_BLIND}`);
        const ch = block(page, `${NEW_BLIND}:3`);
        await expect(ch.locator('[data-spec="blind-calibration"]')).toBeVisible();
        await expect(ch.locator('[data-editor="auto-calibration"]')).toHaveCount(0);
        // ticking the flag shows the run, which waits for the write
        await ch
            .locator(
                '[data-param="ENDPOSITION_AUTO_DETECT"] input[type=checkbox], [data-field="param:ENDPOSITION_AUTO_DETECT"] input[type=checkbox]',
            )
            .first()
            .check();
        const run = ch.locator('[data-editor="auto-calibration"]');
        await expect(run.getByRole('button')).toBeDisabled();
        await expect(run.getByRole('status')).toContainText('Write the change first');
        await page.getByTestId('settings-apply').click();
        await expect(page.getByTestId('save-summary')).toHaveText('Transmitted');
        await expect(run.getByRole('button')).toBeEnabled();
        await run.getByRole('button').click();
        await page.getByTestId('hdc-auto-calibration-dialog').getByRole('button', {name: 'Start calibration'}).click();
        await expect(run).toHaveAttribute('data-state', 'running');
        await run.getByRole('button', {name: 'Stop calibration'}).click();
        await expect(run).toHaveAttribute('data-state', 'stopped');
        await expect(run.getByRole('status')).toHaveText('Calibration stopped.');
        await expect
            .poll(async () => await call(request, 'HmIP-RF', 'getValue', `${NEW_BLIND}:3`, 'SELF_CALIBRATION'))
            .toBe(0);
    } finally {
        await unteach(request, 'HmIP-RF', 'hmip', NEW_BLIND);
    }
});

// a wall thermostat (HmIP-WTH 1.0.14, from the simulator's own device file): its form offers the
// display's BOOL parameters as choices, whose values are false and true
const WTH = '000313C990686F';

test('a BOOL the form offers as a choice is written as a real boolean', async ({page, request}) => {
    const file = JSON.parse(readFileSync('node_modules/hm-simulator/data/devices-hmip.json', 'utf8')) as {
        devices: {ADDRESS: string}[];
    };
    const d = file.devices.filter((x) => x.ADDRESS === WTH || x.ADDRESS.startsWith(`${WTH}:`));
    await scenario(request, 'addDevice', 'hmip', ...d);
    try {
        await call(request, 'HmIP-RF', 'putParamset', `${WTH}:1`, 'MASTER', {SHOW_HUMIDITY: false});
        await page.goto(`#/devices/HmIP-RF/${WTH}`);
        const select = block(page, `${WTH}:1`).locator('[data-field="param:SHOW_HUMIDITY"] select');
        await expect(select.locator('option')).toHaveText(['Temperature', 'Temperature and humidity']);
        await select.selectOption({label: 'Temperature and humidity'});
        await expect(page.getByTestId('save-summary')).toContainText('1 change');
        await page.getByTestId('settings-apply').click();
        await expect(page.getByTestId('save-summary')).toHaveText('Transmitted');
        await expect
            .poll(
                async () =>
                    ((await call(request, 'HmIP-RF', 'getParamset', `${WTH}:1`, 'MASTER')) as Record<string, unknown>)
                        .SHOW_HUMIDITY,
            )
            .toBe(true);
        const log = (await scenario(request, 'getWriteLog')) as {address: string; values: Record<string, unknown>}[];
        expect(log.at(-1)).toEqual(expect.objectContaining({address: `${WTH}:1`, values: {SHOW_HUMIDITY: true}}));
        // and back
        await select.selectOption({label: 'Temperature'});
        await page.getByTestId('settings-apply').click();
        await expect
            .poll(
                async () =>
                    ((await call(request, 'HmIP-RF', 'getParamset', `${WTH}:1`, 'MASTER')) as Record<string, unknown>)
                        .SHOW_HUMIDITY,
            )
            .toBe(false);
    } finally {
        await unteach(request, 'HmIP-RF', 'hmip', WTH);
    }
});
