import {expect, test, type Page} from '@playwright/test';
import {place} from './nav';

// The direct links as they are read: the table with its grouping, search, filters and notes, a link opened, the
// output view ("what drives this output?"), the device page's way in (#/links?device=…) and the
// line on a program's page. On the daemon whose fake system has hm-simulator behind it (its lab
// devices and links), with the programs of e2e/links-seed: one switches A of the switch
// actuator's first output (the ⚠ on its links), one switches C (a feeder of the output view).

const BASE = 'http://127.0.0.1:18306/addons/logic/';
test.use({baseURL: BASE});

const row = (page: Page, sender: string, receiver: string) => page.locator('.hmm-tr', {has: page.locator(`[data-testid=\"link-open\"][data-link=\"HmIP-RF/${sender}/${receiver}\"]`)});

test('the tab lists the links as a table, one row each', async ({page}) => {
    await page.goto('./#/links');
    await expect(place(page, 'Direct links')).toHaveAttribute('aria-current', 'page');
    const list = page.getByTestId('links-list');
    await expect(list).toBeVisible();
    // the device's own key links are not in the list until asked for
    await expect(row(page, '00000000000006:1', '00000000000006:3')).toHaveCount(0);
    const r = row(page, '00000000000010:1', '00000000000014:2');
    await expect(r.getByTestId('link-open')).toContainText('Wandtaster Flur links');
    await expect(r.getByTestId('link-summary')).toContainText('Switch - on / off');
    // not grouped: by sender, then receiver
    await expect(page.getByTestId('link-open').first()).toContainText('Wandtaster Büro links');
    await expect(page.getByTestId('links-group-title')).toHaveCount(0);
    if (!test.info().project.name.startsWith('phone')) {
        // the column headings
        for (const h of ['Sender', 'Receiver', 'What happens', 'Ch.', 'Notes']) await expect(list.getByRole('columnheader', {name: h, exact: true})).toBeVisible();
        await expect(r.getByTestId('link-receiver-name')).toHaveText('Licht Flur');
    }
    // a click anywhere on the row opens the link
    await r.getByTestId('link-summary').click();
    await expect(page).toHaveURL(/#\/links\/HmIP-RF\/00000000000010:1\/00000000000014:2$/);
});

test('the notes: a program on the same channel, a device that waits, the letter of a virtual channel', async ({page}) => {
    await page.goto('./#/links');
    const flur = row(page, '00000000000010:1', '00000000000014:2');
    await expect(flur.getByTestId('marks')).toHaveAttribute('title', /also: 1 program: Also switched by: Flur nachts aus/);
    await expect(flur.getByTestId('flag-program')).toHaveText('also: 1 program');
    const office = row(page, '00000000000009:1', '00000000000004:4');
    await expect(office.getByTestId('marks')).toHaveAttribute('title', /waiting for device/);
    // A of an output that combines three channels is shown with its letter, in its own column
    await expect(flur.getByTestId('link-letter')).toHaveText('A');
    await expect(flur.getByTestId('link-letter')).toHaveAttribute('title', /Virtual channel A of the output: normal/);
    // the notes keep their box: a row with one note is as tall as one without
    const h1 = (await flur.boundingBox())!.height;
    const h2 = (await row(page, '00000000000011:1', '00000000000006:3').boundingBox())!.height;
    expect(Math.abs(h1 - h2)).toBeLessThan(2);
    // the legend says what they mean
    await page.getByTestId('links-legend').locator('summary').click();
    await expect(page.getByTestId('links-legend')).toContainText('A Logic program switches the same channel');
    // "also: 1 program" leads to the program
    await flur.getByTestId('flag-program').click();
    await expect(page).toHaveURL(/#\/programs\/flur-nachts$/);
});

test('search, grouping by receiver and by room are in the address', async ({page}) => {
    const phone = test.info().project.name.startsWith('phone');
    await page.goto('./#/links');
    await page.getByTestId('links-search').fill('büro');
    await expect(page).toHaveURL(/#\/links\?q=b%C3%BCro$/);
    await expect(page.getByTestId('link-open')).toHaveCount(2);
    await page.getByTestId('links-search').fill('');
    await page.getByTestId('links-group').selectOption('receiver');
    await expect(page).toHaveURL(/#\/links\?group=receiver$/);
    if (phone) {
        // a card has no sub-rows: the groups' links one after the other, by receiver
        await expect(page.getByTestId('links-group-title')).toHaveCount(0);
        await expect(page.getByTestId('link-open').first()).toContainText('Deckenlicht Wohnzimmer');
    } else {
        await expect(page.getByTestId('links-group-title')).toHaveText(['Deckenlicht Wohnzimmer', 'Jalousie Büro', 'Licht Flur']);
        await expect(page.getByTestId('link-open')).toHaveCount(6);
        // a group folds
        await page.getByTestId('links-group-row').first().getByRole('button', {name: 'Collapse row'}).click();
        await expect(page.getByTestId('link-open')).toHaveCount(4);
        // the output of a group's receiver
        await page.getByTestId('links-group-row').last().getByTestId('links-group-output').click();
        await expect(page).toHaveURL(/#\/outputs\/HmIP-RF\/00000000000014:1$/);
        await page.goBack();
    }
    await page.getByTestId('links-group').selectOption('room');
    if (!phone) await expect(page.getByTestId('links-group-title')).toHaveText(['Hallway', 'Living room', 'Office']);
    await page.reload();
    await expect(page.getByTestId('links-group')).toHaveValue('room');
});

test('the columns filter and sort', async ({page}) => {
    test.skip(test.info().project.name.startsWith('phone'), 'a phone shows cards: no column filters');
    await page.goto('./#/links');
    const table = page.getByTestId('links-table');
    await page.getByTestId('links-table-filter-toggle').click();
    const receiver = table.locator('[data-filter-key="receiver"]');
    await receiver.fill('Licht Flur');
    await expect(page.getByTestId('link-open')).toHaveCount(2);
    await expect(table.getByTestId('links-table-count')).toContainText('2 of 6 links');
    await receiver.fill('');
    await expect(page.getByTestId('link-open')).toHaveCount(6);
    await table.getByRole('columnheader', {name: 'Receiver', exact: true}).click();
    await expect(page.getByTestId('link-open').first()).toContainText('Wandtaster Wohnzimmer');
});

test('a link opens with its profile, and leads to its output', async ({page}) => {
    await page.goto('./#/links');
    await row(page, '00000000000010:1', '00000000000014:2').getByTestId('link-open').click();
    await expect(page).toHaveURL(/#\/links\/HmIP-RF\/00000000000010:1\/00000000000014:2$/);
    await expect(page.getByTestId('link-title')).toHaveText('Wandtaster Flur links → Licht Flur');
    await expect(page.getByTestId('link-form')).toBeVisible();
    await expect(page.getByRole('radio', {name: /^Switch - on \/ off/})).toHaveAttribute('aria-checked', 'true');
    await expect(page.getByTestId('link-programs')).toContainText('Flur nachts aus');
    // (every value of the receiver is the expert view's, not a list beside the form)
    await expect(page.getByTestId('link-values')).toHaveCount(0);
    await expect(page.getByTestId('link-expert')).toHaveCount(0);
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
    await expect(page.getByTestId('link-open')).toHaveCount(3);
    await expect(row(page, '00000000000006:1', '00000000000006:3')).toBeVisible();
    await page.getByTestId('links-device-clear').click();
    await expect(page).toHaveURL(/#\/links$/);
    await expect(page.getByTestId('link-open')).toHaveCount(6);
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
    await expect(page.getByTestId('link-open')).toHaveCount(6);
    const sys = 'http://127.0.0.1:18086/';
    // a link made elsewhere (the device page, a CCU): the interface says so with updateDevice
    const add = await request.post(sys + 'dev/sim/HmIP-RF/addLink', {data: ['00000000000013:1', '00000000000014:6', '', '']});
    expect(add.ok()).toBeTruthy();
    await page.getByTestId('links-reload').click();
    await expect(page.getByTestId('link-open')).toHaveCount(7);
    const del = await request.post(sys + 'dev/sim/HmIP-RF/removeLink', {data: ['00000000000013:1', '00000000000014:6']});
    expect(del.ok()).toBeTruthy();
    await page.getByTestId('links-reload').click();
    await expect(page.getByTestId('link-open')).toHaveCount(6);
});
