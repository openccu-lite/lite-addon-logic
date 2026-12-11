import {expect, test, type APIRequestContext, type Page} from '@playwright/test';

// The output view changes the virtual channels (task 92): a rule with its truth table before and
// after, the notice that it counts from the next level change and "Apply now", Undo; a channel's
// level (at "operate" too); the device's own keys moved from A to C in the expert view; the link
// editor's question when a link goes to B or C; the hint on a program that reads B. On the
// daemon with hm-simulator behind the fake system (deviceLogic: the actuator combines A, B and C
// into its output by their rules) - the DRS8's second output: transmitter :5, A :6, B :7, C :8.

const BASE = 'http://127.0.0.1:18306/addons/logic/';
const SYS = 'http://127.0.0.1:18086/';
test.use({baseURL: BASE});

const OUT = '00000000000014:5';
const [A, B, C] = ['00000000000014:6', '00000000000014:7', '00000000000014:8'];
const ch = (page: Page, l: string) => page.locator(`[data-testid="output-channel"][data-letter="${l}"]`);

async function sim(request: APIRequestContext, method: string, params: unknown[]) {
    const r = await request.post(SYS + 'dev/sim/HmIP-RF/' + method, {data: params});
    expect(r.ok(), await r.text()).toBe(true);
    return ((await r.json()) as {result: unknown}).result;
}
const rule = async (request: APIRequestContext, address: string) => ((await sim(request, 'getParamset', [address, 'MASTER'])) as Record<string, unknown>).LOGIC_COMBINATION;
const output = async (request: APIRequestContext) => sim(request, 'getValue', [OUT, 'STATE']);

// every test leaves the output as it found it: OR everywhere, every channel off
test.afterEach(async ({request}) => {
    for (const c of [A, B, C]) {
        await sim(request, 'putParamset', [c, 'MASTER', {LOGIC_COMBINATION: 1}]);
        await sim(request, 'setValue', [c, 'STATE', false]);
    }
});

test('a rule changed: the truth table before and after, applied, counted from the next change, undone', async ({page, request}) => {
    await page.goto('./#/outputs/HmIP-RF/' + OUT);
    await expect(page.getByTestId('output-chain')).toContainText('OR');
    await expect(page.getByTestId('output-chain-node')).toHaveCount(3);
    // C becomes a block: on wins over nothing any more
    await ch(page, 'C').getByTestId('output-edit-rule').click();
    const editor = page.getByTestId('output-rule-editor');
    await expect(editor).toHaveAttribute('data-letter', 'C');
    await expect(page.getByTestId('output-rule-apply')).toBeDisabled();
    await page.getByTestId('output-rule-select').selectOption('LOGIC_ANDINVERS');
    await expect(page.getByTestId('output-preview-row')).toHaveCount(8);
    // A on, C on: on with OR, off with C as a block
    await expect(page.locator('[data-testid="output-preview-row"][data-changed="true"]')).toHaveCount(4);
    await expect(page.getByTestId('output-rule-warning')).toHaveCount(0);
    await page.getByTestId('output-rule-apply').click();
    await expect(page.getByTestId('output-done')).toHaveText('The rule of C is now AND_INVERS.');
    await expect(page.getByTestId('output-later')).toContainText('takes effect at the next level change');
    await expect(ch(page, 'C').getByTestId('output-rule')).toContainText('AND_INVERS');
    expect(await rule(request, C)).toBe(7);

    // the effect: A on switches the output on, C on blocks it
    await ch(page, 'A').getByTestId('output-edit-level').click();
    await page.getByTestId('output-level-on').click();
    await expect(page.getByTestId('output-done')).toContainText('A set to on');
    await expect.poll(() => output(request)).toBe(true);
    await ch(page, 'C').getByTestId('output-edit-level').click();
    await page.getByTestId('output-level-on').click();
    await expect.poll(() => output(request)).toBe(false);
    await expect(page.getByTestId('output-chain-result')).toContainText('off');
});

test('Apply now sends A again, and Undo puts the rule back', async ({page, request}) => {
    await page.goto('./#/outputs/HmIP-RF/' + OUT);
    await ch(page, 'B').getByTestId('output-edit-rule').click();
    await page.getByTestId('output-rule-select').selectOption('LOGIC_AND');
    await page.getByTestId('output-rule-apply').click();
    await expect(page.getByTestId('output-done')).toHaveText('The rule of B is now AND.');
    await page.getByTestId('output-apply-now').click();
    await expect(page.getByTestId('output-done')).toContainText("A's level was sent again");
    await expect(page.getByTestId('output-apply-now')).toHaveCount(0);
    await page.getByTestId('output-undo').click();
    await expect(page.getByTestId('output-done')).toHaveText('Undone.');
    await expect(ch(page, 'B').getByTestId('output-rule')).toContainText('OR');
    expect(await rule(request, B)).toBe(1);
    // the journal has the rule change and its undo
    await page.goto('./#/links/journal');
    await expect(page.getByTestId('journal-entry').first()).toBeVisible();
});

