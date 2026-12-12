import {expect, test, type Locator, type Page} from '@playwright/test';
import {goTo} from './nav';

// The lists of programs and system variables are homematic-manager's tables (task 64): the kit's
// DataTable - a band with the list's actions, its search and its count, column labels that sort,
// a row of filters, rows of 30 px under a head that stays. The numbers are the ones measured on
// homematic-manager's device table. What a list shows - sorting, search, column filters - is in
// the address behind the tab, so a reload, a link and the back button show the same rows. Against
// the third daemon (e2e/table-seed); the four projects run it in light and dark, with a mouse and
// under a finger, and the German block in German - all in a window wide enough for every column
// (1600 px). In a narrower one the columns drop out and on a phone the rows are cards (task 100):
// e2e/lists-narrow.spec.ts.

const BASE = 'http://127.0.0.1:18303/addons/logic/';
test.use({baseURL: BASE, viewport: {width: 1600, height: 900}});

const PROGRAM_COLUMNS = ['name', 'state', 'note', 'marks', 'triggers', 'last', 'next'];
const VARIABLE_COLUMNS = ['name', 'note', 'type', 'marks', 'users', 'value', 'time'];

const hash = (page: Page) => page.evaluate(() => decodeURIComponent(location.hash));

/** The keys of the rows as the list shows them, top to bottom. */
const keys = (table: Locator) => table.locator('.hmm-tr').evaluateAll((rows) => rows.map((row) => (row as HTMLElement).dataset.rowId ?? ''));

/** What one column shows, top to bottom. */
const column = (table: Locator, key: string) =>
    table.locator(`.hmm-tr .hmm-td[data-column-key="${key}"]`).evaluateAll((cells) =>
        cells.map((cell) => {
            const field = cell.querySelector<HTMLInputElement | HTMLSelectElement>('input:not([type=checkbox]), select');
            if (field instanceof HTMLSelectElement) return field.selectedOptions[0]?.textContent?.trim() ?? '';
            return (field ? field.value : (cell.textContent ?? '')).trim();
        }),
    );

/**
 * A column's label, brought into the list's box first: at a phone's width the columns need more
 * than the box has, the rows scroll sideways in it and the head follows them - a frame later, when
 * the scroll is reported. So where the label stands is asked of the rows' scroll position and the
 * label's place in its strip, never of where the strip is drawn at the moment (a label read before
 * the head had followed the last scroll looked in place, was moved out a frame later, and the
 * click on it never found it); and the label is handed out once the head has followed.
 */
async function label(table: Locator, key: string): Promise<Locator> {
    const head = table.locator(`.hmm-table-head .hmm-th[data-column-key="${key}"]`);
    await head.evaluate((th) => {
        const body = th.closest('.hmm-table')!.querySelector<HTMLElement>('.hmm-table-body')!;
        const left = th.getBoundingClientRect().left - th.closest('.hmm-table-head')!.getBoundingClientRect().left;
        if (left < body.scrollLeft || left + th.getBoundingClientRect().width > body.scrollLeft + body.clientWidth) body.scrollLeft = left;
    });
    await expect
        .poll(() =>
            head.evaluate((th) => {
                const body = th.closest<HTMLElement>('.hmm-table')!.querySelector<HTMLElement>('.hmm-table-body')!;
                const strip = th.closest<HTMLElement>('.hmm-table-head')!;
                return strip.style.transform === (body.scrollLeft === 0 ? '' : `translateX(${String(-body.scrollLeft)}px)`);
            }),
        )
        .toBe(true);
    return head;
}

/** The column filters' row, opened by its button in the band when it is closed (task 100). */
async function openFilters(table: Locator) {
    if ((await table.locator('.hmm-table-filters').count()) === 0) await table.getByTestId(/-filter-toggle$/).click();
    await expect(table.locator('.hmm-table-filters')).toBeVisible();
}

async function filterField(table: Locator, key: string): Promise<Locator> {
    await openFilters(table);
    await label(table, key);
    return table.locator(`[data-filter-key="${key}"]`);
}

/** Where every column label stands and how wide it is, in the list's own (scrolled) box. */
const headBoxes = (table: Locator) =>
    table.locator('.hmm-table-head .hmm-th').evaluateAll((ths) => {
        const left = ths[0]!.getBoundingClientRect().left;
        return ths.map((th) => [Math.round((th.getBoundingClientRect().left - left) * 10) / 10, Math.round(th.getBoundingClientRect().width * 10) / 10]);
    });

