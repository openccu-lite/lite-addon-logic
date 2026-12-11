import {expect, test, type APIRequestContext, type Page} from '@playwright/test';

// The assistant's link proposals: a new direct link as a card - applied, in the journal as the
// assistant's, undone - and a setup on the virtual channels of an output with what may surprise,
// the warning and the truth table, opened on the output. Against the scripted model of the fake
// system (no real provider is ever asked) and hm-simulator behind it (e2e/links.spec.ts); every
// test leaves the simulator's links as it found them and no provider behind.

const BASE = 'http://127.0.0.1:18306/addons/logic/';
const FAKE = 'http://127.0.0.1:18086/llm/';
const API = BASE + 'api/v1/';
const KEY = 'sk-fake-e2e';
const H = {'X-CCU-Addon-Request': '1'};
test.use({baseURL: BASE});
test.describe.configure({mode: 'serial'});

const SENDER = '00000000000010:2'; // Wandtaster Flur rechts
const STAIRS = '00000000000014:6'; // Licht Treppe, A of the actuator's second output
const NONE = {providers: [], default: '', runtime_values: true, daily_limit: 0, instructions: '', notes: true};

async function reset(request: APIRequestContext) {
    const list = await (await request.get(API + 'assistant/conversations')).json();
    for (const c of list.conversations) await request.delete(`${API}assistant/conversations/${c.id}`, {headers: H});
    expect((await request.put(API + 'assistant/config', {headers: H, data: NONE})).ok()).toBeTruthy();
}

async function revision(request: APIRequestContext): Promise<string> {
    const list = await (await request.get(API + 'links')).json();
    return (list.interfaces as {name: string; revision: string}[]).find((i) => i.name === 'HmIP-RF')!.revision;
}

async function ask(page: Page, text: string) {
    const panel = page.getByTestId('assistant');
    await panel.getByTestId('assistant-text').fill(text);
    await panel.getByTestId('assistant-text').press('Enter');
    await expect(panel.getByTestId('proposal')).toHaveCount(1);
    await expect(panel.getByTestId('assistant-send')).toBeVisible();
    return panel.getByTestId('proposal');
}

test.beforeEach(async ({request}) => {
    await reset(request);
    await request.delete(`${API}links/HmIP-RF/${SENDER}/${STAIRS}`, {headers: H});
    const res = await request.put(API + 'assistant/config', {headers: H, data: {...NONE, providers: [{kind: 'anthropic', base_url: `${FAKE}anthropic`, key: KEY}]}});
    expect(res.ok()).toBeTruthy();
});
test.afterEach(async ({request}) => {
    await request.delete(`${API}links/HmIP-RF/${SENDER}/${STAIRS}`, {headers: H});
    await reset(request);
});

