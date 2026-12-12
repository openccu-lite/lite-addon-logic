import {expect, test, type APIRequestContext, type Page} from '@playwright/test';
import {setExpertView} from './nav';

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

test('the expert view, switched on the page itself: internal links, addresses, every value', async ({page}) => {
    await page.goto('./#/links');
    const toggle = page.getByTestId('expert-toggle');
    await expect(row(page, '00000000000006:1', '00000000000006:3')).toHaveCount(0);
    await expect(toggle).toHaveAttribute('aria-pressed', 'false');
    await expect(toggle).toHaveAttribute('title', /user account/);
    // the button keeps its box whatever it says
    const box = await toggle.boundingBox();
    await toggle.click();
    await expect(toggle).toHaveAttribute('aria-pressed', 'true');
    expect(await toggle.boundingBox()).toEqual(box);
    await expect(row(page, '00000000000006:1', '00000000000006:3')).toBeVisible();
    await expect(row(page, '00000000000006:1', '00000000000006:3').getByTestId('marks')).toHaveAttribute('title', /^internal: /m);
    // kept: a reload asks the account again
    await page.reload();
    await expect(toggle).toHaveAttribute('aria-pressed', 'true');
    await row(page, '00000000000010:1', '00000000000014:2').getByTestId('link-open').click();
    await expect(page.getByTestId('link-sender-address')).toContainText('00000000000010:1');
    await expect(page.getByTestId('link-expert')).toContainText('Receiver: every value');
    // the same switch on the link's page: off there is off everywhere
    await expect(toggle).toHaveAttribute('aria-pressed', 'true');
    await toggle.click();
    await expect(page.getByTestId('link-expert')).toHaveCount(0);
    await expect(page.getByTestId('link-sender-address')).toHaveCount(0);
    // (the settings have no switch of it any more)
    await page.goto('./#/settings');
    await expect(page.getByTestId('page-settings')).toBeVisible();
    await expect(page.getByTestId('links-expert-switch')).toHaveCount(0);
    await page.goto('./#/links');
    await expect(toggle).toHaveAttribute('aria-pressed', 'false');
    await expect(row(page, '00000000000006:1', '00000000000006:3')).toHaveCount(0);
});

// The profile's fields and the expert view's values are two views of one edited state: a change in
// one shows in the other at once, marked until it is applied; a value the profile cannot have
// makes the link an own setting, said on the page, and nothing is put back. Nothing is applied here.
test('the profile and the expert values are one state: a change in either shows in the other', async ({page}) => {
    await page.goto('./#/links/HmIP-RF/00000000000010:1/00000000000014:2');
    await expect(page.getByTestId('link-form')).toBeVisible();
    // the switch is on the link's page
    await setExpertView(page, true);
    try {
        const expert = page.getByTestId('link-expert');
        const param = (name: string) => expert.locator(`.hdc-expert-row[data-param="${name}"]`);
        const delay = page.locator('#lgc-link-short-time_SHORT_ONDELAY');
        const profile = page.getByRole('radio', {name: /^Switch - on \/ off/});
        await expect(profile).toHaveAttribute('aria-checked', 'true');
        await expect(delay).toHaveValue('0');
        await expect(expert.locator('.hdc-expert-row[data-changed]')).toHaveCount(0);
        await expect(page.getByTestId('link-apply')).toBeDisabled();

        // the profile's field -> the expert values, marked as changed
        await delay.selectOption({label: '5 s'});
        const changed = expert.locator('.hdc-expert-row[data-changed]');
        await expect(changed).not.toHaveCount(0);
        for (const name of await changed.evaluateAll((rows) => rows.map((r) => (r as HTMLElement).dataset.param ?? ''))) expect(name).toMatch(/^SHORT_ONDELAY_TIME_(BASE|FACTOR)$/);
        await expect(page.locator('.lgc-profile-shown [data-changed]')).not.toHaveCount(0);
        await expect(page.getByTestId('link-message')).toContainText('Not applied yet');
        await expect(page.getByTestId('link-apply')).toBeEnabled();

        // another profile has fewer or more fields: what follows the profile stays where it is
        const top = async () => Math.round((await expert.boundingBox())!.y);
        const fieldsBox = async () => (await page.getByTestId('link-profile-fields').boundingBox())!.height;
        const at = await top();
        const tall = await fieldsBox();
        const shownFields = () => page.locator('.lgc-profile-shown').locator('select, input').count();
        const counts = new Set([await shownFields()]);
        for (const name of [/^Switch - on(?! \/)/, /^Switch - off/, /^Switch - on \/ off/]) {
            await page.getByRole('radio', {name}).click();
            await expect(page.getByRole('radio', {name})).toHaveAttribute('aria-checked', 'true');
            counts.add(await shownFields());
            expect(await top()).toBe(at);
            expect(await fieldsBox()).toBe(tall);
        }
        // (the profiles do differ in their fields, or the test would say nothing)
        expect(counts.size).toBeGreaterThan(1);
        // the fields that only keep the room are not reachable
        await expect(page.locator('.lgc-profile-room').first()).toHaveAttribute('inert', '');
        // (the link's own profile chosen again is the link as the devices have it)
        await expect(profile).toHaveAttribute('aria-checked', 'true');
        await expect(expert.locator('.hdc-expert-row[data-changed]')).toHaveCount(0);
        await expect(delay).toHaveValue('0');
        await delay.selectOption({label: '5 s'});
        await expect(expert.locator('.hdc-expert-row[data-changed]')).not.toHaveCount(0);

        // the expert values -> the profile's field: the delay taken back there is "Not active" here
        const base = param('SHORT_ONDELAY_TIME_BASE').locator('input, select').first();
        const factor = param('SHORT_ONDELAY_TIME_FACTOR').locator('input, select').first();
        for (const control of [factor, base]) {
            if ((await control.evaluate((e) => e.tagName)) === 'SELECT') await control.selectOption('0');
            else {
                await control.fill('0');
                await control.blur();
            }
        }
        await expect(delay).toHaveValue('0');
        await expect(expert.locator('.hdc-expert-row[data-changed]')).toHaveCount(0);
        await expect(profile).toHaveAttribute('aria-checked', 'true');
        await expect(page.getByTestId('link-apply')).toBeDisabled();

        // a value the profile cannot have: an own setting, said so, and the value stays
        const jump = param('SHORT_JT_OFF').locator('select');
        const was = await jump.inputValue();
        const other = (await jump.locator('option').evaluateAll((os) => os.map((o) => (o as HTMLOptionElement).value))).find((v) => v !== was)!;
        await jump.selectOption(other);
        await expect(page.getByTestId('link-custom')).toContainText('fit no profile');
        await expect(profile).toHaveAttribute('aria-checked', 'false');
        await expect(jump).toHaveValue(other);
        await expect(param('SHORT_JT_OFF')).toHaveAttribute('data-changed', '');
        // discarded: the link as the devices have it
        await page.getByTestId('link-discard').click();
        await expect(page.getByTestId('link-custom')).toHaveCount(0);
        await expect(profile).toHaveAttribute('aria-checked', 'true');
        await expect(param('SHORT_JT_OFF').locator('select')).toHaveValue(was);
    } finally {
        await page.goto('./#/links');
        await setExpertView(page, false);
    }
});