async function openPrograms(page: Page, query = ''): Promise<Locator> {
    await page.goto('./#/programs' + query);
    const table = page.getByTestId('program-list');
    await expect(table.locator('.hmm-tr').first()).toBeVisible();
    return table;
}

async function openVariables(page: Page, query = ''): Promise<Locator> {
    await page.goto('./#/variables' + query);
    const table = page.getByTestId('variable-list');
    await expect(table.locator('.hmm-tr').first()).toBeVisible();
    return table;
}

const german = (a: string, b: string) => a.localeCompare(b, 'de', {numeric: true, sensitivity: 'base'});

test('the lists have homematic-manager\'s measures: band, labels, filter row, rows of 30 px, the kit\'s grounds', async ({page}, info) => {
    const phone = info.project.name.startsWith('phone');
    for (const open of [openPrograms, openVariables]) {
        const table = await open(page);
        await openFilters(table);
        const m = await table.evaluate((root) => {
            const q = (selector: string) => root.querySelector<HTMLElement>(selector)!;
            const css = getComputedStyle(document.documentElement);
            const computed = (value: string) => {
                const probe = document.createElement('span');
                probe.style.color = value;
                document.body.append(probe);
                const colour = getComputedStyle(probe).color;
                probe.remove();
                return colour;
            };
            const token = (name: string) => computed(css.getPropertyValue(name));
            const h = (selector: string) => q(selector).getBoundingClientRect().height;
            const style = (selector: string) => getComputedStyle(q(selector));
            const rows = [...root.querySelectorAll<HTMLElement>('.hmm-tr')];
            return {
                rowToken: css.getPropertyValue('--hmm-row-height').trim(),
                band: h('.hmm-table-band'),
                bandInside: [...q('.hmm-table-band').querySelectorAll<HTMLElement>('input, button, .hmm-table-count, .hmm-table-caption')]
                    .filter((el) => el.getBoundingClientRect().bottom > q('.hmm-table-band').getBoundingClientRect().bottom + 0.5 || el.getBoundingClientRect().right > q('.hmm-table-band').getBoundingClientRect().right + 0.5)
                    .map((el) => el.getAttribute('data-testid') ?? el.textContent),
                head: h('.hmm-table-head'),
                filters: h('.hmm-table-filters'),
                filterField: h('.hmm-tf-input'),
                rows: rows.map((row) => row.getBoundingClientRect().height),
                font: [style('.hmm-tr').fontSize, style('.hmm-th').fontSize, style('.hmm-th').fontWeight],
                cellPadding: [style('.hmm-td').paddingLeft, style('.hmm-td').paddingRight],
                border: [getComputedStyle(root).borderTopWidth, getComputedStyle(root).borderTopColor, token('--hmm-border')],
                headGround: [style('.hmm-table-head').backgroundColor, style('.hmm-table-band').backgroundColor, style('.hmm-table-filters').backgroundColor, token('--hmm-header-bg')],
                rowGround: [style('.hmm-tr').backgroundColor, token('--hmm-row-odd')],
                rowLine: [style('.hmm-tr').borderBottomWidth, style('.hmm-tr').borderBottomColor, token('--hmm-border-muted')],
                hover: token('--hmm-row-hover'),
                box: [root.getBoundingClientRect().left, root.getBoundingClientRect().right],
                main: document.querySelector<HTMLElement>('.lgc-main')!.getBoundingClientRect().left,
                body: [q('.hmm-table-body').scrollWidth, q('.hmm-table-body').clientWidth, q('.hmm-table-body').getBoundingClientRect().bottom],
                page: [document.documentElement.scrollWidth, document.documentElement.clientWidth, document.documentElement.scrollHeight, document.documentElement.clientHeight],
            };
        });
        // the kit's row token, and every row of it
        expect(m.rowToken).toBe('30px');
        // (a finger's rows are 40 px: the kit's coarse-pointer rows)
        expect(new Set(m.rows)).toEqual(new Set([phone ? 40 : 30]));
        // the head: labels 26 px, the filter row 27 px with fields of 20 px; the band 33 px (more
        // lines of it where the window is a phone's)
        // (under a finger the kit makes each of them larger, a target for it)
        if (phone) {
            expect(m.head).toBeGreaterThan(26);
            expect(m.filters).toBeGreaterThan(27);
            expect(m.filterField).toBeGreaterThan(20);
        } else {
            expect(m.head).toBe(26);
            expect(m.filters).toBe(27);
            expect(m.filterField).toBe(20);
        }
        if (phone) expect(m.band).toBeGreaterThanOrEqual(33);
        else expect(m.band).toBe(33);
        // ... and every line of it is in it: the search and the count stand above the labels
        expect(m.bandInside).toEqual([]);
        // the grid's 12 px, labels small and semibold, 6 px at a cell's sides
        expect(m.font).toEqual(['12px', '11px', '600']);
        expect(m.cellPadding).toEqual(['6px', '6px']);
        // a box with the kit's border, the head on the header ground, rows on the row ground with a hairline
        expect(m.border).toEqual(['1px', m.border[2], m.border[2]]);
        expect(new Set(m.headGround).size).toBe(1);
        expect(m.rowGround[0]).toBe(m.rowGround[1]);
        expect(m.rowLine).toEqual(['1px', m.rowLine[2], m.rowLine[2]]);
        // the row under the pointer takes the hover ground
        if (!phone) {
            const row = table.locator('.hmm-tr').nth(1);
            await row.hover({position: {x: 4, y: 4}});
            await expect.poll(() => row.evaluate((el) => getComputedStyle(el).backgroundColor)).toBe(m.hover);
            await page.mouse.move(0, 0);
        }
        // the list keeps the width beside the navigation (the page's 16 px at its sides; these
        // specs run in a wide window in every project) and the page does not scroll; nor does the
        // list sideways, where every column fits
        expect(m.main).toBeGreaterThan(0);
        expect(m.box).toEqual([m.main + 16, m.page[1]! - 16]);
        expect(m.page[0]).toBe(m.page[1]);
        expect(m.page[2]).toBe(m.page[3]);
        expect(m.body[0]).toBe(m.body[1]);
    }
});

