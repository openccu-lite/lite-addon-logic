import {expect, test, type Locator} from '@playwright/test';

import {goTo} from './nav';

// One ?-icon, one size (task 103, the UI review's G2): the kit's HelpLink draws 20 px wherever it
// stands and right after the heading it explains, its target 24 px with a mouse and 40 px under
// a finger. Touch (G3): under `pointer: coarse` - the phone projects - the kit's controls are
// 36 px, and Logic's own targets (the editor's square buttons, a run's head, a disclosure) 40 px.

const box = async (l: Locator) => (await l.boundingBox())!;

/** Does a press this far from the icon's middle still land on it? */
async function hits(link: Locator, dx: number): Promise<boolean> {
    const b = await box(link);
    return link.evaluate((el, [x, y]) => {
        const at = document.elementFromPoint(x!, y!);
        return at !== null && (at === el || el.contains(at));
    }, [b.x + b.width / 2 + dx, b.y + b.height / 2]);
}

test('every ?-icon is 20 px and stands right after its heading; its target is larger than it', async ({page}, info) => {
    const finger = info.project.name.startsWith('phone');
    for (const where of ['Programs', 'System variables', 'Settings', 'Import', 'History']) {
        await page.goto('./');
        await goTo(page, where);
        const links = page.locator('a[data-testid^="help-"]:visible');
        await expect(links.first()).toBeVisible();
        for (const link of await links.all()) {
            const b = await box(link);
            expect([b.width, b.height], where).toEqual([20, 20]);
        }
        // in a section's head the icon follows the heading, not the far end of the line
        for (const head of await page.locator('.lgc-section-head:has(> h2 + *)').all()) {
            const h2 = await box(head.locator('> h2'));
            const help = head.locator('> h2 + * a[data-testid^="help-"], > h2 + a[data-testid^="help-"]');
            if ((await help.count()) === 0) continue;
            expect((await box(help.first())).x - (h2.x + h2.width), where).toBeLessThanOrEqual(12);
        }
    }
    // the target reaches 12 px (mouse) or 20 px (finger) from the middle, beyond the drawing
    await page.goto('./');
    const first = page.locator('a[data-testid^="help-"]:visible').first();
    expect(await hits(first, finger ? 18 : 11)).toBe(true);
});

test('under a finger the editor\'s buttons, a list\'s rows and a section\'s controls are targets of their own', async ({page}, info) => {
    test.skip(!info.project.name.startsWith('phone'), 'a mouse keeps the compact measures');
    await page.goto('./');
    await page.getByTestId('program-new').click();
    const editor = page.getByTestId('program-editor');
    await expect(editor).toBeVisible();
    for (const id of ['rule-up']) {
        const b = await box(editor.getByTestId(id).first());
        expect(b.width).toBeGreaterThanOrEqual(40);
        expect(b.height).toBeGreaterThanOrEqual(36);
    }
    for (const button of await editor.locator('button.hmm-button:visible').all()) {
        expect((await box(button)).height).toBeGreaterThanOrEqual(36);
    }
    await page.goto('./');
    await goTo(page, 'History');
    const heads = page.locator('.lgc-run-head');
    if ((await heads.count()) > 0) expect((await box(heads.first())).height).toBeGreaterThanOrEqual(40);
    const summaries = page.locator('summary:visible');
    for (const s of await summaries.all()) expect((await box(s)).height).toBeGreaterThanOrEqual(36);
});

test('with a mouse the editor keeps its compact buttons', async ({page}, info) => {
    test.skip(info.project.name.startsWith('phone'), 'the phone projects are touch');
    await page.goto('./');
    await page.getByTestId('program-new').click();
    const editor = page.getByTestId('program-editor');
    await expect(editor).toBeVisible();
    const b = await box(editor.getByTestId('rule-up').first());
    expect(b.height).toBe(24);
    expect(b.width).toBeLessThan(40);
});
