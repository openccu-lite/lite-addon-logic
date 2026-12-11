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
    expect((await request.delete('api/v1/assistant/notes', {headers: H})).status()).toBe(204);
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
        // the placeholder leaves out the key hint there: it would wrap past the input
        await expect(panel.getByTestId('assistant-text')).toHaveAttribute('placeholder', 'Ask the assistant…');
    } else {
        expect(box.x + box.width).toBeCloseTo(view.width, 0);
        expect(box.width).toBeGreaterThanOrEqual(320);
        await expect(panel.getByTestId('assistant-text')).toHaveAttribute('placeholder', /Shift\+Enter/);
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

test('a proposal: its card, applied and undone, discarded, opened in the editor, applied without asking', async ({page, request}, info) => {
    const p = info.project.name;
    await reset(request);
    await configured(request);
    const made = await request.post('api/v1/variables', {headers: H, data: {variable: {name: `KI ${p}`, type: 'number', visible: true}}});
    expect(made.status()).toBe(201);
    const v = (await made.json()).variable.key as string;
    const yaml = (name: string, extra = '') =>
        `name: ${name}\nrules:\n  - when:\n      all:\n        - all:\n            - variable: ${v}\n              op: gt\n              value: 10\n              trigger: change\n    then:\n      - variable: ${v}\n        to: 5\n${extra}`;
    const hook = '      - webhook: "https://example.org/hook"\n        method: POST\n';
    await script(request, [
        {when: 'QQ-new', reply: {calls: [{name: 'propose_program', input: {yaml: yaml(`KI Test ${p}`), summary: 'Turns the value down above 10'}}]}},
        {when: 'QQ-hook', reply: {calls: [{name: 'propose_program', input: {yaml: yaml(`KI Hook ${p}`, hook), summary: 'Also calls a web address'}}]}},
        {when: 'QQ-var', reply: {calls: [{name: 'propose_variable', input: {yaml: `name: KI Neu ${p}\ntype: bool\n`, summary: 'A switch'}}]}},
        {when: 'result:propose_', reply: {text: 'Here is my proposal.'}},
    ]);
    const programKey = `ki-test-${p}`;
    const exists = async (what: string, key: string) => (await request.get(`api/v1/${what}/${key}/source`)).status() === 200;
    const variableExists = async (key: string) => ((await (await request.get('api/v1/overview')).json()).variables as {def: {key: string}}[]).some((x) => x.def.key === key);

    await openPanel(page);
    const panel = page.getByTestId('assistant');
    let asked = 0;
    const ask = async (text: string) => {
        await panel.getByTestId('assistant-text').fill(text);
        await panel.getByTestId('assistant-text').press('Enter');
        asked++;
        await expect(panel.getByTestId('assistant-answer')).toHaveCount(asked);
        await expect(panel.getByTestId('proposal')).toHaveCount(asked);
        await expect(panel.getByTestId('assistant-send')).toBeVisible();
    };
    await ask('QQ-new');
    const card = panel.getByTestId('proposal').last();
    await expect(card.getByTestId('proposal-title')).toHaveText(`New program “KI Test ${p}”`);
    await expect(card.getByTestId('proposal-summary')).toHaveText('Turns the value down above 10');
    await expect(card.getByTestId('proposal-active')).toContainText('Inactive once applied');
    await expect(card.getByTestId('proposal-state')).toHaveText('Proposed - not applied yet');
    await expect(card.getByTestId('proposal-diff')).toContainText(`+name: KI Test ${p}`);
    await expect(card.getByTestId('proposal-flag')).toHaveCount(0);
    await card.locator('summary', {hasText: 'Dry run now'}).click();
    await expect(card.getByTestId('proposal-dry')).toContainText('dry run now');
    // applied: the program is there; Undo takes Apply's box; undone: it is gone again
    const apply = card.getByTestId('proposal-apply');
    const within = async (id: string) => {
        const [b, c] = [(await card.getByTestId(id).boundingBox())!, (await card.boundingBox())!];
        return {x: b.x - c.x, y: b.y - c.y, width: b.width, height: b.height, card: c.height};
    };
    const box = await within('proposal-apply');
    await apply.click();
    await expect(card.getByTestId('proposal-state')).toHaveText('Applied');
    expect(await exists('programs', programKey)).toBe(true);
    const undo = card.getByTestId('proposal-undo');
    expect(await within('proposal-undo')).toEqual(box);
    await undo.click();
    await expect(card.getByTestId('proposal-state')).toHaveText('Undone: as it was before');
    expect(await exists('programs', programKey)).toBe(false);
    for (const id of ['proposal-apply', 'proposal-open', 'proposal-discard']) await expect(card.getByTestId(id)).toBeDisabled();

    // discarded: nothing anywhere
    await ask('QQ-new again');
    await panel.getByTestId('proposal').last().getByTestId('proposal-discard').click();
    await expect(panel.getByTestId('proposal').last().getByTestId('proposal-state')).toHaveText('Discarded');
    expect(await exists('programs', programKey)).toBe(false);

    // opened in the editor: the proposal is there, not saved
    await ask('QQ-new once more');
    await panel.getByTestId('proposal').last().getByTestId('proposal-open').click();
    const editor = page.getByTestId('program-editor');
    await expect(editor.getByTestId('ed-name')).toHaveValue(`KI Test ${p}`);
    await editor.getByTestId('editor-cancel').click();
    await page.getByTestId('confirm-discard-yes').click();
    await expect(editor).toHaveCount(0);
    expect(await exists('programs', programKey)).toBe(false);
    // (on a phone the panel made room for the editor: it is opened again, the conversation in it)
    if (p.startsWith('phone')) {
        await expect(panel).toHaveCount(0);
        await page.getByTestId('assistant-toggle').click();
    }
    await expect(panel.getByTestId('proposal')).toHaveCount(3);

    // a variable, applied and undone
    await ask('QQ-var');
    const vcard = panel.getByTestId('proposal').last();
    await expect(vcard.getByTestId('proposal-title')).toHaveText(`New variable “KI Neu ${p}”`);
    await expect(vcard.getByTestId('proposal-open')).toHaveCount(0);
    await vcard.getByTestId('proposal-apply').click();
    await expect(vcard.getByTestId('proposal-state')).toHaveText('Applied');
    expect(await variableExists(`ki-neu-${p}`)).toBe(true);
    await vcard.getByTestId('proposal-undo').click();
    await expect(vcard.getByTestId('proposal-state')).toHaveText('Undone: as it was before');
    expect(await variableExists(`ki-neu-${p}`)).toBe(false);

    // without asking: applied at once - but a web address waits
    await panel.getByTestId('assistant-auto').check();
    await ask('QQ-new, apply it');
    await expect(panel.getByTestId('proposal').last().getByTestId('proposal-state')).toHaveText('Applied without asking');
    expect(await exists('programs', programKey)).toBe(true);
    await ask('QQ-hook');
    const hcard = panel.getByTestId('proposal').last();
    await expect(hcard.getByTestId('proposal-state')).toHaveText('Proposed - not applied yet');
    await expect(hcard.getByTestId('proposal-flag')).toHaveText('⚠ Calls a web address it did not call before: POST https://example.org/hook');
    await expect(hcard.getByTestId('proposal-flag-note')).toBeVisible();
    // a new conversation starts without it
    await panel.getByTestId('assistant-new').click();
    await expect(panel.getByTestId('assistant-empty')).toBeVisible();
    await expect(panel.getByTestId('assistant-auto')).not.toBeChecked();

    await request.delete(`api/v1/programs/${programKey}`, {headers: H});
    await request.delete(`api/v1/variables/${v}`, {headers: H});
    await reset(request);
});

test('the context buttons: explain a program and a problem, why a run went so, ask in the editor, describe a new one', async ({page, request}, info) => {
    const p = info.project.name;
    await reset(request);
    const name = `KI Kontext ${p}`;
    const made = await request.post('api/v1/programs', {headers: H, data: {program: {name, active: false, visible: true, operable: true, rules: [{when: {op: 'all', groups: []}, then: []}]}}});
    expect(made.status()).toBe(201);
    const key = (await made.json()).program.key as string;
    expect((await request.post(`api/v1/programs/${key}/run`, {headers: H, data: {mode: 'then'}})).ok()).toBeTruthy();
    // the model answers by what the message's context holds
    await script(request, [
        {when: "the editor's draft of a new program", reply: {text: 'NEW-DRAFT'}},
        {when: "the editor's unsaved version of it", reply: {text: `DRAFT`}},
        {when: 'the run the person asks about', reply: {text: 'RUN'}},
        {when: 'the problem the person asks about: Die Variable fehlt', reply: {text: 'PROBLEM'}},
        {when: `open program: ${key}`, reply: {text: 'EXPLAIN'}},
        {when: 'blinks', reply: {text: 'DESCRIBED'}},
    ]);
    const openProgram = async () => {
        await page.goto('./');
        await page.getByTestId(`program-${key}`).getByTestId('program-open').click();
        await expect(page.getByTestId('program-detail')).toBeVisible();
    };
    const panel = page.getByTestId('assistant');
    const answered = async (text: string) => {
        await expect(panel.getByTestId('assistant-answer').last()).toHaveText(text);
        await expect(panel.getByTestId('assistant-send')).toBeVisible();
    };
    const close = async () => {
        await panel.getByTestId('assistant-close').click();
        await expect(panel).toHaveCount(0);
    };

    // before a provider is set up, none of them
    await openProgram();
    await page.getByTestId('run-head').first().click();
    await expect(page.getByTestId('run-body').first()).toBeVisible();
    for (const id of ['program-explain', 'run-why']) await expect(page.getByTestId(id)).toHaveCount(0);

    await configured(request);
    // Explain on the program's page: the panel opens and the question goes at once
    await openProgram();
    await page.getByTestId('program-explain').click();
    await expect(panel.getByTestId('assistant-user').last()).toHaveText('What does this program do, and when?');
    await answered('EXPLAIN');
    await expect(page.getByTestId('help-assistant-context')).toHaveAttribute('href', /#assistant-context$/);
    await close();

    // Why? on a run: a new conversation, with the run
    await page.getByTestId('run-head').first().click();
    await page.getByTestId('run-why').first().click();
    await expect(panel.getByTestId('assistant-user')).toHaveCount(1);
    await expect(panel.getByTestId('assistant-user')).toHaveText('Why did this run go as it did?');
    await answered('RUN');
    await close();

    // Explain on a problem line (the page is told of one)
    await page.route('**/api/v1/overview', async (route) => {
        const res = await route.fetch();
        const body = await res.json();
        for (const v of body.programs) if (v.program.key === key) v.problems = ['Die Variable fehlt'];
        await route.fulfill({response: res, json: body});
    });
    await openProgram();
    await page.getByTestId('problem-explain').click();
    await expect(panel.getByTestId('assistant-user')).toHaveCount(1);
    await answered('PROBLEM');
    await close();
    await page.unroute('**/api/v1/overview');

    // Ask the assistant in the editor: the panel opens at its input, and the message carries the draft
    await openProgram();
    await page.getByTestId('program-edit').click();
    const editor = page.getByTestId('program-editor');
    await editor.getByTestId('ed-name').fill(`${name} neu`);
    await editor.getByTestId('editor-ask').click();
    await expect(panel.getByTestId('assistant-text')).toBeFocused();
    await expect(panel.getByTestId('assistant-text')).toHaveValue('');
    await panel.getByTestId('assistant-text').fill('change it');
    await panel.getByTestId('assistant-text').press('Enter');
    await answered('DRAFT');
    await close();
    await editor.getByTestId('editor-cancel').click();
    await page.getByTestId('confirm-discard-yes').click();

    // a new program in the editor: its draft is a new program's
    await page.goto('./');
    await page.getByTestId('program-new').click();
    await editor.getByTestId('ed-name').fill(`${name} 2`);
    await editor.getByTestId('editor-ask').click();
    await panel.getByTestId('assistant-text').fill('what is missing?');
    await panel.getByTestId('assistant-text').press('Enter');
    await answered('NEW-DRAFT');
    await close();
    await editor.getByTestId('editor-cancel').click();
    await page.getByTestId('confirm-discard-yes').click();

    // the empty program list: "Describe what you want" starts the sentence in the input
    await page.route('**/api/v1/overview', async (route) => {
        const res = await route.fetch();
        const body = await res.json();
        body.programs = [];
        await route.fulfill({response: res, json: body});
    });
    await page.goto('./');
    await expect(page.getByTestId('no-programs-ask')).toBeVisible();
    await page.getByTestId('describe-program').click();
    await expect(panel.getByTestId('assistant-text')).toHaveValue('A program that ');
    await panel.getByTestId('assistant-text').press('End');
    await panel.getByTestId('assistant-text').pressSequentially('blinks');
    await panel.getByTestId('assistant-text').press('Enter');
    await answered('DESCRIBED');
    await page.unroute('**/api/v1/overview');

    await reset(request);
    // without a provider the buttons are gone again
    await openProgram();
    await expect(page.getByTestId('program-explain')).toHaveCount(0);
    await request.delete(`api/v1/programs/${key}`, {headers: H});
});

test('notes of the assistant: a line with Undo in the conversation, the list in Settings, edited, deleted, switched off', async ({page, request}, info) => {
    const p = info.project.name;
    await reset(request);
    await configured(request);
    const fact = `Der Flur heißt bei ${p} Diele.`;
    const rules = (forget = '') => [
        {when: 'QQ-remember', reply: {calls: [{name: 'remember', input: {text: fact}}]}},
        {when: 'QQ-forget', reply: {calls: [{name: 'forget', input: {id: forget}}]}},
        {when: 'result:remember', reply: {text: 'Gemerkt.'}},
        {when: 'result:forget', reply: {text: 'Vergessen.'}},
    ];
    await script(request, rules());
    const kept = async () => ((await (await request.get('api/v1/assistant/notes')).json()).notes as {id: string; text: string}[]);

    await openPanel(page);
    const panel = page.getByTestId('assistant');
    let answers = 0;
    const ask = async (text: string) => {
        await panel.getByTestId('assistant-text').fill(text);
        await panel.getByTestId('assistant-text').press('Enter');
        answers++;
        await expect(panel.getByTestId('assistant-answer')).toHaveCount(answers);
        await expect(panel.getByTestId('assistant-send')).toBeVisible();
    };
    // written: a line with Undo; undone, the line says so and keeps its height
    await ask('QQ-remember');
    const line = panel.getByTestId('assistant-note').last();
    await expect(line).toHaveAttribute('data-action', 'remembered');
    await expect(line).toContainText(`Noted: ${fact}`);
    expect((await kept()).map((n) => n.text)).toEqual([fact]);
    const height = (await line.boundingBox())!.height;
    await line.getByTestId('assistant-note-undo').click();
    await expect(line.getByTestId('assistant-note-undone')).toHaveText('Undone');
    expect((await line.boundingBox())!.height).toBe(height);
    expect(await kept()).toEqual([]);
    // forgotten: Undo puts it back
    await ask('QQ-remember again');
    const id = (await kept())[0]!.id;
    await script(request, rules(id));
    await ask('QQ-forget');
    const gone = panel.getByTestId('assistant-note').last();
    await expect(gone).toHaveAttribute('data-action', 'forgot');
    await expect(gone).toContainText(`Forgot: ${fact}`);
    expect(await kept()).toEqual([]);
    await gone.getByTestId('assistant-note-undo').click();
    await expect(gone.getByTestId('assistant-note-undone')).toBeVisible();
    expect((await kept()).map((n) => n.id)).toEqual([id]);

    // Settings lists it: edited (the person's then, the row keeps its height), deleted, all deleted
    await page.goto('./');
    await page.getByRole('tab', {name: 'Settings'}).click();
    const notes = page.getByTestId('assistant-notes');
    await expect(notes.getByTestId('help-assistant-notes')).toHaveAttribute('href', /#assistant-notes$/);
    const row = notes.getByTestId('assistant-noterow');
    await expect(row).toHaveCount(1);
    await expect(row.getByTestId('assistant-note-text')).toHaveText(fact);
    await expect(row.getByTestId('assistant-note-by')).toHaveText('by the assistant');
    await expect(notes.getByTestId('assistant-notes-count')).toHaveText('1 of 40');
    const rowHeight = (await row.boundingBox())!.height;
    await row.getByTestId('assistant-note-edit').click();
    expect((await row.boundingBox())!.height).toBe(rowHeight);
    await row.getByTestId('assistant-note-input').fill('https://example.org');
    await row.getByTestId('assistant-note-save').click();
    await expect(notes.getByTestId('assistant-notes-message')).toContainText('address');
    await row.getByTestId('assistant-note-input').fill(`${fact} Immer.`);
    await row.getByTestId('assistant-note-save').click();
    await expect(row.getByTestId('assistant-note-text')).toHaveText(`${fact} Immer.`);
    await expect(row.getByTestId('assistant-note-by')).toHaveText('written or changed by you');
    expect((await kept())[0]!.text).toBe(`${fact} Immer.`);
    await row.getByTestId('assistant-note-delete').click();
    await expect(notes.getByTestId('assistant-notes-empty')).toBeVisible();
    for (const text of ['Eins.', 'Zwei.']) expect((await request.post('api/v1/assistant/notes', {headers: H, data: {text}})).status()).toBe(201);
    await page.reload();
    await page.getByRole('tab', {name: 'Settings'}).click();
    await expect(row).toHaveCount(2);
    await notes.getByTestId('assistant-notes-clear').click();
    await page.getByTestId('confirm-notes-clear-yes').click();
    await expect(notes.getByTestId('assistant-notes-empty')).toBeVisible();
    expect(await kept()).toEqual([]);

    // switched off: saved, and the assistant gets no note tools
    const section = page.getByTestId('settings-assistant');
    await section.getByTestId('assistant-notes-on').uncheck();
    await section.getByTestId('assistant-general-save').click();
    await expect(section.getByTestId('assistant-general-message')).toHaveText('The settings were saved.');
    expect((await (await request.get('api/v1/assistant/config')).json()).notes).toBe(false);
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