test('the head stays while the rows scroll, at any width', async ({page}) => {
    const table = await openVariables(page);
    // make the box shorter than its rows: the body scrolls, the labels do not
    await table.evaluate((root) => ((root.parentElement as HTMLElement).style.cssText = 'flex: none; min-height: 0; height: 200px'));
    const body = table.locator('.hmm-table-body');
    await expect.poll(() => body.evaluate((el) => el.scrollHeight > el.clientHeight)).toBe(true);
    // the rows take nothing from the band: its last line - the search, the count - is above the labels
    const below = await table.locator('.hmm-table-band').evaluate((band) =>
        [...band.querySelectorAll<HTMLElement>('input, button, .hmm-table-count, .hmm-table-caption')]
            .filter((el) => el.getBoundingClientRect().bottom > band.getBoundingClientRect().bottom + 0.5)
            .map((el) => el.getAttribute('data-testid') ?? el.textContent),
    );
    expect(below).toEqual([]);
    const top = await table.locator('.hmm-table-head').evaluate((el) => el.getBoundingClientRect().top);
    const first = (await keys(table))[0];
    await body.evaluate((el) => (el.scrollTop = 150));
    await expect.poll(async () => (await table.locator('.hmm-tr').first().boundingBox())!.y).toBeLessThan(top);
    expect(await table.locator('.hmm-table-head').evaluate((el) => el.getBoundingClientRect().top)).toBe(top);
    expect((await keys(table))[0]).toBe(first);
    // sideways the labels follow their columns
    await body.evaluate((el) => (el.scrollLeft = 40));
    if (await body.evaluate((el) => el.scrollLeft > 0)) {
        // (the head is moved when the scroll is reported: a moment after it)
        await expect
            .poll(async () => {
                const head = await table.locator('.hmm-table-head .hmm-th').first().evaluate((el) => el.getBoundingClientRect().left);
                const cell = await table.locator('.hmm-tr .hmm-td').first().evaluate((el) => el.getBoundingClientRect().left);
                return Math.abs(head - cell);
            })
            .toBeLessThanOrEqual(0.5);
    }
});

