import {expect, test, type Locator, type Page} from '@playwright/test';
import {goTo} from './nav';

// The lists in a narrow window (task 100): beside the open navigation a desktop's 1280 px, or
// 1024 px in German, leave the lists too little room for every column. Then the columns with the
// highest `priority` drop out - the description first - instead of the list scrolling sideways,
// and the last column (the switch, the buttons) is whole. The column filters are behind a button
// in the band. On a phone every row is a card of two lines. A click on a row opens its program or
// its variable. Against the third daemon (e2e/table-seed), whose names are far too long.

const BASE = 'http://127.0.0.1:18303/addons/logic/';
test.use({baseURL: BASE});

/** The columns a list shows, by key. */
const shown = (table: Locator) => table.locator('.hmm-table-head .hmm-th').evaluateAll((ths) => ths.map((th) => th.getAttribute('data-column-key') ?? ''));

/** Nothing scrolls sideways - neither the page nor the list - and the last cell of every row ends inside the list. */
async function fits(page: Page, table: Locator) {
    const m = await table.evaluate((root) => {
        const body = root.querySelector<HTMLElement>('.hmm-table-body')!;
        const right = root.getBoundingClientRect().right;
        const out = [...root.querySelectorAll<HTMLElement>('.hmm-tr')]
            .map((row) => [...row.children].filter((c) => c.getBoundingClientRect().width > 0).at(-1)!)
            .filter((cell) => cell.getBoundingClientRect().right > right + 0.5)
            .map((cell) => cell.closest<HTMLElement>('.hmm-tr')!.dataset.rowId);
        return {body: [body.scrollWidth, body.clientWidth], page: [document.documentElement.scrollWidth, document.documentElement.clientWidth], out};
    });
    expect(m.body[0], 'the list scrolls sideways').toBeLessThanOrEqual(m.body[1]!);
    expect(m.page[0], 'the page scrolls sideways').toBeLessThanOrEqual(m.page[1]!);
    expect(m.out, 'rows whose last cell is cut').toEqual([]);
}

async function open(page: Page, tab: 'programs' | 'variables'): Promise<Locator> {
    await page.goto(`./#/${tab}`);
    const table = page.getByTestId(tab === 'programs' ? 'program-list' : 'variable-list');
    await expect(table.locator('.hmm-tr').first()).toBeVisible();
    if (tab === 'programs') await page.getByTestId('show-internal').check();
    return table;
}

