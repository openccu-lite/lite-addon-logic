import {expect, test, type APIRequestContext, type Page} from '@playwright/test';
import {goTo} from './nav';

// The source editor end to end: a program opened as the text of its file, what is wrong said at
// its line while typing (by the editor itself and by the addon), a save that is a save like any
// other (checked, in the addon's own form, a new version), the versions compared with the text
// in the editor and taken into it, the dry run, the question before changes are thrown away,
// and a program that somebody else saved in the meantime - never written over without a word.
// Every project makes programs of its own name and removes them again.

const H = {'X-CCU-Addon-Request': '1'};
const SHOTS = process.env.LOGIC_SOURCE_SHOTS;

const body = (name: string, note: string, active = false) => ({program: {name, note, active, visible: true, operable: true, rules: [{when: {op: 'all', groups: []}, then: []}]}});
const yaml = (name: string, note: string, more = '') => `name: ${name}\nnote: ${note}\n${more}rules:\n  - when:\n      all: []\n    then: []\n`;

async function make(request: APIRequestContext, name: string, key: string, ...notes: string[]) {
    expect((await request.post('api/v1/programs', {headers: H, data: body(name, notes[0]!)})).status()).toBe(201);
    // (the history is written in the background: each save gets its entry once the one before is listed)
    const count = async () => (await (await request.get(`api/v1/programs/${key}/versions`)).json()).versions.length;
    expect(await count()).toBe(1);
    for (const [i, note] of notes.slice(1).entries()) {
        expect((await request.put(`api/v1/programs/${key}`, {headers: H, data: body(name, note)})).status()).toBe(200);
        expect(await count()).toBe(i + 2);
    }
}

async function open(page: Page, name: string, key: string) {
    await page.goto('./');
    await page.getByTestId('program-list-search').fill(name);
    await page.getByTestId(`program-${key}`).getByTestId('program-open').click();
    await page.getByTestId('program-more-menu').click();
    await page.getByTestId('program-source').click();
    await expect(page.getByTestId('source-text')).toContainText(`name: ${name}`);
}

// the whole text replaced, as a user would: everything selected, the new text typed over it
async function type(page: Page, text: string) {
    await page.getByTestId('source-text').click();
    await page.keyboard.press('ControlOrMeta+a');
    await page.keyboard.insertText(text);
}

const text = (page: Page) => page.getByTestId('source-text').evaluate((el) => [...el.querySelectorAll('.cm-line')].map((l) => l.textContent).join('\n'));
const box = async (page: Page, id: string) => {
    const b = (await page.getByTestId(id).boundingBox())!;
    return [Math.round(b.x), Math.round(b.y), Math.round(b.width), Math.round(b.height)];
};
const fits = (page: Page) => page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth);