for (const [name, open, columns] of [['programs', openPrograms, PROGRAM_COLUMNS], ['variables', openVariables, VARIABLE_COLUMNS]] as const) {
    test(`${name}: every column sorts up, down and back, the address says how, and no column moves`, async ({page}) => {
        const table = await open(page);
        if (name === 'programs') await page.getByTestId('show-internal').check();
        const came = await keys(table);
        expect(came.length).toBeGreaterThanOrEqual(5);
        const boxes = await headBoxes(table);
        for (const key of columns) {
            const head = await label(table, key);
            const button = head.getByRole('button');
            await expect(head).toHaveAttribute('aria-sort', 'none');
            await button.click();
            await expect(head).toHaveAttribute('aria-sort', 'ascending');
            await expect(head.locator('.hmm-th-sort')).toHaveText('▲');
            expect(await hash(page)).toBe(`#/${name}?sort=${key}`);
            const up = await keys(table);
            await button.click();
            await expect(head).toHaveAttribute('aria-sort', 'descending');
            await expect(head.locator('.hmm-th-sort')).toHaveText('▼');
            expect(await hash(page)).toBe(`#/${name}?sort=-${key}`);
            const down = await keys(table);
            // the same rows each time, and the labels where they were
            expect([...up].sort()).toEqual([...came].sort());
            expect([...down].sort()).toEqual([...came].sort());
            expect(await headBoxes(table)).toEqual(boxes);
            await button.click();
            await expect(head).toHaveAttribute('aria-sort', 'none');
            expect(await hash(page)).toBe(`#/${name}`);
            expect(await keys(table)).toEqual(came);
        }
        // one column at a time: sorting by another takes the mark from the first
        await (await label(table, columns[1]!)).getByRole('button').click();
        await (await label(table, columns[0]!)).getByRole('button').click();
        await expect(table.locator('.hmm-th-sort')).toHaveCount(1);
        await expect(await label(table, columns[1]!)).toHaveAttribute('aria-sort', 'none');
        // the columns without a value of their own do not sort
        // (the programs' switch comes first, the variables' actions last)
        const plain = table.locator('.hmm-table-head .hmm-th');
        await expect((name === 'programs' ? plain.first() : plain.last()).getByRole('button')).toHaveCount(0);
    });
}

test('programs sort by name the German way, by state with what needs attention first', async ({page}) => {
    const table = await openPrograms(page);
    await page.getByTestId('show-internal').check();
    const names = await column(table, 'name');
    await (await label(table, 'name')).getByRole('button').click();
    expect(await column(table, 'name')).toEqual([...names].sort(german));
    // "Täglich" stands with the T, after "Programm" - not behind everything
    expect((await column(table, 'name')).at(-1)).toBe('Täglich um halb sieben');
    await (await label(table, 'name')).getByRole('button').click();
    expect(await column(table, 'name')).toEqual([...names].sort(german).reverse());
    // the state: active before inactive; the active ones keep the order they came in
    await (await label(table, 'state')).getByRole('button').click();
    // (an active program shows no pill: only what needs attention has one)
    expect(await column(table, 'state')).toEqual(['', '', '', '', 'inactive']);
    expect((await keys(table)).slice(0, 4)).toEqual((await keys(table)).slice(0, 4).sort((a, b) => names.indexOf(a) - names.indexOf(b)));
    await (await label(table, 'state')).getByRole('button').click();
    expect((await column(table, 'state'))[0]).toBe('inactive');
    // the description: the programs without one last, in both directions
    await (await label(table, 'note')).getByRole('button').click();
    expect((await column(table, 'note')).slice(-2)).toEqual(['–', '–']);
    await (await label(table, 'note')).getByRole('button').click();
    expect((await column(table, 'note')).slice(-2)).toEqual(['–', '–']);
});

