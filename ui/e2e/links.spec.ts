import {expect, test, type Page} from '@playwright/test';

// The direct links (read-only): the list with its grouping, search and marks, a link opened, the
// output view ("what drives this output?"), the device page's way in (#/links?device=…) and the
// line on a program's page. On the daemon whose fake system has hm-simulator behind it (its lab
// devices and links), with the programs of e2e/links-seed: one switches A of the switch
// actuator's first output (the ⚠ on its links), one switches C (a feeder of the output view).

const BASE = 'http://127.0.0.1:18306/addons/logic/';
test.use({baseURL: BASE});

const row = (page: Page, sender: string, receiver: string) => page.locator(`[data-testid="link-row"][data-link="HmIP-RF/${sender}/${receiver}"]`);

test('the tab lists the links, one sentence each, grouped by sender', async ({page}) => {
    await page.goto('./#/links');
    await expect(page.getByRole('tab', {name: 'Direct links', exact: true})).toHaveAttribute('aria-selected', 'true');
    const list = page.getByTestId('links-list');
    await expect(list).toBeVisible();
    // the device's own key links are not in the list until asked for
    await expect(row(page, '00000000000006:1', '00000000000006:3')).toHaveCount(0);
    const r = row(page, '00000000000010:1', '00000000000014:2');
    await expect(r.getByTestId('link-open')).toHaveText('→ Licht Flur');
    await expect(r.getByTestId('link-summary')).toContainText('Switch - on / off');
    await expect(page.getByTestId('links-group-title').first()).toHaveText('Wandtaster Büro links');
    await page.getByTestId('links-internal').check();
    await expect(page).toHaveURL(/#\/links\?internal=1$/);
    await expect(row(page, '00000000000006:1', '00000000000006:3')).toBeVisible();
    await expect(row(page, '00000000000006:1', '00000000000006:3').getByTestId('marks')).toHaveAttribute('title', /^internal: /m);
});

test('the marks: a program on the same channel, a device that waits, the letter of a virtual channel', async ({page}) => {
    await page.goto('./#/links');
    const flur = row(page, '00000000000010:1', '00000000000014:2');
    await expect(flur.getByTestId('marks')).toHaveAttribute('title', /⚠ Program: Also switched by: Flur nachts aus/);
    await expect(flur.getByTestId('flag-program')).toBeVisible();
    const office = row(page, '00000000000009:1', '00000000000004:4');
    await expect(office.getByTestId('marks')).toHaveAttribute('title', /waits for device/);
    // A of an output that combines three channels is shown with its letter
    await expect(flur.getByTestId('marks')).toHaveAttribute('title', /^A: Virtual channel A of the output$/m);
    // the marks keep their box: a row with one mark is as tall as one with three
    const h1 = (await flur.boundingBox())!.height;
    const h2 = (await row(page, '00000000000011:1', '00000000000006:3').boundingBox())!.height;
    expect(Math.abs(h1 - h2)).toBeLessThan(2);
});

test('search, grouping by receiver and by room are in the address', async ({page}) => {
    await page.goto('./#/links');
    await page.getByTestId('links-search').fill('büro');
    await expect(page).toHaveURL(/#\/links\?q=b%C3%BCro$/);
    await expect(page.getByTestId('link-row')).toHaveCount(2);
    await page.getByTestId('links-search').fill('');
    await page.getByTestId('links-group').selectOption('receiver');
    await expect(page).toHaveURL(/#\/links\?group=receiver$/);
    await expect(page.getByTestId('links-group-title')).toHaveText(['Deckenlicht Wohnzimmer', 'Jalousie Büro', 'Licht Flur']);
    await page.getByTestId('links-group').selectOption('room');
    await expect(page.getByTestId('links-group-title')).toHaveText(['Hallway', 'Living room', 'Office']);
    await page.reload();
    await expect(page.getByTestId('links-group')).toHaveValue('room');
});

test('a link opens read-only with its profile, and leads to its output', async ({page}) => {
    await page.goto('./#/links');
    await row(page, '00000000000010:1', '00000000000014:2').getByTestId('link-open').click();
    await expect(page).toHaveURL(/#\/links\/HmIP-RF\/00000000000010:1\/00000000000014:2$/);
    await expect(page.getByTestId('link-title')).toHaveText('Wandtaster Flur links → Licht Flur');
    await expect(page.getByTestId('link-form')).toBeVisible();
    await expect(page.getByTestId('link-form').locator('input, select, button').first()).toBeDisabled();
    await expect(page.getByTestId('link-programs')).toContainText('Flur nachts aus');
    await page.getByTestId('link-values').locator('summary').click();
    await expect(page.getByTestId('link-values')).toContainText('SHORT_PROFILE_ACTION_TYPE');
    await page.getByTestId('link-detail-output').click();
    await expect(page).toHaveURL(/#\/outputs\/HmIP-RF\/00000000000014:1$/);
    await expect(page.getByTestId('output-view')).toBeVisible();
    await page.goBack();
    await expect(page.getByTestId('link-detail')).toBeVisible();
    await page.getByTestId('link-back').click();
    await expect(page.getByTestId('links-list')).toBeVisible();
});

test('the output view: levels, rules in words, feeders, the result and the power-up action', async ({page}) => {
    await page.goto('./#/outputs/HmIP-RF/00000000000014:1');
    await expect(page.getByTestId('output-title')).toContainText('Licht Flur');
    await expect(page.getByTestId('output-result')).toContainText('Output: off');
    const ch = (l: string) => page.locator(`[data-testid="output-channel"][data-letter="${l}"]`);
    await expect(ch('A').getByTestId('output-rule')).toContainText('OR');
    await expect(ch('A').getByTestId('output-feeders')).toContainText('Wandtaster Flur links (Switch - on / off)');
    await expect(ch('A').getByTestId('output-feeders')).toContainText('Program „Flur nachts aus“');
    await expect(ch('B').getByTestId('output-rule')).toContainText('AND');
    await expect(ch('B').getByTestId('output-feeders')).toContainText('Week program: Mon–Fri 06:30: on');
    await expect(ch('B').getByTestId('output-role')).toHaveText('Cap');
    await expect(ch('C').getByTestId('output-role')).toHaveText('Program override');
    await expect(page.getByTestId('output-formula')).toContainText('((0 OR A) AND B) OR C = off');
    await expect(page.getByTestId('output-powerup')).toContainText('A off, B off, C off');
    // a feeder leads on: the program
    await ch('C').getByRole('button', {name: /Flur tagsüber sperren/}).click();
    await expect(page).toHaveURL(/#\/programs\/flur-sperre$/);
});

test('the device page jumps in with #/links?device=…: only that device\'s links, its own ones too', async ({page}) => {
    await page.goto('./#/links?device=HmIP-RF/00000000000006');
    await expect(page.getByTestId('links-device')).toContainText('Links of Dimmer Wohnzimmer');
    await expect(page.getByTestId('link-row')).toHaveCount(3);
    await expect(row(page, '00000000000006:1', '00000000000006:3')).toBeVisible();
    await page.getByTestId('links-device-clear').click();
    await expect(page).toHaveURL(/#\/links$/);
    await expect(page.getByTestId('link-row')).toHaveCount(6);
});

test('a program that switches a linked channel says so under its activity', async ({page}) => {
    await page.goto('./#/programs/flur-nachts');
    const line = page.getByTestId('action-links');
    await expect(line).toContainText('Also controlled by a direct link: Wandtaster Flur links → Licht Flur, Wandtaster Flur rechts → Licht Flur');
    await line.getByRole('button', {name: 'Wandtaster Flur rechts → Licht Flur'}).click();
    await expect(page).toHaveURL(/#\/links\/HmIP-RF\/00000000000010:2\/00000000000014:2$/);
});

test('reload reads the links again: one added on the device appears', async ({page, request}) => {
    await page.goto('./#/links');
    await expect(page.getByTestId('link-row')).toHaveCount(6);
    const sys = 'http://127.0.0.1:18086/';
    // a link made elsewhere (the device page, a CCU): the interface says so with updateDevice
    const add = await request.post(sys + 'dev/sim/HmIP-RF/addLink', {data: ['00000000000013:1', '00000000000014:6', '', '']});
    expect(add.ok()).toBeTruthy();
    await page.getByTestId('links-reload').click();
    await expect(page.getByTestId('link-row')).toHaveCount(7);
    const del = await request.post(sys + 'dev/sim/HmIP-RF/removeLink', {data: ['00000000000013:1', '00000000000014:6']});
    expect(del.ok()).toBeTruthy();
    await page.getByTestId('links-reload').click();
    await expect(page.getByTestId('link-row')).toHaveCount(6);
});
