import {expect, test, type APIRequestContext, type Page} from '@playwright/test';

// The link editor: a link made to one and to two receivers, a profile changed, a link tested,
// deleted and made again with Undo, a device that is asleep (the rest waits for it), a step the
// interface refuses (everything undone), the journal of it all, and the expert view switched in
// the settings. On the daemon with hm-simulator behind it (e2e/links.spec.ts); every test leaves
// the simulator's links as it found them, the other specs count them.

const BASE = 'http://127.0.0.1:18306/addons/logic/';
const SYS = 'http://127.0.0.1:18086/';
const API = BASE + 'api/v1/';
test.use({baseURL: BASE});

const SENDER = '00000000000010:2'; // Wandtaster Flur rechts
const STAIRS = '00000000000014:6'; // Licht Treppe, A of the actuator's second output
const THIRD = '00000000000014:10'; // A of its third output
const HDR = {'X-CCU-Addon-Request': '1'};

const row = (page: Page, sender: string, receiver: string) => page.locator('.hmm-tr', {has: page.locator(`[data-testid=\"link-open\"][data-link=\"HmIP-RF/${sender}/${receiver}\"]`)});

async function unlink(request: APIRequestContext, ...receivers: string[]) {
    for (const r of receivers) await request.delete(`${API}links/HmIP-RF/${SENDER}/${r}`, {headers: HDR});
}

test.beforeEach(async ({request}) => {
    await request.put(API + 'preferences', {data: {}, headers: HDR});
    await request.post(SYS + 'dev/scenario/clearFaults', {data: []});
});
test.afterEach(async ({request}) => {
    await request.post(SYS + 'dev/scenario/clearFaults', {data: []});
    await request.post(SYS + 'dev/late', {data: {iface: 'HmIP-RF', method: 'addLink', times: 0}});
    await unlink(request, STAIRS, THIRD);
    await request.put(API + 'preferences', {data: {}, headers: HDR});
});

