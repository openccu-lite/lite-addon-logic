import {expect, test, type APIRequestContext, type Page} from '@playwright/test';

// Several senders with several receivers (task 97): every sender with every receiver, one plan
// per pair - its own check, result line and rollback - as homematic-manager makes them. On the
// daemon of e2e/links.spec.ts with hm-simulator's device logic: a press of a linked key switches
// its receiver. A pair that fails leaves the others, a sender asleep makes its pairs wait, and a
// whole set is removed and made again. Each test leaves the simulator's links as it found them.

const BASE = 'http://127.0.0.1:18306/addons/logic/';
const SYS = 'http://127.0.0.1:18086/';
const API = BASE + 'api/v1/';
const HDR = {'X-CCU-Addon-Request': '1'};
test.use({baseURL: BASE});

const LEFT = '00000000000010:1'; // Wandtaster Flur links
const RIGHT = '00000000000010:2'; // Wandtaster Flur rechts
const STAIRS = '00000000000014:6'; // Licht Treppe, A of the DRS8's second output
const THIRD = '00000000000014:10'; // A of its third output
const SENDERS = [LEFT, RIGHT];
const RECEIVERS = [STAIRS, THIRD];

const row = (page: Page, sender: string, receiver: string) => page.locator('.hmm-tr', {has: page.locator(`[data-testid=\"link-open\"][data-link=\"HmIP-RF/${sender}/${receiver}\"]`)});
const pair = (page: Page, sender: string, receiver: string) => page.locator(`[data-testid="link-result"][data-pair="${sender}>${receiver}"]`);

async function unlinkAll(request: APIRequestContext) {
    for (const s of SENDERS) for (const r of RECEIVERS) await request.delete(`${API}links/HmIP-RF/${s}/${r}`, {headers: HDR});
}
async function sim(request: APIRequestContext, method: string, params: unknown[]) {
    const r = await request.post(SYS + 'dev/sim/HmIP-RF/' + method, {data: params});
    expect(r.ok(), `${method} ${JSON.stringify(params)}: ${await r.text()}`).toBeTruthy();
    return ((await r.json()) as {result: unknown}).result;
}

/** The key is pressed on the device (the simulator's scenario API): its links run. */
async function press(request: APIRequestContext, key: string) {
    const r = await request.post(SYS + 'dev/scenario/setValue', {data: ['hmip', key, 'PRESS_SHORT', true, {internal: true}]});
    expect(r.ok(), await r.text()).toBeTruthy();
}

test.beforeEach(async ({request}) => {
    await request.post(SYS + 'dev/scenario/clearFaults', {data: []});
    await unlinkAll(request);
});
test.afterEach(async ({request}) => {
    await request.post(SYS + 'dev/scenario/clearFaults', {data: []});
    await request.post(SYS + 'dev/late', {data: {iface: 'HmIP-RF', method: 'addLink', times: 0}});
    await unlinkAll(request);
});

/** Two senders ticked, two receivers ticked, the profile Switch - on / off. */
async function choose(page: Page) {
    await page.goto('./#/links/new');
    await page.getByTestId('link-new-sender-search').fill('Wandtaster Flur');
    await page.locator(`[data-testid="link-new-sender-check"][data-address="HmIP-RF/${LEFT}"]`).check();
    // a sender of another kind cannot join; one of the same kind can
    await expect(page.locator('[data-testid="link-new-sender-check"][data-address="HmIP-RF/00000000000013:1"]')).toHaveCount(0);
    await page.locator(`[data-testid="link-new-sender-check"][data-address="HmIP-RF/${RIGHT}"]`).check();
    await expect(page.getByTestId('link-new-sender')).toContainText('Wandtaster Flur links, Wandtaster Flur rechts');
    for (const r of RECEIVERS) await page.locator(`[data-testid="link-new-receiver"][data-address="${r}"]`).check();
    await expect(page.getByTestId('link-form')).toBeVisible();
    await page.getByRole('radio', {name: /^Switch - on \/ off/}).click();
    await expect(page.getByTestId('link-new-apply')).toHaveText('Apply (4 links)');
}

test('a sender of another kind is not offered beside the first', async ({page}) => {
    await page.goto('./#/links/new');
    await page.getByTestId('link-new-sender-search').fill('0000000000001');
    await page.locator(`[data-testid="link-new-sender-check"][data-address="HmIP-RF/${LEFT}"]`).check();
    await expect(page.locator('[data-testid="link-new-sender-check"][data-address="HmIP-RF/00000000000013:1"]')).toBeDisabled();
    await expect(page.locator(`[data-testid="link-new-sender-check"][data-address="HmIP-RF/${RIGHT}"]`)).toBeEnabled();
    // the route keeps the choice
    await page.locator(`[data-testid="link-new-sender-check"][data-address="HmIP-RF/${RIGHT}"]`).check();
    await expect(page).toHaveURL(/sender=HmIP-RF%2F00000000000010%3A1&sender=HmIP-RF%2F00000000000010%3A2/);
    await page.reload();
    await expect(page.getByTestId('link-new-sender')).toContainText('Wandtaster Flur links, Wandtaster Flur rechts');
    // a name chooses that sender alone
    await page.getByTestId('link-new-sender-search').fill('Flur rechts');
    await page.locator(`[data-testid="link-new-sender-option"][data-address="HmIP-RF/${RIGHT}"]`).click();
    await expect(page.getByTestId('link-new-sender')).toHaveText(/^Wandtaster Flur rechts/);
    await expect(page.getByTestId('link-new-sender-more')).toBeVisible();
});

