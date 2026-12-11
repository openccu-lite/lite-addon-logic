import {expect, test} from '@playwright/test';
import {alarmCount, place} from './nav';

// Who may do what with the direct links: the page opens to configure and operate sessions too,
// with the direct links alone; configure changes them, operate sees them (and may set a level);
// everything else of Logic stays administer's. The daemon of e2e/links.spec.ts runs without the
// session check, where a request names the tier it stands for in X-Logic-Dev-Tier.

const BASE = 'http://127.0.0.1:18306/addons/logic/';
const API = BASE + 'api/v1/';
const LINK = 'HmIP-RF/00000000000010:1/00000000000014:2'; // Wandtaster Flur links → Licht Flur
const tier = (t: string) => ({'X-Logic-Dev-Tier': t});
const write = (t: string) => ({...tier(t), 'X-CCU-Addon-Request': '1'});

test.describe('an operate session', () => {
    test.use({baseURL: BASE, extraHTTPHeaders: tier('operate')});

    test('sees the direct links alone, read-only', async ({page}) => {
        await page.goto('./#/programs');
        await expect(page).toHaveURL(/#\/links$/);
        await expect(place(page, 'Direct links')).toHaveCount(1);
        await expect(place(page, 'Programs')).toHaveCount(0);
        await expect(alarmCount(page)).toHaveCount(0);
        await expect(page.getByTestId('links-list')).toBeVisible();
        await expect(page.getByTestId('links-new')).toHaveCount(0);
        await page.locator('.hmm-tr', {has: page.locator(`[data-testid=\"link-open\"][data-link=\"${LINK}\"]`)}).getByTestId('link-open').click();
        await expect(page.getByTestId('link-title')).toHaveText('Wandtaster Flur links → Licht Flur');
        await expect(page.getByTestId('link-readonly')).toBeVisible();
        await expect(page.getByTestId('link-delete')).toHaveCount(0);
        await expect(page.getByTestId('link-apply')).toHaveCount(0);
        // the program on the same channel is named, not offered: the programs are not this session's
        await expect(page.getByTestId('link-programs')).toContainText('Flur nachts aus');
        await expect(page.getByTestId('link-programs').getByRole('button')).toHaveCount(0);
        // a new link asked for by its address says why not
        await page.goto('./#/links/new');
        await expect(page.getByTestId('link-readonly')).toBeVisible();
    });

    test('the routes: links read, a level set, nothing changed, nothing else', async ({request}) => {
        expect((await request.get(API + 'session')).ok()).toBe(true);
        expect(await (await request.get(API + 'session')).json()).toEqual({tier: 'operate', administer: false, can_change: false});
        expect((await request.get(API + 'links')).status()).toBe(200);
        expect((await request.get(API + 'overview')).status()).toBe(403);
        expect((await request.get(API + 'settings')).status()).toBe(403);
        expect((await request.delete(API + 'links/' + LINK, {headers: write('operate')})).status()).toBe(403);
        const plan = {interface: 'HmIP-RF', steps: [{op: 'info', sender: '00000000000010:1', receiver: '00000000000014:2', name: 'x'}]};
        expect((await request.post(API + 'links/apply', {data: plan, headers: write('operate')})).status()).toBe(403);
    });
});

test.describe('a configure session', () => {
    test.use({baseURL: BASE, extraHTTPHeaders: tier('configure')});

    test('sees the direct links alone, and may change them', async ({page}) => {
        await page.goto('./');
        await expect(page).toHaveURL(/#\/links$/);
        await expect(place(page, 'Programs')).toHaveCount(0);
        await expect(page.getByTestId('links-new')).toBeVisible();
        await page.locator('.hmm-tr', {has: page.locator(`[data-testid=\"link-open\"][data-link=\"${LINK}\"]`)}).getByTestId('link-open').click();
        await expect(page.getByTestId('link-name-input')).toBeVisible();
        await expect(page.getByTestId('link-delete')).toBeVisible();
        await expect(page.getByTestId('link-readonly')).toHaveCount(0);
    });

    test('the routes: links changed, the rest refused', async ({request}) => {
        expect(await (await request.get(API + 'session')).json()).toEqual({tier: 'configure', administer: false, can_change: true});
        expect((await request.get(API + 'overview')).status()).toBe(403);
        expect((await request.post(API + 'programs', {data: {}, headers: write('configure')})).status()).toBe(403);
        const link = await (await request.get(API + 'links/' + LINK)).json();
        const name = link.name ?? '';
        const plan = (n: string) => ({interface: 'HmIP-RF', steps: [{op: 'info', sender: '00000000000010:1', receiver: '00000000000014:2', name: n, description: link.description ?? ''}]});
        const done = await request.post(API + 'links/apply', {data: plan('Tiers'), headers: write('configure')});
        expect(done.status()).toBe(200);
        expect((await (await request.get(API + 'links/' + LINK)).json()).name).toBe('Tiers');
        expect((await request.post(API + 'links/apply', {data: plan(name), headers: write('configure')})).status()).toBe(200);
    });
});