test('variables sort by name, by type, by the number of programs and by value', async ({page}) => {
    const table = await openVariables(page);
    const names = await column(table, 'name');
    const came = await keys(table);
    await (await label(table, 'name')).getByRole('button').click();
    expect(await column(table, 'name')).toEqual([...names].sort(german));
    // "Außentemperatur" (ß as ss) right after "Alarm messages", before "Betriebsart"
    expect((await column(table, 'name')).slice(0, 3).map((n) => n.slice(0, 5))).toEqual(['Alarm', 'Außen', 'Betri']);
    // the type: its word in the page's language; equal types keep the order the list came in
    await (await label(table, 'type')).getByRole('button').click();
    const types = await column(table, 'type');
    expect(types).toEqual([...types].sort(german));
    expect(types[0]).toBe('Alarm');
    const numbers = (await keys(table)).filter((_, i) => types[i] === 'Number');
    expect(numbers).toEqual(came.filter((k) => numbers.includes(k)));
    // the number of programs: as numbers, most first when turned
    await (await label(table, 'users')).getByRole('button').click();
    await (await label(table, 'users')).getByRole('button').click();
    const users = (await column(table, 'users')).map(Number);
    expect(users).toEqual([...users].sort((a, b) => b - a));
    expect(users[0]).toBe(3);
    expect((await keys(table))[0]).toBe('regen');
    // the value: a number as a number; what is not known ("–") stays last in both directions
    await (await label(table, 'value')).getByRole('button').click();
    const values = await column(table, 'value');
    expect(values.indexOf('–')).toBeGreaterThan(0);
    expect(values.slice(values.indexOf('–')).every((v) => v === '–')).toBe(true);
    await (await label(table, 'value')).getByRole('button').click();
    const turned = await column(table, 'value');
    expect(turned.slice(turned.indexOf('–')).every((v) => v === '–')).toBe(true);
    expect(turned.indexOf('–')).toBe(values.indexOf('–'));
});

test('the search and the column filters narrow a list, say how many are left, and are cleared together', async ({page}) => {
    const table = await openVariables(page);
    const all = await keys(table);
    const count = page.getByTestId('variable-list-count');
    await expect(count).toHaveText(`${all.length} variables`);
    const boxes = await headBoxes(table);

    // the search: every word somewhere in the row
    const search = page.getByTestId('variable-list-search');
    await search.fill('number system');
    await expect(table.locator('.hmm-tr')).toHaveCount(5);
    await expect(count).toHaveText(`5 of ${all.length} variables`);
    expect(await hash(page)).toBe('#/variables?q=number+system');
    await search.fill('');
    await expect(table.locator('.hmm-tr')).toHaveCount(all.length);
    expect(await hash(page)).toBe('#/variables');

    // a column's own field: "contains"
    await (await filterField(table, 'name')).fill('sun');
    expect(await column(table, 'name')).toEqual(['Sun azimuth', 'Sun elevation']);
    expect(await hash(page)).toBe('#/variables?f.name=sun');
    // the type is a list of choices, and its id is what the address holds
    const type = await filterField(table, 'type');
    await expect(type.locator('option')).toHaveText(['All', 'Boolean', 'Alarm', 'Number', 'Value list', 'String', 'Computed']);
    await type.selectOption('bool');
    await expect(table.locator('.hmm-tr')).toHaveCount(0);
    expect(await hash(page)).toBe('#/variables?f.name=sun&f.type=bool');
    // nothing left: the list says so, keeps its labels where they were, and offers to clear
    await expect(table).toContainText('No variable matches the search.');
    await expect(count).toHaveText(`0 of ${all.length} variables`);
    expect(await headBoxes(table)).toEqual(boxes);
    await search.fill('x');
    await page.getByTestId('variable-list-clear-filter').click();
    expect(await keys(table)).toEqual(all);
    await expect(search).toHaveValue('');
    await expect(await filterField(table, 'name')).toHaveValue('');
    await expect(await filterField(table, 'type')).toHaveValue('');
    expect(await hash(page)).toBe('#/variables');

    // filters and sorting together; the filter of one list is not the other's
    await (await filterField(table, 'type')).selectOption('number');
    await (await label(table, 'name')).getByRole('button').click();
    await (await label(table, 'name')).getByRole('button').click();
    expect(await hash(page)).toBe('#/variables?sort=-name&f.type=number');
    const numbers = await column(table, 'name');
    expect(numbers).toEqual([...numbers].sort(german).reverse());
    expect(await column(table, 'type')).toEqual(numbers.map(() => 'Number'));

    await goTo(page, 'Programs');
    const programs = page.getByTestId('program-list');
    await expect(programs.locator('.hmm-tr').first()).toBeVisible();
    expect(await hash(page)).toBe('#/programs');
    const state = await filterField(programs, 'state');
    await expect(state.locator('option')).toHaveText(['All', 'faulty', 'paused', 'active', 'inactive']);
    await state.selectOption('inactive');
    await expect(programs).toContainText('No program matches the search.');
    await expect(page.getByTestId('program-list-count')).toHaveText('0 of 4 programs');
    await page.getByTestId('show-internal').check();
    expect(await keys(programs)).toEqual(['skript']);
    await expect(page.getByTestId('program-list-count')).toHaveText('1 of 5 programs');
    await page.getByTestId('program-list-search').fill('regen markise');
    await expect(programs.locator('.hmm-tr')).toHaveCount(0);
    await state.selectOption('');
    expect(await keys(programs)).toEqual(['lang']);
    expect(await hash(page)).toBe('#/programs?q=regen+markise');
});

