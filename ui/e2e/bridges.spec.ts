import {expect, test, type APIRequestContext, type Page} from '@playwright/test';

// The bridges across interfaces (ccu-addon-longpressdim's function in Logic), on the daemon of
// e2e/links.spec.ts with hm-simulator behind it: a new bridge on the HmIP dimmer's virtual
// channel (its two virtual keys linked and named), tested, written again and removed; what
// operate sees; and the import from longpressdim, whose own API the page reads with the user's
// session (faked here with page.route). Every test leaves the simulator as it found it.

const BASE = 'http://127.0.0.1:18306/addons/logic/';
const API = BASE + 'api/v1/';
const SYS = 'http://127.0.0.1:18086/';
const write = {'X-CCU-Addon-Request': '1'};
const LPD = '**/addons/longpressdim/api/v1/';

test.use({baseURL: BASE});

// whatever a test left: the bridges removed (their links with them), as administer
const admin = {...write, 'X-Logic-Dev-Tier': 'administer'};
async function clean(request: APIRequestContext) {
    const list = (await (await request.get(API + 'bridges')).json()) as {bridges: {id: string}[]};
    for (const b of list.bridges) expect((await request.delete(API + 'bridges/' + b.id, {headers: admin})).ok()).toBeTruthy();
}
test.afterEach(async ({request}) => clean(request));

