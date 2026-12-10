import {expect, test, type APIRequestContext, type Page} from '@playwright/test';

// The AI assistant end to end, against the scripted model of the fake system (/llm/, its key
// "sk-fake-e2e"; no real provider is ever asked): set up in Settings, its connection tested with
// a wrong key and the right one, the model list; then a conversation in the panel beside the page
// - the tool steps, the answer as it is written, tokens and cost, stop, a new conversation, the
// browser's copy, the daily limit, the own instructions in the prompt, and the panel over the
// whole window at a phone's width. The four projects share the daemon: every test leaves no
// provider behind, so the other specs see the page without the assistant.

const FAKE = 'http://127.0.0.1:18081/llm/';
const KEY = 'sk-fake-e2e';
const H = {'X-CCU-Addon-Request': '1'};
test.describe.configure({mode: 'serial'});

const NONE = {providers: [], default: '', runtime_values: true, daily_limit: 0, instructions: '', notes: true};

async function script(request: APIRequestContext, rules: unknown[]) {
    expect((await request.put(`${FAKE}fake/script`, {data: {key: KEY, rules}})).ok()).toBeTruthy();
}

// no provider, no conversation: what the other specs and the next project find
async function reset(request: APIRequestContext) {
    const list = await (await request.get('api/v1/assistant/conversations')).json();
    for (const c of list.conversations) await request.delete(`api/v1/assistant/conversations/${c.id}`, {headers: H});
    expect((await request.put('api/v1/assistant/config', {headers: H, data: NONE})).ok()).toBeTruthy();
}

async function configured(request: APIRequestContext, more: Record<string, unknown> = {}) {
    const res = await request.put('api/v1/assistant/config', {headers: H, data: {...NONE, providers: [{kind: 'anthropic', base_url: `${FAKE}anthropic`, key: KEY}], ...more}});
    expect(res.ok()).toBeTruthy();
}

async function openPanel(page: Page) {
    await page.goto('./');
    await page.getByTestId('assistant-toggle').click();
    await expect(page.getByTestId('assistant')).toBeVisible();
}

test.afterAll(async ({request}) => {
    await reset(request);
});

