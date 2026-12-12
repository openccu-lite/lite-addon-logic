import {expect, test, type Page} from '@playwright/test';

import {footEntry, goTo, place, subTab} from './nav';

// The navigation is occulite-ui's Sidebar (tasks 104 and 109): six places with an icon each -
// Programs, System variables, Direct links, Activity (History, Schedule, Triggers) and Settings
// (with the Import) - and at its foot the guide, the version, the assistant and the theme. It
// folds to a rail of icons (the browser keeps the choice); below 48rem the rail is all that takes
// room and the panel opens over the page as a drawer. Nothing in it, and nothing of the page,
// moves when another place is opened. At 1400, 768 and 390 px, light and dark, de and en.

const RAIL = 44;
const PANEL = 208;

type Box = {x: number; y: number; w: number; h: number};

async function boxes(page: Page) {
    return page.evaluate(() => {
        const box = (el: Element | null): Box | null => {
            if (!el) return null;
            const r = el.getBoundingClientRect();
            return {x: r.x, y: r.y, w: r.width, h: r.height};
        };
        return {
            sidebar: box(document.querySelector('[data-testid=sidebar]')),
            main: box(document.querySelector('.lgc-main')),
            entries: Array.from(document.querySelectorAll('[data-testid=sidebar-nav] [data-nav]')).map((el) => box(el)!),
            pageWidth: document.documentElement.scrollWidth,
            windowWidth: document.documentElement.clientWidth,
        };
    });
}

