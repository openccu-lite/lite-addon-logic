import {expect, test, type Page} from '@playwright/test';

// The bar on top of the page is homematic-manager's (task 60): one flat line of the kit's header
// height (36 px) with a hairline under it, the tabs as tall as the bar and lying on the hairline,
// every other item in the middle of the line. Below 1024 px - the width homematic-manager is made
// for - it is two such lines: the name and the page's items, then the tabs, which scroll in
// their strip. The numbers are the ones measured on homematic-manager's bar; the four projects
// run it at desktop and phone width, light and dark, here in both languages.

const BAR = 36;

type Box = {x: number; y: number; w: number; h: number; mid: number};

/** The boxes of the bar and of what stands in it, and how the bar is drawn. */
async function measure(page: Page) {
    return page.evaluate(() => {
        const box = (el: Element) => {
            const r = el.getBoundingClientRect();
            return {x: r.x, y: r.y, w: r.width, h: r.height, mid: r.y + r.height / 2};
        };
        const header = document.querySelector('[data-testid=header]')!;
        const style = getComputedStyle(header);
        const root = getComputedStyle(document.documentElement);
        // (a colour as the browser computes it, to hold the bar's against the kit's token)
        const computed = (value: string) => {
            const probe = document.createElement('span');
            probe.style.color = value;
            document.body.append(probe);
            const colour = getComputedStyle(probe).color;
            probe.remove();
            return colour;
        };
        return {
            header: box(header),
            token: root.getPropertyValue('--hmm-header-height').trim(),
            background: style.backgroundColor,
            wantBackground: computed(root.getPropertyValue('--hmm-header-bg')),
            border: style.borderBottomWidth,
            borderColour: style.borderBottomColor,
            wantBorderColour: computed(root.getPropertyValue('--hmm-border')),
            padding: [style.paddingLeft, style.paddingRight],
            title: box(header.querySelector('h1')!),
            strip: box(header.querySelector('[role=tablist]')!),
            tabs: Array.from(header.querySelectorAll('[role=tab]')).map(box),
            items: Array.from(header.querySelectorAll('[data-testid=header-actions] > *')).map((el) => ({name: el.getAttribute('data-testid') ?? el.className.split(' ')[0], ...box(el)})),
            pageWidth: document.documentElement.scrollWidth,
            windowWidth: document.documentElement.clientWidth,
        };
    });
}

const near = (got: number, want: number, what: string) => expect(Math.abs(got - want), `${what}: ${got}, wanted ${want}`).toBeLessThanOrEqual(0.51);

for (const [locale, settings] of [['en-GB', 'Settings'], ['de-DE', 'Einstellungen']] as const) {
    test.describe(locale, () => {
        test.use({locale});

        test('the bar has homematic-manager\'s height, and everything in it stands in line', async ({page}, info) => {
            const phone = info.project.name.startsWith('phone');
            await page.goto('./');
            await expect(page.getByTestId('page-programs')).toBeVisible();
            await expect(page.getByTestId('version')).toBeVisible();
            const m = await measure(page);

            // the kit's token is the height, and it is homematic-manager's 36 px
            expect(m.token).toBe(`${BAR}px`);
            expect(m.header.y).toBe(0);
            expect(m.header.h).toBe(phone ? 2 * BAR : BAR);
            // drawn like it: the kit's header colour, a hairline under it, 10 px at the sides
            expect(m.background).toBe(m.wantBackground);
            expect(m.border).toBe('1px');
            expect(m.borderColour).toBe(m.wantBorderColour);
            expect(m.padding).toEqual(['10px', '10px']);

            // the tabs are as tall as the bar and end on its lower edge (on the hairline)
            const top = phone ? BAR : 0;
            expect(m.tabs).toHaveLength(8);
            for (const [i, tab] of m.tabs.entries()) {
                near(tab.h, BAR, `the height of tab ${i}`);
                near(tab.y, top, `the top of tab ${i}`);
            }
            near(m.tabs[0].y + m.tabs[0].h, m.header.y + m.header.h, 'the tabs\' lower edge');

            // the name and the page's items: the middle of the line above the hairline (17.5 px,
            // where homematic-manager's buttons stand), the controls 24 px tall
            const middle = (BAR - 1) / 2;
            near(m.title.mid, middle, 'the middle of the name');
            expect(m.items.map((i) => i.name)).toEqual(['alarm-badge', 'version', 'help-overview', 'hmm-theme-switch']);
            for (const item of m.items) near(item.mid, middle, `the middle of ${item.name}`);
            for (const item of m.items.filter((i) => i.name !== 'version')) expect(item.h, `the height of ${item.name}`).toBe(24);
            // ... at the right edge, 10 px from it
            near(m.items[m.items.length - 1].x + m.items[m.items.length - 1].w, m.windowWidth - 10, 'the right edge of the last item');
            near(m.title.x, 10, 'the left edge of the name');

            // nothing reaches out of the window
            expect(m.pageWidth).toBe(m.windowWidth);
            if (!phone) expect(m.strip.x + m.strip.w, 'the tabs end before the items').toBeLessThan(m.items[0].x);
        });

        test('no tab and no item changes its box when another tab is opened', async ({page}, info) => {
            const phone = info.project.name.startsWith('phone');
            await page.goto('./');
            await expect(page.getByTestId('page-programs')).toBeVisible();
            await expect(page.getByTestId('version')).toBeVisible();
            const before = await measure(page);
            // the alarm count keeps its box while there is no alarm: nothing moves when one comes
            await expect(page.getByTestId('alarm-badge')).toBeHidden();
            expect(before.items[0].w).toBeGreaterThanOrEqual(100);

            await page.getByRole('tab', {name: settings, exact: true}).click();
            await expect(page.getByTestId('page-settings')).toBeVisible();
            const after = await measure(page);
            expect(after.header).toEqual(before.header);
            expect(after.items).toEqual(before.items);
            const sizes = (boxes: Box[]) => boxes.map((b) => [b.w, b.h, b.y]);
            expect(sizes(after.tabs)).toEqual(sizes(before.tabs));
            if (!phone) expect(after.tabs).toEqual(before.tabs);
        });

        test('at phone width the tabs scroll in their strip, and the open one is in it', async ({page}, info) => {
            test.skip(!info.project.name.startsWith('phone'), 'the two lines are the phone projects\'');
            // the address names the last tab: it is brought into the strip
            await page.goto('./#/settings');
            await expect(page.getByTestId('page-settings')).toBeVisible();
            const tab = page.getByRole('tab', {name: settings, exact: true});
            // (all but a sub-pixel: the strip's scroll width is whole pixels, the tabs' widths are not)
            await expect(tab).toBeInViewport({ratio: 0.99});
            const m = await measure(page);
            expect(m.pageWidth).toBe(m.windowWidth);
            near(m.strip.x, 10, 'the strip\'s left edge');
            near(m.strip.w, m.windowWidth - 20, 'the strip\'s width');
            // and back to the first one by its key
            await tab.press('ArrowRight');
            await expect(page.getByTestId('page-programs')).toBeVisible();
            await expect(page.getByRole('tab').first()).toBeInViewport({ratio: 1});
        });
    });
}