test('a program\'s source: checked while typing, saved as a new version, the dry run', async ({page, request}, info) => {
    const p = info.project.name;
    const name = `Quelle ${p}`;
    const key = `quelle-${p}`;
    await make(request, name, key, 'erste Notiz');
    await open(page, name, key);
    const editor = page.getByTestId('source-editor');
    await expect(editor.getByTestId('source-name')).toHaveText(`Source: ${name}`);
    await expect(editor.getByTestId('help-source')).toHaveAttribute('href', /docs\/en\/#source$/);
    expect(await text(page)).toBe(yaml(name, 'erste Notiz'));
    await expect(editor.getByTestId('source-state')).toHaveText('');
    await expect(editor.getByTestId('source-save')).toBeDisabled();
    await expect(editor.getByTestId('source-dry-run')).toBeEnabled();
    await expect(page.getByTestId('source-text')).toHaveAttribute('aria-label', `Source of ${name}`);
    // it is the page's theme: dark letters on a light ground, or the other way round
    const ground = await editor.locator('.cm-editor').evaluate((el) => getComputedStyle(el).backgroundColor.match(/\d+/g)!.slice(0, 3).reduce((a, c) => a + Number(c), 0));
    if (p.endsWith('dark')) expect(ground).toBeLessThan(200);
    else expect(ground).toBeGreaterThan(600);
    expect(await fits(page)).toBe(true);
    const boxes = async () => [await box(page, 'source-save'), await box(page, 'source-close'), await box(page, 'source-dry-run'), await box(page, 'source-state'), await box(page, 'source-host'), await box(page, 'source-tab-versions')];
    const before = await boxes();
    if (SHOTS) await page.screenshot({path: `${SHOTS}/${p}-1-clean.png`});

    // a key there is none of: the addon says it, at its line; the text is not saved, the dry run waits for a save
    await type(page, yaml(name, 'zweite Notiz', 'activ: true\n'));
    await expect(editor.getByTestId('source-state')).toHaveText('not saved');
    await expect(editor.getByTestId('source-problem')).toContainText('Line 3: ');
    await expect(editor.getByTestId('source-problem')).toContainText('activ');
    await expect(editor.locator('.cm-lint-marker-error')).toHaveCount(1);
    await expect(editor.locator('.cm-lintRange-error')).toHaveText('activ: true');
    await expect(editor.getByTestId('source-save')).toBeEnabled();
    await expect(editor.getByTestId('source-dry-run')).toBeDisabled();
    await expect(editor.getByTestId('source-dry-run')).toHaveAttribute('title', /Save first/);
    // nothing moved or changed its size with what the editor says
    expect(await boxes()).toEqual(before);
    if (SHOTS) await page.screenshot({path: `${SHOTS}/${p}-2-problem.png`});
    // a save of it is refused, with the same word
    await editor.getByTestId('source-save').click();
    await expect(editor.getByTestId('source-problem')).toContainText('Line 3: ');
    await expect(editor.getByTestId('source-state')).toHaveText('not saved');
    expect((await (await request.get(`api/v1/programs/${key}/source`)).json()).text).toBe(yaml(name, 'erste Notiz'));
    // the problem's line is the way to it: the cursor goes there
    await page.getByTestId('source-text').click({position: {x: 5, y: 5}});
    await editor.getByTestId('source-problem').click();
    await expect(page.getByTestId('source-text')).toBeFocused();
    await page.keyboard.insertText('#');
    expect((await text(page)).split('\n')[2]).toBe('#activ: true');
    await expect(editor.getByTestId('source-problem')).toHaveCount(0);

    // what is no YAML at all the editor says by itself, before the addon is asked
    await page.route('**/source/check', (route) => route.abort());
    await type(page, `name: ${name}\nrules: {a: [}\n`);
    await expect(editor.getByTestId('source-problem')).toHaveText('Line 2: This is not YAML as the editor reads it.');
    await page.unroute('**/source/check');
    // and the addon then says what it is
    await page.keyboard.insertText(' ');
    await expect(editor.getByTestId('source-problem')).not.toContainText('as the editor reads it');
    await expect(editor.getByTestId('source-problem')).toHaveText(/^Line \d+: /);

    // a text that is a program, written loosely - a comment, another order: saved, it is the addon's form
    await type(page, `# von Hand\nrules:\n  - then: []\n    when:\n      all: []\nnote: "zweite Notiz"\nname: ${name}\n`);
    await expect(editor.getByTestId('source-problem')).toHaveCount(0);
    await editor.getByTestId('source-save').click();
    await expect(editor.getByTestId('source-state')).toHaveText('saved');
    expect(await text(page)).toBe(yaml(name, 'zweite Notiz'));
    await expect(editor.getByTestId('source-save')).toBeDisabled();
    expect(await boxes()).toEqual(before);
    const versions = async () => (await (await request.get(`api/v1/programs/${key}/versions`)).json()).versions;
    expect(await versions()).toHaveLength(2);
    expect((await versions())[0].message).toBe(`Program ${name} changed`);

    // Ctrl+S saves too
    await type(page, yaml(name, 'dritte Notiz'));
    await expect(editor.getByTestId('source-state')).toHaveText('not saved');
    await page.keyboard.press('ControlOrMeta+s');
    await expect(editor.getByTestId('source-state')).toHaveText('saved');
    expect(await versions()).toHaveLength(3);

    // the dry run, of the program as it is saved
    await editor.getByTestId('source-dry-run').click();
    await expect(page.getByTestId('dry-run-dialog')).toContainText(name);
    await expect(page.getByTestId('dry-run-dialog').getByTestId('sim-result')).not.toBeEmpty();
    await page.getByTestId('sim-close').click();

    // closed without changes: the program, as it was saved
    await editor.getByTestId('source-close').click();
    await expect(page.getByTestId('program-note')).toHaveText('dritte Notiz');
    // the rows' editor shows the same program
    await page.getByTestId('program-edit').click();
    await expect(page.getByTestId('program-editor').getByTestId('ed-name')).toHaveValue(name);

    expect((await request.delete(`api/v1/programs/${key}`, {headers: H})).status()).toBe(200);
});

test('the versions beside the text: compared with what is in the editor, and taken into it', async ({page, request}, info) => {
    const p = info.project.name;
    const name = `Stand ${p}`;
    const key = `stand-${p}`;
    await make(request, name, key, 'erste Notiz', 'zweite Notiz');
    await open(page, name, key);
    const editor = page.getByTestId('source-editor');
    await editor.getByTestId('source-tab-versions').click();
    await expect(page.getByTestId('source-host')).toBeHidden();
    const rows = editor.getByTestId('version');
    await expect(rows).toHaveCount(2);
    // the newest version is what the editor holds: nothing to take, no difference
    await expect(editor.getByTestId('version-mode')).toHaveValue('now');
    await expect(editor.getByTestId('version-same')).toHaveText('No difference.');
    await expect(editor.getByTestId('version-take')).toBeDisabled();
    // the first one differs in its note
    await rows.nth(1).click();
    const diff = editor.getByTestId('version-diff');
    await expect(editor.getByTestId('version-stats')).toHaveText('+1 −1 lines');
    await expect(diff.locator('.lgc-diff-del')).toHaveText('-note: erste Notiz');
    await expect(diff.locator('.lgc-diff-add')).toHaveText('+note: zweite Notiz');
    // (and what a version changed is there as in the versions' dialog)
    await editor.getByTestId('version-mode').selectOption('change');
    await expect(diff.locator('.lgc-diff-add').first()).toHaveText(`+name: ${name}`);
    await editor.getByTestId('version-mode').selectOption('now');
    expect(await fits(page)).toBe(true);
    if (SHOTS) await page.screenshot({path: `${SHOTS}/${p}-3-versions.png`});

    // taken into the editor: the text is the version's, and nothing is saved by that
    await editor.getByTestId('version-take').click();
    await expect(page.getByTestId('source-host')).toBeVisible();
    expect(await text(page)).toBe(yaml(name, 'erste Notiz'));
    await expect(editor.getByTestId('source-state')).toHaveText('not saved');
    expect((await (await request.get(`api/v1/programs/${key}/source`)).json()).text).toBe(yaml(name, 'zweite Notiz'));

    // the differences of a text that is being typed: against the newest version
    await type(page, yaml(name, 'meine Notiz'));
    await editor.getByTestId('source-tab-versions').click();
    await expect(diff.locator('.lgc-diff-del')).toHaveText('-note: zweite Notiz');
    await expect(diff.locator('.lgc-diff-add')).toHaveText('+note: meine Notiz');
    // a version taken over a text that is not saved: asked first
    await rows.nth(1).click();
    await editor.getByTestId('version-take').click();
    await expect(page.getByTestId('confirm-take')).toContainText('not saved');
    await page.getByTestId('confirm-take').getByRole('button', {name: 'Cancel'}).click();
    await expect(diff.locator('.lgc-diff-add')).toHaveText('+note: meine Notiz');
    await editor.getByTestId('version-take').click();
    await page.getByTestId('confirm-take-yes').click();
    expect(await text(page)).toBe(yaml(name, 'erste Notiz'));
    // "undo" takes that back
    await page.getByTestId('source-text').click();
    await page.keyboard.press('ControlOrMeta+z');
    expect(await text(page)).toBe(yaml(name, 'meine Notiz'));

    // changes that are not saved: another tab and "Close" both ask first
    await goTo(page, 'System variables');
    const leave = page.getByTestId('confirm-leave');
    await expect(leave).toContainText('not saved yet');
    await leave.getByRole('button', {name: 'Cancel'}).click();
    await expect(leave).toBeHidden();
    await page.evaluate(() => new Promise((done) => requestAnimationFrame(() => setTimeout(done, 50))));
    expect(await text(page)).toBe(yaml(name, 'meine Notiz'));
    await editor.getByTestId('source-close').click();
    await page.getByTestId('confirm-discard').getByRole('button', {name: 'Cancel'}).click();
    await expect(editor).toBeVisible();
    await page.evaluate(() => new Promise((done) => requestAnimationFrame(() => setTimeout(done, 50))));
    await editor.getByTestId('source-close').click();
    await page.getByTestId('confirm-discard-yes').click();
    await expect(page.getByTestId('program-note')).toHaveText('zweite Notiz');
    // (and the page asks nothing any more)
    await goTo(page, 'System variables');
    await expect(page.getByTestId('variable-list')).toBeVisible();

    expect((await request.delete(`api/v1/programs/${key}`, {headers: H})).status()).toBe(200);
});

test('a program somebody else saved in the meantime is not written over without a word', async ({page, request}, info) => {
    const p = info.project.name;
    const name = `Zugleich ${p}`;
    const key = `zugleich-${p}`;
    await make(request, name, key, 'erste Notiz');
    await open(page, name, key);
    const editor = page.getByTestId('source-editor');
    const saved = async () => (await (await request.get(`api/v1/programs/${key}/source`)).json()).text;

    // a text without changes follows what somebody else saves
    expect((await request.put(`api/v1/programs/${key}`, {headers: H, data: body(name, 'von nebenan')})).status()).toBe(200);
    await expect(page.getByTestId('source-text')).toContainText('note: von nebenan');
    await expect(editor.getByTestId('source-state')).toHaveText('');

    // a text with changes stays, and the save of it is held: the question, and nothing written
    await type(page, yaml(name, 'meine Notiz'));
    expect((await request.put(`api/v1/programs/${key}`, {headers: H, data: body(name, 'wieder von nebenan')})).status()).toBe(200);
    await editor.getByTestId('source-save').click();
    const conflict = page.getByTestId('source-conflict');
    await expect(conflict).toBeVisible();
    await expect(conflict).toContainText('Nothing was written');
    expect(await saved()).toBe(yaml(name, 'wieder von nebenan'));
    if (SHOTS) await page.screenshot({path: `${SHOTS}/${p}-4-conflict.png`});
    // compared: what is saved now against the text in the editor
    await conflict.getByTestId('source-conflict-compare').click();
    await expect(conflict).toBeHidden();
    const diff = editor.getByTestId('version-diff');
    await expect(diff.locator('.lgc-diff-del')).toHaveText('-note: wieder von nebenan');
    await expect(diff.locator('.lgc-diff-add')).toHaveText('+note: meine Notiz');
    await expect(editor.getByTestId('source-state')).toHaveText('changed in the meantime');
    expect(await saved()).toBe(yaml(name, 'wieder von nebenan'));
    // saved again, with that in view: now it is written, as a version after the other one
    await editor.getByTestId('source-save').click();
    await expect(editor.getByTestId('source-state')).toHaveText('saved');
    expect(await saved()).toBe(yaml(name, 'meine Notiz'));
    expect((await (await request.get(`api/v1/programs/${key}/versions`)).json()).versions).toHaveLength(4);

    // the other answer: the changes thrown away, the editor holds what is saved
    await editor.getByTestId('source-tab-text').click();
    await type(page, yaml(name, 'noch eine'));
    expect((await request.put(`api/v1/programs/${key}`, {headers: H, data: body(name, 'zum dritten')})).status()).toBe(200);
    // (the page learns of it by itself and says so, before any save)
    await expect(editor.getByTestId('source-state')).toHaveText('changed in the meantime');
    await editor.getByTestId('source-save').click();
    await conflict.getByTestId('source-conflict-discard').click();
    await expect(conflict).toBeHidden();
    expect(await text(page)).toBe(yaml(name, 'zum dritten'));
    await expect(editor.getByTestId('source-state')).toHaveText('');
    await expect(editor.getByTestId('source-save')).toBeDisabled();
    expect(await saved()).toBe(yaml(name, 'zum dritten'));

    // a program that is removed while its source is open: the page leaves the editor
    expect((await request.delete(`api/v1/programs/${key}`, {headers: H})).status()).toBe(200);
    await expect(editor).toHaveCount(0);
    await expect(page.getByTestId('program-detail')).toHaveCount(0);
});

test.describe('in German', () => {
    test.use({locale: 'de-DE'});
    test('the source editor says it in German', async ({page, request}, info) => {
        const name = `Text ${info.project.name}`;
        const key = `text-${info.project.name}`;
        await make(request, name, key, 'erste Notiz');
        await page.goto('./');
        await page.getByTestId('program-list-search').fill(name);
        await page.getByTestId(`program-${key}`).getByTestId('program-open').click();
        await page.getByTestId('program-more-menu').click();
        await expect(page.getByTestId('program-source')).toHaveText('Quelltext');
        await page.getByTestId('program-source').click();
        const editor = page.getByTestId('source-editor');
        await expect(editor.getByTestId('source-name')).toHaveText(`Quelltext: ${name}`);
        await expect(editor.getByTestId('help-source')).toHaveAttribute('href', /docs\/de\/#source$/);
        await expect(editor.getByTestId('source-tab-versions')).toHaveText('Versionen und Unterschiede');
        await type(page, yaml(name, 'andere Notiz', 'activ: true\n'));
        await expect(editor.getByTestId('source-state')).toHaveText('nicht gespeichert');
        await expect(editor.getByTestId('source-problem')).toContainText('Zeile 3: ');
        // the editor's own search speaks German as well
        await page.keyboard.press('ControlOrMeta+f');
        await expect(editor.locator('.cm-search input[name=search]')).toHaveAttribute('placeholder', 'Suchen');
        await page.keyboard.press('Escape');
        await editor.getByTestId('source-tab-versions').click();
        await expect(editor.getByTestId('version-take')).toHaveText('In den Editor übernehmen');
        await editor.getByTestId('source-close').click();
        await page.getByTestId('confirm-discard-yes').click();
        expect((await request.delete(`api/v1/programs/${key}`, {headers: H})).status()).toBe(200);
    });
});