async function newLink(page: Page, receivers: string[]) {
    await page.goto('./#/links');
    await page.getByTestId('links-new').click();
    await expect(page).toHaveURL(/#\/links\/new$/);
    await page.getByTestId('link-new-sender-search').fill('Flur rechts');
    await page.locator(`[data-testid="link-new-sender-option"][data-address="HmIP-RF/${SENDER}"]`).click();
    await expect(page.getByTestId('link-new-sender')).toContainText('Wandtaster Flur rechts');
    for (const r of receivers) await page.locator(`[data-testid="link-new-receiver"][data-address="${r}"]`).check();
    await expect(page.getByTestId('link-form')).toBeVisible();
}

test('a new link: a sender, a receiver, a profile - made, and in the journal', async ({page}) => {
    await newLink(page, [STAIRS]);
    await expect(page.getByTestId('link-new-name')).toHaveAttribute('placeholder', 'Wandtaster Flur rechts with Licht Treppe');
    await page.getByRole('radio', {name: /^Switch - on \/ off/}).click();
    await expect(page.getByRole('radio', {name: /^Switch - on \/ off/})).toHaveAttribute('aria-checked', 'true');
    await page.getByTestId('link-new-description').fill('Treppe');
    await page.getByTestId('link-new-apply').click();
    await expect(page.getByTestId('link-results')).toHaveAttribute('data-status', 'done');
    await expect(page.getByTestId('link-results')).toContainText('Done.');
    await page.getByTestId('link-new-open').click();
    await expect(page).toHaveURL(new RegExp(`#/links/HmIP-RF/${SENDER}/${STAIRS}$`));
    await expect(page.getByTestId('link-name-input')).toHaveValue('Wandtaster Flur rechts with Licht Treppe');
    await expect(page.getByTestId('link-description-input')).toHaveValue('Treppe');
    await expect(page.getByTestId('link-detail-summary')).toContainText('Switch - on / off');
    await page.getByTestId('link-journal').locator('summary').click();
    await expect(page.getByTestId('link-journal').getByTestId('journal-entry').first()).toHaveAttribute('data-action', 'create');
    // the whole journal from the list
    await page.getByTestId('link-back').click();
    await page.getByTestId('links-journal-open').click();
    await expect(page).toHaveURL(/#\/links\/journal$/);
    await expect(page.getByTestId('journal-entry').first()).toContainText('Wandtaster Flur rechts → Licht Treppe');
    await expect(page.getByTestId('journal-entry').first()).toContainText('created');
});

test('one sender to two receivers of the same type: two links, one result line each', async ({page}) => {
    await newLink(page, [STAIRS, THIRD]);
    await page.getByRole('radio', {name: /^Switch - on \/ off/}).click();
    await expect(page.getByTestId('link-new-apply')).toHaveText('Apply (2 links)');
    await page.getByTestId('link-new-apply').click();
    await expect(page.getByTestId('link-result')).toHaveCount(2);
    await expect(page.locator('[data-testid="link-result"][data-status="done"]')).toHaveCount(2);
    await page.getByTestId('link-new-done').click();
    await expect(row(page, SENDER, STAIRS)).toBeVisible();
    await expect(row(page, SENDER, THIRD)).toBeVisible();
    await expect(row(page, SENDER, THIRD).getByTestId('link-summary')).toContainText('Switch - on / off');
});

test('a link changed, tested, deleted and made again with Undo', async ({page}) => {
    await newLink(page, [STAIRS]);
    await page.getByRole('radio', {name: /^Switch - on \/ off/}).click();
    await page.getByTestId('link-new-apply').click();
    await page.getByTestId('link-new-open').click();
    // another profile: not written until Apply, Discard takes it back
    await page.getByRole('radio', {name: /^Switch - on With/}).click();
    await expect(page.getByTestId('link-apply')).toBeEnabled();
    await page.getByTestId('link-discard').click();
    await expect(page.getByRole('radio', {name: /^Switch - on \/ off/})).toHaveAttribute('aria-checked', 'true');
    await page.getByRole('radio', {name: /^Switch - on With/}).click();
    await page.getByTestId('link-name-input').fill('Treppe ein');
    await page.getByTestId('link-apply').click();
    await expect(page.getByTestId('link-results')).toHaveAttribute('data-status', 'done');
    await expect(page.getByTestId('link-detail-summary')).toContainText('Switch - on');
    await expect(page.getByTestId('link-detail-summary')).not.toContainText('on / off');
    await expect(page.getByTestId('link-apply')).toBeDisabled();
    // a test press
    await page.getByTestId('link-test-short').click();
    await expect(page.getByTestId('link-message')).toHaveText('The receiver acted as on a short press.');
    // delete, then Undo above the list
    await page.getByTestId('link-delete').click();
    await page.getByTestId('confirm-link-delete-yes').click();
    await expect(page.getByTestId('links-removed')).toContainText('Wandtaster Flur rechts → Licht Treppe');
    await expect(row(page, SENDER, STAIRS)).toHaveCount(0);
    await page.getByTestId('links-undo').click();
    await expect(page.getByTestId('links-removed')).toContainText('is there again');
    await expect(row(page, SENDER, STAIRS)).toBeVisible();
    await expect(row(page, SENDER, STAIRS).getByTestId('link-summary')).toContainText('Switch - on');
    await page.getByTestId('links-journal-open').click();
    await expect.poll(() => page.getByTestId('journal-entry').evaluateAll((es) => es.slice(0, 4).map((e) => e.getAttribute('data-action')))).toEqual(['create', 'delete', 'change', 'create']);
});

test('a device asleep: the link is made, the rest waits and the list marks it', async ({page, request}) => {
    // the interface carries out the next addLink and answers it with a timeout, as for a device
    // that sleeps
    await request.post(SYS + 'dev/late', {data: {iface: 'HmIP-RF', method: 'addLink', times: 1}});
    await newLink(page, [STAIRS]);
    await page.getByRole('radio', {name: /^Switch - on \/ off/}).click();
    await page.getByTestId('link-new-apply').click();
    await expect(page.getByTestId('link-results')).toHaveAttribute('data-status', /pending|done/);
    await page.getByTestId('link-new-done').click();
    await expect(row(page, SENDER, STAIRS)).toBeVisible();
    // the rest is sent after the next read: then the link has its profile
    await page.getByTestId('links-reload').click();
    await expect(row(page, SENDER, STAIRS).getByTestId('link-summary')).toContainText('Switch - on / off', {timeout: 20_000});
});

test('a step the interface refuses: nothing is kept', async ({page, request}) => {
    await request.post(SYS + 'dev/scenario/injectFault', {data: [{method: 'putParamset', fault: 'invalidValue', times: 1, iface: 'hmip'}]});
    await newLink(page, [STAIRS]);
    await page.getByRole('radio', {name: /^Switch - on \/ off/}).click();
    await page.getByTestId('link-new-apply').click();
    await expect(page.getByTestId('link-results')).toHaveAttribute('data-status', 'failed');
    await expect(page.getByTestId('link-results')).toContainText('nothing was kept');
    await page.getByTestId('link-back').click();
    await expect(page.getByTestId('links-list')).toBeVisible();
    await expect(row(page, SENDER, STAIRS)).toHaveCount(0);
    await page.getByTestId('links-journal-open').click();
    await expect(page.getByTestId('journal-entry').first()).toHaveAttribute('data-status', 'failed');
});

test('the expert view, switched in the settings: internal links, addresses, every value', async ({page}) => {
    await page.goto('./#/links');
    await expect(row(page, '00000000000006:1', '00000000000006:3')).toHaveCount(0);
    await expect(page.getByTestId('links-expert')).toHaveCount(0);
    await page.goto('./#/settings');
    await expect(page.getByTestId('links-expert-kept')).toContainText('user account');
    await page.getByTestId('links-expert-switch').check();
    await page.goto('./#/links');
    await expect(page.getByTestId('links-expert')).toBeVisible();
    await expect(row(page, '00000000000006:1', '00000000000006:3')).toBeVisible();
    await expect(row(page, '00000000000006:1', '00000000000006:3').getByTestId('marks')).toHaveAttribute('title', /^internal: /m);
    // kept: a reload asks the account again
    await page.reload();
    await expect(page.getByTestId('links-expert')).toBeVisible();
    await row(page, '00000000000010:1', '00000000000014:2').getByTestId('link-open').click();
    await expect(page.getByTestId('link-sender-address')).toContainText('00000000000010:1');
    await expect(page.getByTestId('link-expert')).toContainText('Receiver: every value');
    await page.goto('./#/settings');
    await page.getByTestId('links-expert-switch').uncheck();
    await page.goto('./#/links');
    await expect(page.getByTestId('links-expert')).toHaveCount(0);
});