for (const [locale, w] of [
    ['en-GB', {places: ['Programs', 'System variables', 'Devices', 'Rooms and functions', 'Groups', 'Direct links', 'Activity', 'Settings'], activity: 'Activity', history: 'History', schedule: 'Schedule', triggers: 'Triggers', settings: 'Settings', general: 'General', devices: 'Devices', allDevices: 'All devices', fold: 'Collapse navigation', unfold: 'Expand navigation'}],
    ['de-DE', {places: ['Programme', 'Systemvariablen', 'Geräte', 'Räume und Gewerke', 'Gruppen', 'Verknüpfungen', 'Abläufe', 'Einstellungen'], activity: 'Abläufe', history: 'Verlauf', schedule: 'Zeitplan', triggers: 'Auslöser', settings: 'Einstellungen', general: 'Allgemein', devices: 'Geräte', allDevices: 'Alle Geräte', fold: 'Navigation einklappen', unfold: 'Navigation ausklappen'}],
] as const) {
    test.describe(locale, () => {
        test.use({locale});

        for (const width of [1400, 768, 390]) {
            test(`at ${width} px: eight places beside the page, nothing scrolls sideways, nothing moves between places`, async ({page}) => {
                await page.setViewportSize({width, height: 900});
                await page.goto('./');
                await expect(page.getByTestId('page-programs')).toBeVisible();
                const nav = page.getByTestId('sidebar-nav');
                for (const name of w.places) await expect(place(page, name)).toHaveCount(1);
                await expect(nav.locator('[data-nav]')).toHaveCount(8);
                // what Logic decides first; then the devices, their rooms and functions, their groups
                // and what they do among themselves; then what happened and the settings - three
                // groups, each begun by a line
                expect(await nav.locator('[data-nav]').evaluateAll((es) => es.map((e) => e.getAttribute('data-nav')))).toEqual(['programs', 'variables', 'devices', 'rooms', 'groups', 'links', 'activity', 'settings']);
                expect(await nav.locator('li.hmm-sidebar-separated [data-nav]').evaluateAll((es) => es.map((e) => e.getAttribute('data-nav')))).toEqual(['devices', 'activity']);
                // every place has an icon: the rail shows nothing else
                await expect(nav.locator('[data-nav] svg')).toHaveCount(8);
                await expect(footEntry(page, 'help')).toBeVisible();
                const before = await boxes(page);
                expect(before.pageWidth).toBe(before.windowWidth);
                // below 48rem only the rail takes room; above it the open panel
                expect(before.sidebar!.w).toBe(width <= 768 ? RAIL : PANEL);
                expect(before.main!.x).toBe(before.sidebar!.w);
                expect(before.main!.w).toBe(width - before.sidebar!.w);
                if (width > 768) await expect(footEntry(page, 'version')).toContainText('Version');

                await goTo(page, w.settings);
                await expect(page.getByTestId('page-settings')).toBeVisible();
                await expect(place(page, w.settings)).toHaveAttribute('aria-current', 'page');
                const after = await boxes(page);
                expect(after).toEqual(before);
            });
        }

        test('Activity holds History, Schedule and Triggers, Settings the Import; a place opens where it was left', async ({page}) => {
            await page.goto('./');
            await place(page, w.activity).click();
            await expect(page.getByTestId('page-history')).toBeVisible();
            await expect(page).toHaveURL(/#\/history$/);
            await expect(page.getByTestId('subtabs').getByRole('tab')).toHaveText([w.history, w.schedule, w.triggers]);
            await subTab(page, w.triggers).click();
            await expect(page.getByTestId('page-triggers')).toBeVisible();
            await expect(place(page, w.activity)).toHaveAttribute('aria-current', 'page');
            await place(page, w.settings).click();
            await expect(page.getByTestId('page-settings')).toBeVisible();
            await expect(page.getByTestId('subtabs').getByRole('tab')).toHaveText([w.general, 'Import']);
            await subTab(page, 'Import').click();
            await expect(page.getByTestId('page-import')).toBeVisible();
            await expect(place(page, w.settings)).toHaveAttribute('aria-current', 'page');
            // back to Activity: the Triggers again, and to Settings: the Import
            await place(page, w.activity).click();
            await expect(page.getByTestId('page-triggers')).toBeVisible();
            await place(page, w.settings).click();
            await expect(page.getByTestId('page-import')).toBeVisible();
            // the places that have no second row show none
            await place(page, w.places[0]).click();
            await expect(page.getByTestId('page-programs')).toBeVisible();
            await expect(page.getByTestId('subtabs')).toHaveCount(0);
        });

        test('every place has the same head, and what it shows begins on the same line', async ({page}) => {
            await page.goto('./');
            await expect(page.getByTestId('page-programs')).toBeVisible();
            const head = () => page.getByTestId('page-head').boundingBox();
            const first = await head();
            expect(first!.height).toBe(48);
            const starts: number[] = [];
            for (const name of w.places) {
                await place(page, name).click();
                await expect(page.getByTestId('page-title')).toHaveText(name);
                // the head keeps its box in every place, with or without tabs
                expect(await head()).toEqual(first);
                starts.push(await page.locator('main.lgc-page').evaluate((m) => Math.round(m.getBoundingClientRect().top)));
            }
            expect(new Set(starts).size).toBe(1);
            // the two big lists start on the same line (they did not: the variables' stood lower)
            const top = async (id: string) => Math.round((await page.getByTestId(id).boundingBox())!.y);
            await place(page, w.places[0]).click();
            const programs = await page.getByTestId('page-programs').locator('.lgc-tablepage > *').first().boundingBox();
            await place(page, w.places[1]).click();
            await expect(page.getByTestId('variable-list')).toBeVisible();
            expect(await top('variable-list')).toBe(Math.round(programs!.y));
            // the devices' tabs stand in the head: the list, and the firmware
            await place(page, w.devices).click();
            await expect(page.getByTestId('subtabs').getByRole('tab')).toHaveText([w.allDevices, 'Firmware']);
            await subTab(page, 'Firmware').click();
            await expect(page).toHaveURL(/#\/devices\/firmware$/);
            await expect(page.getByTestId('firmware')).toBeVisible();
            await expect(subTab(page, 'Firmware')).toHaveAttribute('aria-selected', 'true');
            await subTab(page, w.allDevices).click();
            await expect(page).toHaveURL(/#\/devices$/);
            await expect(page.getByTestId('devices')).toBeVisible();
        });

        test('folds to a rail of icons, the page takes the room, and a reload keeps it folded', async ({page}, info) => {
            test.skip(info.project.name.startsWith('phone'), 'a phone shows the rail anyway');
            await page.goto('./');
            await expect(page.getByTestId('page-programs')).toBeVisible();
            await page.getByRole('button', {name: w.fold}).click();
            let m = await boxes(page);
            expect(m.sidebar!.w).toBe(RAIL);
            expect(m.main!.x).toBe(RAIL);
            for (const name of w.places) await expect(place(page, name)).toHaveCount(1);
            await page.reload();
            await expect(page.getByTestId('page-programs')).toBeVisible();
            m = await boxes(page);
            expect(m.sidebar!.w).toBe(RAIL);
            await page.getByRole('button', {name: w.unfold}).click();
            m = await boxes(page);
            expect(m.sidebar!.w).toBe(PANEL);
            await page.reload();
            await expect(page.getByTestId('page-programs')).toBeVisible();
            expect((await boxes(page)).sidebar!.w).toBe(PANEL);
        });

        test('at phone width the panel opens over the page as a drawer, and a choice closes it', async ({page}, info) => {
            test.skip(!info.project.name.startsWith('phone'), 'the drawer is the phone projects\'');
            await page.goto('./');
            await expect(page.getByTestId('page-programs')).toBeVisible();
            const before = await boxes(page);
            await page.getByRole('button', {name: w.unfold}).click();
            await expect(page.getByTestId('sidebar-scrim')).toBeVisible();
            // the page keeps its box under the drawer
            const open = await boxes(page);
            expect(open.main).toEqual(before.main);
            await expect(footEntry(page, 'version')).toContainText('Version');
            await place(page, w.places[1]).click();
            await expect(page.getByTestId('page-variables')).toBeVisible();
            await expect(page.getByTestId('sidebar-scrim')).toHaveCount(0);
            expect((await boxes(page)).main).toEqual(before.main);
        });
    });
}
