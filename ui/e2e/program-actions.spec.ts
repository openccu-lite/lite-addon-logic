import {expect, test, type Page} from '@playwright/test';

// The program page's action row (task 99): Edit, Run ▾ (evaluate, the first "Then", dry run),
// Explain where the assistant is set up, More ▾ (source, copy, versions, delete in red). It wraps
// instead of squeezing its buttons: at 768 px, at a phone's width and in German nothing is cut off
// and no label breaks. Every project makes a program of its own name and removes it again.

const H = {'X-CCU-Addon-Request': '1'};

async function open(page: Page, name: string, key: string) {
    await page.goto('./');
    await page.getByTestId('program-list-search').fill(name);
    await page.getByTestId(`program-${key}`).getByTestId('program-open').click();
    await expect(page.getByTestId('program-name')).toHaveText(name);
}

/** Every control of the row is inside the window and one line high. */
async function fits(page: Page) {
    const row = page.getByTestId('program-actions');
    const width = await page.evaluate(() => document.documentElement.clientWidth);
    for (const b of await row.locator(':scope > button, :scope > .lgc-menu > button').all()) {
        const box = (await b.boundingBox())!;
        expect(box.x).toBeGreaterThanOrEqual(0);
        expect(box.x + box.width).toBeLessThanOrEqual(width + 0.5);
        expect(box.height).toBeLessThan(40);
    }
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth)).toBe(true);
}

for (const locale of ['en-GB', 'de-DE']) {
    test.describe(locale, () => {
        test.use({locale});
        test('the action row: Edit, Run and More, wrapped at 768 px and on the phone', async ({page, request}, info) => {
            const p = `${info.project.name}-${locale}`;
            const name = `Knöpfe ${p}`;
            const res = await request.post('api/v1/programs', {headers: H, data: {program: {name, active: false, visible: true, operable: true, rules: [{when: {op: 'all', groups: []}, then: []}]}}});
            expect(res.status()).toBe(201);
            const made = (await res.json()).program.key as string;
            const de = locale === 'de-DE';
            try {
                if (!info.project.name.startsWith('phone')) await page.setViewportSize({width: 768, height: 900});
                await open(page, name, made);
                await expect(page.getByTestId('program-edit')).toHaveText(de ? 'Bearbeiten' : 'Edit');
                await expect(page.getByTestId('program-run-menu')).toHaveText(de ? 'Ausführen ▾' : 'Run ▾');
                await expect(page.getByTestId('program-more-menu')).toHaveText(de ? 'Mehr ▾' : 'More ▾');
                // what used to stand in the row is in the menus
                for (const id of ['run-check', 'program-copy', 'program-delete']) await expect(page.getByTestId(id)).toHaveCount(0);
                await fits(page);

                // Run ▾: three entries; Escape closes it
                const run = page.getByTestId('program-run-menu');
                await run.click();
                await expect(run).toHaveAttribute('aria-expanded', 'true');
                await expect(page.getByTestId('program-run-menu-list').getByRole('menuitem')).toHaveText(
                    de ? ['Jetzt prüfen', 'Erstes „Dann“ ausführen', 'Probelauf…'] : ['Evaluate now', 'Run the first "Then"', 'Dry run…'],
                );
                await expect(page.getByTestId('run-check')).toBeFocused();
                await page.keyboard.press('ArrowDown');
                await expect(page.getByTestId('run-then')).toBeFocused();
                await page.keyboard.press('Escape');
                await expect(page.getByTestId('program-run-menu-list')).toHaveCount(0);
                await expect(run).toHaveAttribute('aria-expanded', 'false');

                // More ▾: source, copy, versions and Delete in red; a click outside closes it
                await page.getByTestId('program-more-menu').click();
                const list = page.getByTestId('program-more-menu-list');
                await expect(list.getByRole('menuitem')).toHaveText(de ? ['Quelltext', 'Kopieren', 'Versionen…', 'Löschen…'] : ['Source', 'Copy', 'Versions…', 'Delete…']);
                const box = (await list.boundingBox())!;
                expect(box.x + box.width).toBeLessThanOrEqual(await page.evaluate(() => document.documentElement.clientWidth) + 0.5);
                const red = await page.getByTestId('program-delete').evaluate((e) => getComputedStyle(e).color);
                const plain = await page.getByTestId('program-copy').evaluate((e) => getComputedStyle(e).color);
                expect(red).not.toBe(plain);
                await page.getByTestId('program-name').click();
                await expect(list).toHaveCount(0);

                // the question's red button is the kit's: in the dark theme dark text on the light red (contrast)
                await page.getByTestId('program-more-menu').click();
                await page.getByTestId('program-delete').click();
                const yes = page.getByTestId('confirm-program-delete-yes');
                await expect(yes).toHaveClass(/hmm-button-danger/);
                const [fg, bg] = await yes.evaluate((e) => [getComputedStyle(e).color, getComputedStyle(e).backgroundColor]);
                const lum = (c: string) => {
                    const [r, g, b] = (c.match(/\d+(\.\d+)?/g) ?? []).slice(0, 3).map((v) => Number(v) / 255).map((v) => (v <= 0.03928 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4));
                    return 0.2126 * r! + 0.7152 * g! + 0.0722 * b!;
                };
                const [hi, lo] = [lum(fg), lum(bg)].sort((a, b) => b - a);
                expect((hi! + 0.05) / (lo! + 0.05)).toBeGreaterThanOrEqual(4.5);
                await page.getByTestId('confirm-program-delete-no').click();

                // a choice does what the button did: the first "Then" runs
                await run.click();
                await page.getByTestId('run-then').click();
                await expect(page.getByTestId('program-run-menu-list')).toHaveCount(0);

                // a wide window is used: "More" stays in the row with the other actions, and what the
                // program looks at and its history stand beside the rules, not under them
                if (!info.project.name.startsWith('phone')) {
                    const box = async (id: string) => (await page.getByTestId(id).boundingBox())!;
                    for (const width of [1280, 1920, 3800]) {
                        await page.setViewportSize({width, height: 1000});
                        const [runBox, more, rule, looks, history] = [await box('program-run-menu'), await box('program-more-menu'), await box('rule-0'), await box('program-triggers'), await box('program-history')];
                        expect(more.y).toBe(runBox.y);
                        // (Explain and its "?" may stand between them)
                        expect(more.x - (runBox.x + runBox.width)).toBeLessThan(260);
                        if (width === 1280) {
                            expect(looks.y).toBeGreaterThan(rule.y + rule.height);
                            expect(looks.x).toBe(rule.x);
                        } else {
                            expect(Math.round(looks.y)).toBe(Math.round(rule.y));
                            expect(looks.x).toBeGreaterThan(rule.x + rule.width);
                            expect(history.x).toBe(looks.x);
                            expect(looks.x + looks.width).toBeLessThanOrEqual(width);
                        }
                    }
                }
            } finally {
                expect((await request.delete(`api/v1/programs/${made}`, {headers: H})).status()).toBe(200);
            }
        });
    });
}