async function openBridges(page: Page) {
    await page.goto('./#/links');
    await page.getByTestId('links-bridges').click();
    await expect(page).toHaveURL(/#\/bridges$/);
    await expect(page.getByTestId('bridges')).toBeVisible();
}

test('a new bridge: the plan, apply, test, write again, remove', async ({page}) => {
    // a key of another interface to choose (the simulator's BidCos-RF has none that sends)
    await page.route('**/api/v1/bridges/senders', (r) =>
        r.fulfill({json: {senders: [{interface: 'BidCos-RF', address: 'LAB0000009:1', type: 'KEY', device: 'HM-PB-2-WM55', name: 'Taster Bad oben'}, {interface: 'HmIP-RF', address: '00000000000010:1', type: 'KEY_TRANSCEIVER', device: 'HMIP-WRC2', name: 'Wandtaster Flur links'}]}}),
    );
    await openBridges(page);
    await expect(page.getByTestId('bridges-empty')).toBeVisible();
    await page.getByTestId('bridges-new').click();
    await expect(page).toHaveURL(/#\/bridges\/new$/);
    await page.getByTestId('bridge-target').selectOption('HmIP-RF/00000000000006:3');
    // the plan: two virtual keys linked, named after the actuator
    const plan = page.getByTestId('bridge-plan');
    await expect(plan).toContainText('link HmIP-RCV-1:50 to 00000000000006:3');
    await expect(plan).toContainText('mark HmIP-RCV-1:50 and name it "Deckenlicht Wohnzimmer ▲"');
    await expect(plan).toContainText('mark HmIP-RCV-1:49 and name it "Deckenlicht Wohnzimmer ▼"');
    // a sender: only keys of another interface are offered
    const add = page.getByTestId('bridge-sender-add');
    await expect(add.locator('option')).toHaveCount(2);
    await add.selectOption('BidCos-RF/LAB0000009:1');
    await page.getByTestId('bridge-sender-add-button').click();
    await expect(page.getByTestId('bridge-sender')).toContainText('Taster Bad oben');
    await expect(page.getByTestId('bridge-sender-role')).toHaveValue('up');
    await page.getByTestId('bridge-step').fill('10');
    await page.getByTestId('bridge-apply').click();
    await expect(page.getByTestId('bridge-result')).toHaveAttribute('data-status', 'done');
    await page.getByTestId('bridge-new-open').click();
    await expect(page).toHaveURL(/#\/bridges\/00000000000006-3$/);
    await expect(page.getByTestId('bridge-state')).toHaveText('active');
    await expect(page.getByTestId('bridge-keys')).toContainText('Deckenlicht Wohnzimmer ▲');
    await expect(page.getByTestId('bridge-senders')).toContainText('LAB0000009:1');
    await page.getByTestId('bridge-test-up').click();
    await expect(page.getByTestId('bridges-notice')).toHaveText('Pressed.');
    await page.getByTestId('bridge-test-down-long').click();
    await expect(page.getByTestId('bridges-notice')).toHaveText('Pressed.');
    await page.getByTestId('bridge-reapply').click();
    await expect(page.getByTestId('bridges-notice')).toHaveText('Written again.');
    // the list
    await page.getByTestId('bridge-back').click();
    await expect(page).toHaveURL(/#\/bridges$/);
    const row = page.locator('[data-testid="bridge-row"][data-id="00000000000006-3"]');
    await expect(row).toContainText('LAB0000009:1 → Deckenlicht Wohnzimmer');
    // a reload keeps the place
    await row.getByTestId('bridge-open').click();
    await page.reload();
    await expect(page.getByTestId('bridge-detail')).toBeVisible();
    // the two links carry the bridge's name and are in the journal
    const links = (await (await page.request.get(API + 'links')).json()) as {links: {name: string; sender: {address: string}}[]};
    expect(links.links.filter((l) => l.name === 'logic-bridge:00000000000006-3').map((l) => l.sender.address).sort()).toEqual(['HmIP-RCV-1:49', 'HmIP-RCV-1:50']);
    // removed, after asking
    await page.getByTestId('bridge-remove').click();
    await page.getByTestId('confirm-bridge-remove').getByRole('button', {name: 'Remove'}).click();
    await expect(page).toHaveURL(/#\/bridges$/);
    await expect(page.getByTestId('bridges-empty')).toBeVisible();
    await page.goto('./#/links/journal');
    await expect(page.getByTestId('links-journal')).toContainText('bridge: removed');
    await expect(page.getByTestId('links-journal')).toContainText('bridge: created');
});

test.describe('an operate session', () => {
    test.use({extraHTTPHeaders: {'X-Logic-Dev-Tier': 'operate'}});

    test('sees the bridges, changes none', async ({page, request}) => {
        // made by an administer request (no tier header)
        const made = await page.context().request.fetch(API + 'bridges', {
            method: 'POST',
            headers: admin,
            data: {target: {interface: 'HmIP-RF', address: '00000000000006:5'}, mode: 'one-key', senders: []},
        });
        expect(made.status()).toBe(201);
        await page.goto('./#/bridges');
        await expect(page.getByTestId('bridges-new')).toHaveCount(0);
        await expect(page.getByTestId('bridges-import')).toHaveCount(0);
        await page.getByTestId('bridge-open').click();
        await expect(page.getByTestId('bridge-readonly')).toBeVisible();
        await expect(page.getByTestId('bridge-test-up')).toHaveCount(0);
        await expect(page.getByTestId('bridge-remove')).toHaveCount(0);
        await expect(page.getByTestId('bridge-senders')).toContainText('none: the keys are pressed from outside');
        await page.goto('./#/bridges/new');
        await expect(page.getByTestId('bridge-readonly')).toBeVisible();
        expect((await request.post(API + 'bridges/00000000000006-5/press', {headers: write, data: {direction: 'up', datapoint: 'PRESS_SHORT'}})).status()).toBe(403);
        expect((await request.delete(API + 'bridges/00000000000006-5', {headers: write})).status()).toBe(403);
    });
});

test('the import from longpressdim: taken over inactive, activated once longpressdim is gone', async ({page, request}) => {
    // longpressdim's state on the system: two virtual keys linked to the dimmer's third virtual
    // channel, carrying its marker
    const keys = [
        ['HmIP-RCV-1:48', 'up'],
        ['HmIP-RCV-1:47', 'down'],
    ];
    for (const [key, role] of keys) {
        expect((await request.post(SYS + 'dev/sim/HmIP-RF/addLink', {data: [key, '00000000000006:5', 'longpressdim:wz', 'longpressdim']})).ok()).toBeTruthy();
        const m = await request.fetch(SYS + 'api/meta/v1/objects/' + encodeURIComponent('HmIP-RF.' + key), {method: 'PATCH', data: {name: 'Wohnzimmer ' + (role === 'up' ? '▲' : '▼'), meta: {longpressdim: {binding: 'wz', role}}}});
        expect(m.status()).toBeLessThan(300);
    }
    try {
        const binding = {
            id: 'wz',
            target: {interface: 'HmIP-RF', address: '00000000000006:5', type: 'DIMMER_VIRTUAL_RECEIVER', family: 'hmip-dimmer'},
            mode: 'two-key',
            up: 'HmIP-RCV-1:48',
            down: 'HmIP-RCV-1:47',
            senders: [],
            options: {},
            status: {state: 'active'},
        };
        let running = true;
        await page.route(LPD + 'bindings', (r) => r.fulfill({json: {bindings: [binding]}}));
        await page.route(LPD + 'health', (r) => (running ? r.fulfill({json: {ok: true}}) : r.fulfill({status: 404, json: {error: 'not-found'}})));
        await openBridges(page);
        await page.getByTestId('bridges-import').click();
        await expect(page.getByTestId('bridges-imported').locator('li[data-state="taken"]')).toContainText('wz: taken over, inactive');
        const row = page.locator('[data-testid="bridge-row"][data-id="wz"]');
        await expect(row.getByTestId('bridge-state')).toHaveText('inactive');
        // a second import knows it
        await page.getByTestId('bridges-import').click();
        await expect(page.getByTestId('bridges-imported').locator('li[data-state="known"]')).toContainText('wz: taken over before');
        // the links are Logic's now, by name; their keys keep their names
        const links = (await (await request.get(API + 'links')).json()) as {links: {name: string; sender: {address: string}}[]};
        expect(links.links.filter((l) => l.name === 'logic-bridge:wz').length).toBe(2);
        // activated only once longpressdim no longer answers
        await row.getByTestId('bridge-open').click();
        await expect(page.getByTestId('bridge-test-up')).toHaveCount(0);
        await page.getByTestId('bridge-activate').click();
        await expect(page.getByTestId('bridges-error')).toContainText('ccu-addon-longpressdim still runs');
        await expect(page.getByTestId('bridge-state')).toHaveText('inactive');
        running = false;
        await page.getByTestId('bridge-activate').click();
        await expect(page.getByTestId('bridges-notice')).toHaveText('The bridge is active.');
        // the simulator's links carry their default parameters, not longpressdim's: the check
        // says so, and writing them again sets them as the profile wants
        await expect(page.getByTestId('bridge-state')).toHaveText('changed elsewhere');
        await page.getByTestId('bridge-reapply').click();
        await expect(page.getByTestId('bridges-notice')).toHaveText('Written again.');
        await expect(page.getByTestId('bridge-state')).toHaveText('active');
        // longpressdim not installed: the import says so
        await page.unroute(LPD + 'bindings');
        await page.route(LPD + 'bindings', (r) => r.fulfill({status: 404, json: {error: 'not-found'}}));
        await page.getByTestId('bridge-back').click();
        await page.getByTestId('bridges-import').click();
        await expect(page.getByTestId('bridges-error')).toContainText('ccu-addon-longpressdim does not answer');
    } finally {
        await clean(request);
        for (const [key] of keys) {
            await request.post(SYS + 'dev/sim/HmIP-RF/removeLink', {data: [key, '00000000000006:5']});
            await request.fetch(SYS + 'api/meta/v1/objects/' + encodeURIComponent('HmIP-RF.' + key), {method: 'PATCH', data: {meta: {longpressdim: null, logic: null}}});
        }
    }
});