test('a reload, a link, the tabs and the back button keep what a list shows', async ({page}) => {
    // a link opens the list sorted and filtered
    const table = await openVariables(page, '?sort=-name&q=s&f.type=number');
    const want = await keys(table);
    expect(want.length).toBeGreaterThan(1);
    await expect(await label(table, 'name')).toHaveAttribute('aria-sort', 'descending');
    await expect(page.getByTestId('variable-list-search')).toHaveValue('s');
    await expect(await filterField(table, 'type')).toHaveValue('number');
    expect(await column(table, 'type')).toEqual(want.map(() => 'Number'));
    const names = await column(table, 'name');
    expect(names).toEqual([...names].sort(german).reverse());

    // a reload stays
    await page.reload();
    await expect(table.locator('.hmm-tr').first()).toBeVisible();
    expect(await keys(table)).toEqual(want);
    expect(await hash(page)).toBe('#/variables?sort=-name&q=s&f.type=number');

    // typing into a filter is no step of the history ...
    const steps = await page.evaluate(() => history.length);
    await page.getByTestId('variable-list-search').fill('su');
    await page.getByTestId('variable-list-search').fill('sun');
    await (await label(table, 'value')).getByRole('button').click();
    expect(await page.evaluate(() => history.length)).toBe(steps);
    expect(await hash(page)).toBe('#/variables?sort=value&q=sun&f.type=number');
    const sun = await keys(table);

    // ... another tab is one, and the list is as it was when the page comes back to it by the tab
    await goTo(page, 'Programs');
    const programs = page.getByTestId('program-list');
    await expect(programs.locator('.hmm-tr').first()).toBeVisible();
    expect(await hash(page)).toBe('#/programs');
    await (await label(programs, 'name')).getByRole('button').click();
    await page.getByTestId('program-list-search').fill('a');
    const listed = await keys(programs);
    await goTo(page, 'System variables');
    await expect(table.locator('.hmm-tr').first()).toBeVisible();
    expect(await hash(page)).toBe('#/variables?sort=value&q=sun&f.type=number');
    expect(await keys(table)).toEqual(sun);

    // back: the programs as they were listed; a program opened and left again by back: the same list
    await page.goBack();
    await expect(programs.locator('.hmm-tr').first()).toBeVisible();
    expect(await hash(page)).toBe('#/programs?sort=name&q=a');
    expect(await keys(programs)).toEqual(listed);
    await expect(page.getByTestId('program-list-search')).toHaveValue('a');
    await programs.getByTestId('program-open').first().click();
    await expect(page.getByTestId('program-detail')).toBeVisible();
    expect(await hash(page)).toBe(`#/programs/${listed[0]}`);
    await page.goBack();
    await expect(programs.locator('.hmm-tr').first()).toBeVisible();
    expect(await hash(page)).toBe('#/programs?sort=name&q=a');
    expect(await keys(programs)).toEqual(listed);
    await expect(await label(programs, 'name')).toHaveAttribute('aria-sort', 'ascending');
    // back again: the variables, forward: the programs
    await page.goBack();
    await expect(table.locator('.hmm-tr').first()).toBeVisible();
    expect(await keys(table)).toEqual(sun);
    await page.goForward();
    await expect(programs.locator('.hmm-tr').first()).toBeVisible();
    expect(await keys(programs)).toEqual(listed);

    // an address that names a column the list does not have shows the list as it comes
    await page.goto('./#/programs?sort=value&f.type=number');
    await expect(programs.locator('.hmm-tr').first()).toBeVisible();
    await expect(programs.locator('.hmm-th-sort')).toHaveCount(0);
    expect(await hash(page)).toBe('#/programs');
});