test('A with AND: the warning that A never switches the output on', async ({page}) => {
    await page.goto('./#/outputs/HmIP-RF/' + OUT);
    await ch(page, 'A').getByTestId('output-edit-rule').click();
    await page.getByTestId('output-rule-select').selectOption('LOGIC_AND');
    await expect(page.getByTestId('output-rule-warning')).toContainText('A never switches the output on');
    await page.getByTestId('output-rule-cancel').click();
    await expect(page.getByTestId('output-rule-editor')).toHaveCount(0);
});

test.describe('an operate session', () => {
    test.use({extraHTTPHeaders: {'X-Logic-Dev-Tier': 'operate'}});
    test('sets a level, and has no rule to change', async ({page, request}) => {
        await page.goto('./#/outputs/HmIP-RF/' + OUT);
        await expect(ch(page, 'B').getByTestId('output-edit-level')).toBeVisible();
        await expect(page.getByTestId('output-edit-rule')).toHaveCount(0);
        await ch(page, 'B').getByTestId('output-edit-level').click();
        await page.getByTestId('output-level-on').click();
        await expect(page.getByTestId('output-done')).toContainText('B set to on');
        await expect.poll(() => sim(request, 'getValue', [B, 'STATE'])).toBe(true);
        await expect.poll(() => output(request)).toBe(true);
    });
});

test('a session that only reads sees the output, nothing to change', async ({browser}) => {
    const ctx = await browser.newContext({baseURL: BASE, extraHTTPHeaders: {'X-Logic-Dev-Tier': 'read'}});
    const page = await ctx.newPage();
    await page.goto('./#/outputs/HmIP-RF/' + OUT);
    await expect(page.getByTestId('output-chain')).toBeVisible();
    await expect(page.getByTestId('output-edit-level')).toHaveCount(0);
    await ctx.close();
});

test('a link to B asks whether its rule fits, and leads to its rule', async ({page}) => {
    await page.goto('./#/links/new?sender=' + encodeURIComponent('HmIP-RF/00000000000010:1') + '&receiver=' + encodeURIComponent('HmIP-RF/' + B));
    await expect(page.getByTestId('link-new-limit')).toHaveAttribute('data-letter', 'B');
    await expect(page.getByTestId('link-new-limit')).toContainText('joins by OR');
    await page.getByTestId('link-new-limit-rule').click();
    await expect(page.getByTestId('output-rule-editor')).toHaveAttribute('data-letter', 'B');
    // the view stays and only the output changes: the other output's channel opens, nothing of the last one
    await page.goto('./#/outputs/HmIP-RF/00000000000014:1');
    await expect(page.getByTestId('output-view').getByRole('heading', {level: 2})).toContainText('00000000000014:1');
    await expect(page.getByTestId('output-rule-editor')).toHaveCount(0);
    await page.goto('./#/outputs/HmIP-RF/' + OUT + '?rule=' + C);
    await expect(page.getByTestId('output-rule-editor')).toHaveAttribute('data-letter', 'C');
});

test('a program that reads B is told the output is reported elsewhere', async ({page}) => {
    await page.goto('./#/programs/treppe-b-lesen');
    await expect(page.getByTestId('line-virtual')).toContainText('its state is reported by channel 00000000000014:5');
    await page.getByTestId('line-virtual-output').click();
    await expect(page.getByTestId('output-view')).toBeVisible();
    await expect(page).toHaveURL(/#\/links\/outputs\/HmIP-RF\/00000000000014:5$|#\/outputs\/HmIP-RF\/00000000000014:5$/);
});

test('the expert view moves the device\'s own keys from A to C, and back with Undo', async ({page, request}) => {
    await page.goto('./#/settings');
    await page.getByTestId('links-expert-switch').check();
    try {
        await page.goto('./#/outputs/HmIP-RF/00000000000006:2');
        await page.getByTestId('output-move-keys').click();
        await expect(page.getByTestId('output-move-warning')).toHaveAttribute('data-code', 'keys-moved');
        await expect(page.getByTestId('output-move-lines')).toContainText('(A) to');
        await page.getByTestId('output-move-apply').click();
        await expect(page.getByTestId('output-done')).toHaveText("The device's keys act through C now.");
        const links = async () => ((await sim(request, 'getLinks', ['00000000000006:1', 0])) as {RECEIVER: string}[]).map((l) => l.RECEIVER).filter((r) => ['00000000000006:3', '00000000000006:4', '00000000000006:5'].includes(r)).sort();
        await expect.poll(links).toEqual(['00000000000006:5']);
        await expect(page.getByTestId('output-move-keys')).toHaveCount(0);
        await page.getByTestId('output-undo').click();
        await expect(page.getByTestId('output-done')).toHaveText('Undone.');
        await expect.poll(links).toEqual(['00000000000006:3']);
    } finally {
        await page.goto('./#/settings');
        await page.getByTestId('links-expert-switch').uncheck();
    }
});