test('the assistant is set up in Settings and only then shows itself', async ({page, request}) => {
    await reset(request);
    await script(request, [{when: 'ping', reply: {calls: [{name: 'ping', input: {}}]}}, {when: 'result:ping', reply: {text: 'pong'}}]);
    await page.goto('./');
    await expect(page.getByTestId('version')).toBeVisible();
    await expect(page.getByTestId('assistant-toggle')).toHaveCount(0);

    await page.getByRole('tab', {name: 'Settings'}).click();
    const section = page.getByTestId('settings-assistant');
    await expect(section.getByTestId('help-assistant')).toHaveAttribute('href', /docs\/en\/#assistant$/);
    await expect(section.getByTestId('assistant-privacy')).toContainText('Nothing goes out while you do not use it.');
    await expect(section.getByTestId('help-assistant-privacy').first()).toHaveAttribute('href', /docs\/en\/#assistant-privacy$/);
    await expect(section.getByTestId('assistant-none')).toHaveText('No provider is entered: the assistant is off.');

    await section.getByTestId('assistant-add').click();
    const form = section.getByTestId('assistant-form');
    await form.getByTestId('assistant-kind').selectOption('anthropic');
    await expect(form.getByTestId('assistant-base')).toHaveAttribute('placeholder', 'https://api.anthropic.com');
    await expect(form.getByTestId('assistant-model')).toHaveAttribute('placeholder', 'claude-opus-5-5');
    await form.getByTestId('assistant-base').fill(`${FAKE}anthropic`);
    // a wrong key: the test says whose fault it is - and the buttons stay where they are
    const save = form.getByTestId('assistant-save');
    // (measured from the form's top: the page may scroll)
    const at = async () => (await save.boundingBox())!.y - (await form.boundingBox())!.y;
    const before = await at();
    await form.getByTestId('assistant-key').fill('sk-wrong');
    await form.getByTestId('assistant-test').click();
    await expect(form.getByTestId('assistant-test-result')).toHaveText('The provider does not accept the key.');
    expect(await at()).toBeCloseTo(before, 0);
    // the right one
    await form.getByTestId('assistant-key').fill(KEY);
    await form.getByTestId('assistant-test').click();
    await expect(form.getByTestId('assistant-test-result')).toContainText('The connection works: claude-opus-5-5 answered in');
    await form.getByTestId('assistant-models').click();
    await expect(form).toContainText('2 models');
    await form.getByTestId('assistant-effort').selectOption('high');
    await save.click();
    await expect(section.getByTestId('assistant-message')).toHaveText('The provider was added.');
    await expect(section.getByTestId('assistant-form')).toHaveCount(0);
    const row = section.getByTestId('assistant-provider');
    await expect(row).toHaveCount(1);
    await expect(row.getByTestId('assistant-key-state')).toHaveText('key stored');
    await expect(row.getByTestId('assistant-default')).toBeChecked();
    // the key never comes back: not in the form, not in the answer
    await row.getByTestId('assistant-edit').click();
    await expect(form.getByTestId('assistant-key')).toHaveValue('');
    await expect(form.getByTestId('assistant-key')).toHaveAttribute('placeholder', 'unchanged');
    await expect(form.getByTestId('assistant-effort')).toHaveValue('high');
    expect(await (await request.get('api/v1/assistant/config')).text()).not.toContain(KEY);
    await form.getByTestId('assistant-cancel').click();

    // now the bar has the assistant's button
    await expect(page.getByTestId('assistant-toggle')).toBeVisible();

    // a second provider becomes the default; removing it asks first
    await section.getByTestId('assistant-add').click();
    await form.getByTestId('assistant-kind').selectOption('openai-compatible');
    await form.getByTestId('assistant-label').fill('Local');
    await form.getByTestId('assistant-base').fill(`${FAKE}openai/v1`);
    await form.getByTestId('assistant-model').fill('fake-small');
    await form.getByTestId('assistant-save').click();
    await expect(row).toHaveCount(2);
    await expect(row.nth(1)).toContainText('Local');
    await expect(row.nth(1).getByTestId('assistant-key-state')).toHaveText('no key');
    await row.nth(1).getByTestId('assistant-default').check();
    await expect(section.getByTestId('assistant-message')).toHaveText('The default provider was changed.');
    await row.nth(1).getByTestId('assistant-remove').click();
    await page.getByTestId('confirm-assistant-remove-yes').click();
    await expect(row).toHaveCount(1);
    await expect(section.getByTestId('assistant-message')).toHaveText('The provider was removed, and its key with it.');

    // the general settings: kept across a reload
    await section.getByTestId('assistant-runtime').uncheck();
    await section.getByTestId('assistant-limit').fill('-3');
    await section.getByTestId('assistant-general-save').click();
    await expect(section.getByTestId('assistant-general-message')).toHaveText('The daily limit is a whole number of tokens, or empty for none.');
    await section.getByTestId('assistant-limit').fill('500000');
    await section.getByTestId('assistant-instructions').fill('Answer in rhymes.');
    await section.getByTestId('assistant-general-save').click();
    await expect(section.getByTestId('assistant-general-message')).toHaveText('The settings were saved.');
    await page.reload();
    await page.getByRole('tab', {name: 'Settings'}).click();
    await expect(section.getByTestId('assistant-runtime')).not.toBeChecked();
    await expect(section.getByTestId('assistant-limit')).toHaveValue('500000');
    await expect(section.getByTestId('assistant-instructions')).toHaveValue('Answer in rhymes.');
    // the instructions and the switch go into the prompt
    const prompt = await (await request.get('api/v1/assistant/prompt?lang=en')).text();
    expect(prompt).toContain('Answer in rhymes.');
    expect(prompt).toContain('Runtime values are switched off');

    // removing the last provider switches the assistant off again
    await row.getByTestId('assistant-remove').click();
    await page.getByTestId('confirm-assistant-remove-yes').click();
    await expect(section.getByTestId('assistant-none')).toBeVisible();
    await expect(page.getByTestId('assistant-toggle')).toHaveCount(0);
});

test('a conversation in the panel: tools, the answer as it comes, stop, a new one, the copy', async ({page, request}, info) => {
    await reset(request);
    await configured(request);
    await script(request, [
        {when: 'QQ-why', reply: {calls: [{name: 'list_programs', input: {}}], usage: {input: 1200, output: 40}}},
        {when: 'result:list_programs', reply: {text: '**Two** programs:\n\n- one\n- two', chunk: 3, delay_ms: 20, usage: {input: 1500, output: 60, cache_read: 800}}},
        {when: 'QQ-slow', reply: {text: 'Let me think', hang: true}},
        {when: 'QQ-again', reply: {text: 'Still here.'}},
    ]);
    await openPanel(page);
    const panel = page.getByTestId('assistant');
    await expect(panel.getByTestId('assistant-empty')).toBeVisible();
    await expect(panel.getByTestId('help-assistant')).toHaveAttribute('href', /#assistant$/);
    const send = panel.getByTestId('assistant-send');
    await expect(send).toBeDisabled();
    const sendBox = (await send.boundingBox())!;

    await panel.getByTestId('assistant-text').fill('QQ-why did nothing run?');
    await panel.getByTestId('assistant-text').press('Enter');
    await expect(panel.getByTestId('assistant-user')).toHaveText('QQ-why did nothing run?');
    await expect(panel.getByTestId('assistant-tool')).toContainText('Lists the programs');
    await expect(panel.getByTestId('assistant-tool')).toContainText('✓');
    await expect(panel.getByTestId('assistant-answer').locator('strong')).toHaveText('Two');
    await expect(panel.getByTestId('assistant-answer').locator('li')).toHaveCount(2);
    await expect(panel.getByTestId('assistant-usage')).toContainText('tokens');
    await expect(panel.getByTestId('assistant-usage')).toContainText('$');
    await expect(panel.getByTestId('assistant-model')).toContainText('claude-opus-5-5');
    await expect(send).toBeVisible();
    await expect(panel.getByTestId('assistant-text')).toHaveValue('');

    // a turn that hangs: Stop takes Send's box, and ends it
    await panel.getByTestId('assistant-text').fill('QQ-slow please');
    await send.click();
    const stop = panel.getByTestId('assistant-stop');
    await expect(stop).toBeVisible();
    const stopBox = (await stop.boundingBox())!;
    expect(stopBox.width).toBeCloseTo(sendBox.width, 0);
    expect(stopBox.x).toBeCloseTo(sendBox.x, 0);
    await expect(panel.getByTestId('assistant-state')).toHaveText('The assistant is working…');
    await expect(panel.getByTestId('assistant-answer').nth(1)).toContainText('Let me');
    await stop.click();
    await expect(panel.getByTestId('assistant-error').last()).toHaveText('Stopped.');
    await expect(send).toBeVisible();

    // after a reload the conversation is still there: the addon has it, it goes on
    await page.reload();
    await page.getByTestId('assistant-toggle').click();
    await expect(panel.getByTestId('assistant-user')).toHaveCount(2);
    await panel.getByTestId('assistant-text').fill('QQ-again');
    await panel.getByTestId('assistant-text').press('Enter');
    await expect(panel.getByTestId('assistant-answer').last()).toHaveText('Still here.');
    await expect(panel.getByTestId('assistant-pick').locator('option')).toHaveCount(2);

    // a new conversation; the old one is still in the list
    await panel.getByTestId('assistant-new').click();
    await expect(panel.getByTestId('assistant-empty')).toBeVisible();
    await panel.getByTestId('assistant-pick').selectOption({index: 1});
    await expect(panel.getByTestId('assistant-user')).toHaveCount(3);

    // the addon restarted (here: it forgot the conversation): the browser's copy is read only
    const list = await (await request.get('api/v1/assistant/conversations')).json();
    for (const c of list.conversations) await request.delete(`api/v1/assistant/conversations/${c.id}`, {headers: H});
    await page.reload();
    await page.getByTestId('assistant-toggle').click();
    await expect(panel.getByTestId('assistant-user')).toHaveCount(3);
    await expect(panel.getByTestId('assistant-state')).toHaveText('This conversation ended when the addon restarted: it can be read, not continued.');
    await expect(panel.getByTestId('assistant-text')).toBeDisabled();
    // the panel closes with its button and with Escape
    await panel.getByTestId('assistant-close').click();
    await expect(panel).toHaveCount(0);
    await page.getByTestId('assistant-toggle').click();
    await expect(panel).toBeVisible();
    await panel.getByTestId('assistant-new').click();
    await panel.getByTestId('assistant-text').press('Escape');
    await expect(panel).toHaveCount(0);

    // beside the page on a desktop, over the whole window on a phone
    await page.getByTestId('assistant-toggle').click();
    const box = (await panel.boundingBox())!;
    const view = page.viewportSize()!;
    if (info.project.name.startsWith('phone')) {
        expect(box).toEqual({x: 0, y: 0, width: view.width, height: view.height});
        await expect(panel).toHaveAttribute('role', 'dialog');
    } else {
        expect(box.x + box.width).toBeCloseTo(view.width, 0);
        expect(box.width).toBeGreaterThanOrEqual(320);
        const pageBox = (await page.getByTestId('page-programs').boundingBox())!;
        expect(pageBox.x + pageBox.width).toBeLessThanOrEqual(box.x + 1);
        // its width follows the handle and is kept
        const handle = panel.getByTestId('assistant-handle');
        await handle.focus();
        await handle.press('ArrowLeft');
        await expect.poll(async () => (await panel.boundingBox())!.width).toBe(box.width + 16);
        await page.reload();
        await page.getByTestId('assistant-toggle').click();
        await expect.poll(async () => (await panel.boundingBox())!.width).toBe(box.width + 16);
    }
    await reset(request);
});

test('the daily limit stops a conversation, and a provider error is said in words', async ({page, request}) => {
    await reset(request);
    // the tokens of the day are the daemon's, and the projects share it: the limit is today's
    // count and a thousand more
    await configured(request);
    const probe = await (await request.post('api/v1/assistant/conversations', {headers: H, data: {lang: 'en'}})).json();
    await request.delete(`api/v1/assistant/conversations/${probe.id}`, {headers: H});
    await configured(request, {daily_limit: probe.usage.today + 1000});
    await script(request, [
        {when: 'QQ-big', reply: {text: 'A long answer.', usage: {input: 5000, output: 100}}},
        {when: 'QQ-down', reply: {status: 401, error: 'invalid x-api-key'}},
    ]);
    await openPanel(page);
    const panel = page.getByTestId('assistant');
    await panel.getByTestId('assistant-text').fill('QQ-big');
    await panel.getByTestId('assistant-text').press('Enter');
    await expect(panel.getByTestId('assistant-answer').last()).toHaveText('A long answer.');
    await expect(panel.getByTestId('assistant-usage')).toContainText(' of ');
    await panel.getByTestId('assistant-text').fill('QQ-big again');
    await panel.getByTestId('assistant-text').press('Enter');
    // (the addon refuses the message itself: the line above the input says why, the text stays)
    await expect(panel.getByTestId('assistant-state')).toContainText('The daily limit of tokens is reached');
    await expect(panel.getByTestId('assistant-text')).toHaveValue('QQ-big again');

    await configured(request);
    await page.reload();
    await page.getByTestId('assistant-toggle').click();
    await panel.getByTestId('assistant-new').click();
    await panel.getByTestId('assistant-text').fill('QQ-down');
    await panel.getByTestId('assistant-text').press('Enter');
    await expect(panel.getByTestId('assistant-error').last()).toHaveText('The provider does not accept the key.');
    await reset(request);
});