test('a double click on a row opens its program; a value is still set in its row, sorted and filtered', async ({page, request}) => {
    const programs = await openPrograms(page, '?sort=-name');
    const first = (await keys(programs))[0]!;
    await programs.locator('.hmm-tr').first().locator('.hmm-td[data-column-key="last"]').dblclick();
    await expect(page.getByTestId('program-detail')).toBeVisible();
    expect(await hash(page)).toBe(`#/programs/${first}`);

    const table = await openVariables(page, '?sort=name&f.type=string');
    expect(await keys(table)).toEqual(['langer-text']);
    const row = page.getByTestId('variable-langer-text');
    const field = row.getByTestId('value');
    const before = await field.inputValue();
    await field.fill('kurz');
    await row.getByTestId('value-set').click();
    await expect.poll(async () => (await (await request.get('api/v1/overview')).json()).variables.find((v: {def: {key: string}}) => v.def.key === 'langer-text').value).toBe('kurz');
    await expect(field).toHaveValue('kurz');
    await expect(row.getByTestId('value-set')).toBeDisabled();
    // the list is still the same one
    expect(await hash(page)).toBe('#/variables?sort=name&f.type=string');
    expect(await keys(table)).toEqual(['langer-text']);
    await field.fill(before);
    await row.getByTestId('value-set').click();
    await expect.poll(async () => (await (await request.get('api/v1/overview')).json()).variables.find((v: {def: {key: string}}) => v.def.key === 'langer-text').value).toBe(before);
    // a system value that is not known is still a dash with its reason, and the hint is under the list
    const sun = page.getByTestId('variable-sun-azimuth').getByTestId('value');
    await page.goto('./#/variables?f.name=sun');
    await expect(sun).toHaveText('–');
    await expect(sun).toHaveAttribute('title', /location/);
    await expect(page.getByTestId('sun-hint')).toBeVisible();
});

test.describe('in German', () => {
    test.use({locale: 'de-DE'});
    test('the lists speak German: labels, filters, counts, what is said when nothing matches', async ({page}) => {
        const table = await openVariables(page);
        const all = (await keys(table)).length;
        await expect(table.locator('.hmm-table-head .hmm-th')).toHaveText(['Name', 'Beschreibung', 'Typ', 'Hinweise', 'Kanal', 'Programme', 'Wert', 'Zuletzt geschrieben', '']);
        await expect(page.getByTestId('variable-list-count')).toHaveText(`${all} Variablen`);
        await expect(page.getByTestId('variable-list-search')).toHaveAttribute('placeholder', 'Suchen…');
        const type = await filterField(table, 'type');
        await expect(type).toHaveAttribute('aria-label', 'Filter: Typ');
        await expect(type.locator('option')).toHaveText(['Alle', 'Logikwert', 'Alarm', 'Zahl', 'Werteliste', 'Zeichenkette', 'Berechnet']);
        // the address is the same in every language
        await type.selectOption({label: 'Zahl'});
        expect(await hash(page)).toBe('#/variables?f.type=number');
        await expect(page.getByTestId('variable-list-count')).toHaveText(new RegExp(`^\\d+ von ${all} Variablen$`));
        // sorted by the German words of the types
        await type.selectOption('');
        await (await label(table, 'type')).getByRole('button').click();
        const types = await column(table, 'type');
        expect(types).toEqual([...types].sort(german));
        await (await filterField(table, 'name')).fill('gibt es nicht');
        await expect(table).toContainText('Keine Variable passt zur Suche.');
        await expect(page.getByTestId('variable-list-clear-filter')).toHaveText('Filter löschen');

        const programs = await openPrograms(page);
        await expect(programs.locator('.hmm-table-head .hmm-th')).toHaveText(['', 'Name', 'Zustand', 'Beschreibung', 'Hinweise', 'Auslöser', 'Letzte Ausführung', 'Nächste Zeit']);
        await expect(page.getByTestId('program-list-count')).toHaveText('4 Programme');
        const state = await filterField(programs, 'state');
        await expect(state.locator('option')).toHaveText(['Alle', 'fehlerhaft', 'pausiert', 'aktiv', 'inaktiv']);
        await state.selectOption('active');
        await expect(page.getByTestId('program-list-count')).toHaveText('4 von 4 Programmen');
        await page.getByTestId('program-list-search').fill('täglich');
        await expect(page.getByTestId('program-list-count')).toHaveText('1 von 4 Programmen');
        expect(await hash(page)).toBe('#/programs?q=täglich&f.state=active');
    });
});