test('a new link as a card: applied, the assistant\'s in the journal, undone, opened in the link editor', async ({page, request, browser}) => {
    const rev = await revision(request);
    const change = {op: 'create', sender: SENDER, receiver: STAIRS, profile: 3, times: {SHORT_ON_TIME: 180}};
    expect((await request.put(`${FAKE}fake/script`, {data: {key: KEY, rules: [
        {when: 'QQ-link', reply: {calls: [{name: 'link_candidates', input: {sender: `HmIP-RF/${SENDER}`, receiver: `HmIP-RF/${STAIRS}`}}]}},
        {when: 'result:link_candidates', reply: {calls: [{name: 'propose_links', input: {interface: 'HmIP-RF', revision: rev, changes: [change], summary: 'Stairs light from the hall key'}}]}},
        {when: 'result:propose_links', reply: {text: 'A direct link: it works without the system.'}},
    ]}})).ok()).toBeTruthy();

    await page.goto('./');
    await page.getByTestId('assistant-toggle').click();
    const card = await ask(page, 'QQ-link');
    await expect(card.getByTestId('proposal-title')).toHaveText('Direct links');
    await expect(card.getByTestId('proposal-stats')).toHaveText('Changes: 1');
    await expect(card.getByTestId('help-assistant-links')).toHaveAttribute('href', /docs\/en\/#assistant-links$/);
    await expect(card.getByTestId('proposal-link-line')).toHaveCount(1);
    await expect(card.getByTestId('proposal-link-line')).toContainText('New link Wandtaster Flur rechts');
    await expect(card.getByTestId('proposal-link-line')).toContainText('Licht Treppe (A');
    await expect(card.getByTestId('proposal-diff')).toHaveCount(0);
    await expect(card.getByTestId('proposal-state')).toHaveText('Proposed - not applied yet');
    // the actions keep their box through the states
    const box = async (id: string) => {
        const [b, c] = [(await card.getByTestId(id).boundingBox())!, (await card.boundingBox())!];
        return {x: b.x - c.x, y: b.y - c.y, width: b.width, height: b.height};
    };
    const before = await box('proposal-apply');

    await card.getByTestId('proposal-apply').click();
    await expect(card.getByTestId('proposal-state')).toHaveText('Applied');
    expect((await request.get(`${API}links/HmIP-RF/${SENDER}/${STAIRS}`)).status()).toBe(200);
    expect(await box('proposal-undo')).toEqual(before);
    const journal = (await (await request.get(API + 'links/journal')).json()).entries as {action: string; note?: string; note_key?: string}[];
    expect(journal[0]).toMatchObject({action: 'create', note_key: 'assistant-proposed'});
    expect(journal[0].note).toBeUndefined();

    await card.getByTestId('proposal-undo').click();
    await expect(card.getByTestId('proposal-state')).toHaveText('Undone: as it was before');
    expect((await request.get(`${API}links/HmIP-RF/${SENDER}/${STAIRS}`)).status()).toBe(404);

    // a fresh proposal opens in the link editor on its sender, receiver and profile
    await page.getByTestId('assistant-new').click();
    const again = await ask(page, 'QQ-link');
    await again.getByTestId('proposal-open').click();
    await expect(page).toHaveURL(/#\/links\/new\?sender=HmIP-RF%2F00000000000010%3A2&receiver=HmIP-RF%2F00000000000014%3A6&profile=3$/);
    await expect(page.getByTestId('link-new-sender')).toContainText('Wandtaster Flur rechts');
    // the journal's notes are keys: worded in the page's language, German and English
    const notes = async (p: Page) => {
        await p.goto('./#/links/journal');
        const entries = p.getByTestId('journal-entry');
        await expect(entries.first()).toHaveAttribute('data-action', 'delete');
        return [await entries.nth(0).getByTestId('journal-note').textContent(), await entries.nth(1).getByTestId('journal-note').textContent()];
    };
    expect(await notes(page)).toEqual(["the assistant's proposal undone", 'proposed by the assistant']);
    const de = await browser.newPage({locale: 'de-DE', baseURL: BASE});
    expect(await notes(de)).toEqual(['Vorschlag des Assistenten rückgängig gemacht', 'vom Assistenten vorgeschlagen']);
    await de.close();
});

test('a setup on the virtual channels: what may surprise, the warning, the truth table, opened on its output', async ({page, request}) => {
    const rev = await revision(request);
    const cap = {
        interface: 'HmIP-RF',
        revision: rev,
        summary: 'At most 30 % at night',
        side_effect: 'At night the keys switch the light to at most 30 %.',
        changes: [
            {op: 'rule', channel: '00000000000006:4', rule: 'LOGIC_AND'},
            {op: 'week', channel: '00000000000006:6', values: {'01_WP_WEEKDAY': 127, '01_WP_FIXED_HOUR': 23, '01_WP_FIXED_MINUTE': 0, '01_WP_LEVEL': 0.3, '01_WP_TARGET_CHANNELS': 2}},
        ],
    };
    expect((await request.put(`${FAKE}fake/script`, {data: {key: KEY, rules: [
        {when: 'QQ-cap', reply: {calls: [{name: 'get_output_logic', input: {channel: 'HmIP-RF/00000000000006:4'}}]}},
        {when: 'result:get_output_logic', reply: {calls: [{name: 'propose_links', input: cap}]}},
        {when: 'result:propose_links', reply: {text: 'B caps the light at night.'}},
    ]}})).ok()).toBeTruthy();

    await page.goto('./');
    await page.getByTestId('assistant-toggle').click();
    const card = await ask(page, 'QQ-cap');
    await expect(card.getByTestId('proposal-link-line')).toHaveCount(2);
    await expect(card.getByTestId('proposal-link-line').first()).toHaveAttribute('data-op', 'rule');
    await expect(card.getByTestId('proposal-link-line').nth(1)).toContainText('01_WP_FIXED_HOUR = 23');
    await expect(card.getByTestId('proposal-link-warning')).toHaveAttribute('data-code', 'rule-later');
    await expect(card.getByTestId('proposal-side-effect')).toContainText('At night the keys switch the light to at most 30 %.');
    await expect(card.getByTestId('proposal-truth')).toBeVisible();
    expect(await card.getByTestId('proposal-truth-row').count()).toBeGreaterThan(1);
    // discarded, it still opens the output it was about
    await card.getByTestId('proposal-discard').click();
    await expect(card.getByTestId('proposal-state')).toHaveText('Discarded');
    await card.getByTestId('proposal-open').click();
    await expect(page).toHaveURL(/#\/outputs\/HmIP-RF\/00000000000006:2$/);
});