test.describe('a desktop window', () => {
    test.beforeEach(({}, info) => test.skip(info.project.name.startsWith('phone'), 'a phone\'s lists are cards (below)'));

    for (const [width, locale] of [[1280, 'en-GB'], [1280, 'de-DE'], [1024, 'de-DE']] as const) {
        test.describe(`${width} px, ${locale}`, () => {
            test.use({viewport: {width, height: 800}, locale});
            test('the columns that do not fit drop out, the switch and the buttons stay whole', async ({page}) => {
                const programs = await open(page, 'programs');
                const p = await shown(programs);
                expect(p).not.toContain('note');
                expect(p).toEqual(expect.arrayContaining(['state', 'name', 'triggers', 'active']));
                expect(p.at(-1)).toBe('active');
                await fits(page, programs);
                // the description is still in the name's tooltip
                await expect(page.getByTestId('program-lang').getByTestId('program-open')).toHaveAttribute('title', /\nDiese Beschreibung ist absichtlich so lang/);

                await goTo(page, locale === 'de-DE' ? 'Systemvariablen' : 'System variables');
                const variables = page.getByTestId('variable-list');
                await expect(variables.locator('.hmm-tr').first()).toBeVisible();
                const v = await shown(variables);
                expect(v).not.toContain('note');
                expect(v).not.toContain('time');
                expect(v).toEqual(expect.arrayContaining(['name', 'value', 'actions']));
                await fits(page, variables);
                await expect(page.getByTestId('variable-lange-zahl').getByTestId('variable-delete')).toBeInViewport({ratio: 1});

                // the schedule (a fixed table of its own) leaves out what can be missed
                await page.goto('./#/schedule');
                await expect(page.getByTestId('page-schedule')).toBeVisible();
                const wrap = page.locator('.lgc-tablewrap:has([data-testid="schedule-list"])');
                if (await wrap.count()) expect(await wrap.evaluate((el) => el.scrollWidth <= el.clientWidth)).toBe(true);
            });
        });
    }

    test('beside the assistant\'s panel the list keeps what it can and still does not scroll sideways', async ({page}) => {
        const programs = await open(page, 'programs');
        // (the panel itself is the assistant spec's; here a box of its width beside the page will do)
        await page.evaluate(() => {
            const beside = document.querySelector<HTMLElement>('.lgc-beside')!;
            const panel = document.createElement('div');
            panel.style.cssText = 'flex: none; width: 400px';
            beside.append(panel);
        });
        await expect.poll(() => shown(programs)).not.toContain('last');
        await fits(page, programs);
    });

    test('the column filters are behind a button; a filter in the address opens them', async ({page}) => {
        const variables = await open(page, 'variables');
        const toggle = page.getByTestId('variable-list-filter-toggle');
        await expect(variables.locator('.hmm-table-filters')).toHaveCount(0);
        await toggle.click();
        await variables.locator('[data-filter-key="name"]').fill('sun');
        await expect(variables.locator('.hmm-tr')).toHaveCount(2);
        expect(await page.evaluate(() => decodeURIComponent(location.hash))).toBe('#/variables?f.name=sun');
        // closed again, the filter stays and the button says so
        await toggle.click();
        await expect(variables.locator('.hmm-table-filters')).toHaveCount(0);
        await expect(variables.locator('.hmm-tr')).toHaveCount(2);
        await expect(variables.locator('.hmm-table-filter-set')).toHaveCount(1);
        // a reload opens them, with the filter in its field
        await page.reload();
        await expect(variables.locator('[data-filter-key="name"]')).toHaveValue('sun');
    });

    test('a click anywhere on a row opens it; its controls do what they do', async ({page}) => {
        const programs = await open(page, 'programs');
        await page.getByTestId('program-kurz').locator('.hmm-td[data-column-key="triggers"]').click();
        await expect(page.getByTestId('program-detail')).toBeVisible();
        expect(await page.evaluate(() => location.hash)).toBe('#/programs/kurz');
        await page.goBack();
        await expect(programs.locator('.hmm-tr').first()).toBeVisible();

        const variables = await open(page, 'variables');
        // the value's field takes the click; the row's type opens the dialog
        await page.getByTestId('variable-lange-zahl').getByTestId('value').click();
        await expect(page.getByTestId('variable-dialog')).toHaveCount(0);
        await page.getByTestId('variable-lange-zahl').locator('.hmm-td[data-column-key="type"]').click();
        await expect(page.getByTestId('variable-dialog')).toBeVisible();
        expect(await page.evaluate(() => location.hash)).toBe('#/variables/lange-zahl');
        await page.keyboard.press('Escape');
        await expect(page.getByTestId('variable-dialog')).toHaveCount(0);
        // a system value has no dialog
        await page.getByTestId('variable-sun-azimuth').locator('.hmm-td[data-column-key="type"]').click();
        await expect(page.getByTestId('variable-dialog')).toHaveCount(0);
        await expect(variables).toBeVisible();
    });
});

test.describe('a phone', () => {
    test.beforeEach(({}, info) => test.skip(!info.project.name.startsWith('phone'), 'the cards are a phone\'s'));

    for (const locale of ['en-GB', 'de-DE'] as const) {
        test.describe(locale, () => {
            test.use({locale});
            test('every row is a card of two lines, of one height', async ({page}) => {
                const programs = await open(page, 'programs');
                await expect(programs.locator('.hmm-table-head')).toBeHidden();
                await expect(page.getByTestId('program-list-filter-toggle')).toHaveCount(0);
                await expect(page.getByTestId('program-list-search')).toBeVisible();
                const cards = programs.locator('.hmm-tr-card');
                await expect(cards).toHaveCount(5);
                const heights = await cards.evaluateAll((rows) => rows.map((r) => Math.round(r.getBoundingClientRect().height)));
                expect(new Set(heights).size).toBe(1);
                expect(heights[0]).toBeGreaterThanOrEqual(56);
                await fits(page, programs);
                // a program's card: the name and the switch, then what triggers it; a pill only for what needs attention
                const long = page.getByTestId('program-lang');
                await expect(long.getByTestId('program-open')).toBeVisible();
                await expect(long.getByTestId('program-active')).toBeVisible();
                await expect(long.getByTestId('program-card-line')).toHaveAttribute('title', /Regen/);
                await expect(long.getByTestId('program-state')).toHaveCount(0);
                await expect(page.getByTestId('program-skript').getByTestId('program-state')).toBeVisible();
                // the card opens the program
                await page.getByTestId('program-kurz').getByTestId('program-card-line').click();
                await expect(page.getByTestId('program-detail')).toBeVisible();

                const variables = await open(page, 'variables');
                await expect(variables.locator('.hmm-table-head')).toBeHidden();
                await fits(page, variables);
                const zahl = page.getByTestId('variable-lange-zahl');
                await expect(zahl.getByTestId('value')).toBeVisible();
                await expect(zahl.getByTestId('variable-edit')).toBeInViewport({ratio: 1});
                await expect(zahl.getByTestId('variable-delete')).toBeInViewport({ratio: 1});
                await expect(zahl.getByTestId('variable-card-line')).toHaveText(/^(Number|Zahl) · /);
                await zahl.getByTestId('variable-card-line').click();
                await expect(page.getByTestId('variable-dialog')).toBeVisible();
            });
        });
    }
});