test('two senders with two receivers: four links, one result line each, and the keys switch', async ({page, request}) => {
    await choose(page);
    await page.getByTestId('link-new-apply').click();
    await expect(page.getByTestId('link-results')).toHaveAttribute('data-status', 'done');
    await expect(page.getByTestId('link-results')).toContainText('4 of 4 links set up, 0 wait for a device, 0 failed');
    await expect(page.locator('[data-testid="link-result"][data-status="done"]')).toHaveCount(4);
    await expect(pair(page, RIGHT, THIRD)).toContainText('Wandtaster Flur rechts → ');
    // the devices act on them: a press of either key toggles both outputs' A channels
    const state = async (r: string) => sim(request, 'getValue', [r, 'STATE']);
    const before = [await state(STAIRS), await state(THIRD)];
    await press(request, LEFT);
    await expect.poll(async () => [await state(STAIRS), await state(THIRD)]).toEqual(before.map((v) => !v));
    await press(request, RIGHT);
    await expect.poll(async () => [await state(STAIRS), await state(THIRD)]).toEqual(before);
    await page.getByTestId('link-new-done').click();
    for (const s of SENDERS) for (const r of RECEIVERS) await expect(row(page, s, r)).toBeVisible();
    await expect(row(page, RIGHT, THIRD).getByTestId('link-summary')).toContainText('Switch - on / off');
});

test('one pair the interface refuses: that pair is undone, the other three stay', async ({page, request}) => {
    await choose(page);
    // the first putParamset (the first pair's values) is refused
    await request.post(SYS + 'dev/scenario/injectFault', {data: [{method: 'putParamset', fault: 'invalidValue', times: 1, iface: 'hmip'}]});
    await page.getByTestId('link-new-apply').click();
    await expect(page.getByTestId('link-results')).toHaveAttribute('data-status', 'failed');
    await expect(page.getByTestId('link-results')).toContainText('3 of 4 links set up, 0 wait for a device, 1 failed');
    await expect(pair(page, LEFT, STAIRS)).toHaveAttribute('data-status', 'failed');
    for (const [s, r] of [[LEFT, THIRD], [RIGHT, STAIRS], [RIGHT, THIRD]] as const) await expect(pair(page, s, r)).toHaveAttribute('data-status', 'done');
    await page.getByTestId('link-new-done').click();
    await expect(row(page, LEFT, STAIRS)).toHaveCount(0);
    await expect(row(page, RIGHT, THIRD)).toBeVisible();
});

test('a sender asleep: its pair waits, the others are set up', async ({page, request}) => {
    await choose(page);
    // the interface carries out the first addLink and answers it with a timeout, as for a device that sleeps
    await request.post(SYS + 'dev/late', {data: {iface: 'HmIP-RF', method: 'addLink', times: 1}});
    await page.getByTestId('link-new-apply').click();
    await expect(page.getByTestId('link-result')).toHaveCount(4);
    await expect(pair(page, LEFT, STAIRS)).toHaveAttribute('data-status', /pending|done/);
    for (const [s, r] of [[LEFT, THIRD], [RIGHT, STAIRS], [RIGHT, THIRD]] as const) await expect(pair(page, s, r)).toHaveAttribute('data-status', 'done');
    await page.getByTestId('link-new-done').click();
    await page.getByTestId('links-reload').click();
    await expect(row(page, LEFT, STAIRS).getByTestId('link-summary')).toContainText('Switch - on / off', {timeout: 20_000});
});

test('the whole set removed again, and made again with Undo', async ({page}) => {
    await choose(page);
    await page.getByTestId('link-new-apply').click();
    await expect(page.getByTestId('link-results')).toHaveAttribute('data-status', 'done');
    await page.getByTestId('link-new-remove-set').click();
    await expect(page.getByTestId('link-new-set-message')).toHaveText('4 links removed.');
    const list = async () => (await (await page.request.get(API + 'links')).json()) as {links: {sender: {address: string}; receiver: {address: string}}[]};
    const ours = async () => (await list()).links.filter((l) => SENDERS.includes(l.sender.address) && RECEIVERS.includes(l.receiver.address)).length;
    expect(await ours()).toBe(0);
    await page.getByTestId('link-new-undo-set').click();
    await expect(page.getByTestId('link-new-set-message')).toHaveText('4 links are there again.');
    expect(await ours()).toBe(4);
    // after the undo the set can be removed once more, and that undone again
    await expect(page.getByTestId('link-new-undo-set')).toHaveCount(0);
    await page.getByTestId('link-new-remove-set').click();
    await expect(page.getByTestId('link-new-set-message')).toHaveText('4 links removed.');
    expect(await ours()).toBe(0);
    await expect(page.getByTestId('link-new-remove-set')).toHaveCount(0);
    await page.getByTestId('link-new-undo-set').click();
    await expect(page.getByTestId('link-new-set-message')).toHaveText('4 links are there again.');
    expect(await ours()).toBe(4);
    await expect(page.getByTestId('link-new-remove-set')).toBeVisible();
    await page.getByTestId('link-new-done').click();
    await expect(row(page, LEFT, THIRD).getByTestId('link-summary')).toContainText('Switch - on / off');
    // the journal has it all: four made, removed, made again, removed, made again
    await page.getByTestId('links-journal-open').click();
    await expect.poll(() => page.getByTestId('journal-entry').evaluateAll((es) => es.slice(0, 20).map((e) => e.getAttribute('data-action')).join(','))).toBe(
        'create,create,create,create,delete,delete,delete,delete,create,create,create,create,delete,delete,delete,delete,create,create,create,create',
    );
});
