import {expect, test, type Page} from '@playwright/test';

// The new link's pickers: on a wide screen a table of the sender's and of the receivers'
// channels - name, address, device type, channel type - each column filtered and sorted, a chosen
// receiver's row marked; on a phone a list under the search. The central unit's virtual keys stay
// behind the expert view. On the daemon of e2e/links.spec.ts (hm-simulator's lab devices).

const BASE = 'http://127.0.0.1:18306/addons/logic/';
test.use({baseURL: BASE});

const SENDER = '00000000000010:2'; // Wandtaster Flur rechts
const phone = (page: Page) => (page.viewportSize()?.width ?? 1000) < 640;
const senderNames = (page: Page) => page.getByTestId('link-new-sender-option').allTextContents();

test('the sender: a table to filter and sort on a wide screen, a list on a phone', async ({page}) => {
    await page.goto('./#/links/new');
    await expect(page.getByTestId('link-new-sender-option').first()).toBeVisible();
    const all = (await senderNames(page)).length;
    expect(all).toBeGreaterThan(10);
    // the central unit's virtual keys are not offered
    await expect(page.locator('[data-testid="link-new-sender-option"][data-address^="HmIP-RF/HmIP-RCV-1:"]')).toHaveCount(0);
    if (phone(page)) {
        await expect(page.getByTestId('link-new-sender-table')).toHaveCount(0);
        await expect(page.locator('[data-testid="link-new-senders"].lgc-pick-list')).toBeVisible();
        await page.getByTestId('link-new-sender-search').fill('Flur');
        await expect(page.getByTestId('link-new-sender-option')).toHaveText(['Wandtaster Flur links', 'Wandtaster Flur rechts']);
    } else {
        const table = page.getByTestId('link-new-sender-table');
        await expect(table.locator('.hmm-table-head .hmm-th')).toHaveText(['', 'Name', 'Address', 'Device type', 'Channel type']);
        // each column filters by itself
        await table.locator('[data-filter-key="device_type"]').fill('WRC2');
        await expect(page.getByTestId('link-new-sender-option')).toHaveCount(6);
        await table.locator('[data-filter-key="name"]').fill('Flur');
        await expect(page.getByTestId('link-new-sender-option')).toHaveText(['Wandtaster Flur links', 'Wandtaster Flur rechts']);
        // ... and sorts
        const head = table.locator('.hmm-table-head .hmm-th[data-column-key="name"]');
        await head.getByRole('button').click();
        await expect(head).toHaveAttribute('aria-sort', 'ascending');
        await head.getByRole('button').click();
        await expect(head).toHaveAttribute('aria-sort', 'descending');
        await expect(page.getByTestId('link-new-sender-option')).toHaveText(['Wandtaster Flur rechts', 'Wandtaster Flur links']);
        await table.locator('[data-filter-key="name"]').fill('');
        await table.locator('[data-filter-key="device_type"]').fill('');
        await table.locator('[data-filter-key="address"]').fill('13:1');
        // (still sorted by name, descending)
        await expect(page.getByTestId('link-new-sender-option')).toHaveText(['00000000000013:16', '00000000000013:15', '00000000000013:14', '00000000000013:13', '00000000000013:12', '00000000000013:11', '00000000000013:10', '00000000000013:1']);
        await table.locator('[data-filter-key="address"]').fill('');
        await table.locator('[data-filter-key="type"]').fill('SHUTTER');
        await expect(page.getByTestId('link-new-sender-option')).toHaveText(['LAB0000003:1']);
        await table.locator('[data-filter-key="type"]').fill('');
        // the search above narrows the table as well
        await page.getByTestId('link-new-sender-search').fill('Wohnzimmer');
        await expect(page.getByTestId('link-new-sender-option')).not.toHaveCount(all);
        await page.getByTestId('link-new-sender-search').fill('');
    }
    await page.locator(`[data-testid="link-new-sender-option"][data-address="HmIP-RF/${SENDER}"]`).click();
    await expect(page.getByTestId('link-new-sender')).toContainText('Wandtaster Flur rechts');
});

test('the receivers: a table with a checkbox column, the chosen rows marked', async ({page}) => {
    await page.goto(`./#/links/new?sender=HmIP-RF%2F${encodeURIComponent(SENDER)}`);
    const box = (address: string) => page.locator(`[data-testid="link-new-receiver"][data-address="${address}"]`);
    await expect(box('00000000000006:3')).toBeVisible();
    if (phone(page)) {
        await expect(page.getByTestId('link-new-receiver-table')).toHaveCount(0);
        await box('00000000000006:3').check();
        await expect(box('00000000000006:3')).toBeChecked();
        return;
    }
    const table = page.getByTestId('link-new-receiver-table');
    await expect(table.locator('.hmm-table-head .hmm-th')).toHaveText(['', 'Name', 'Address', 'Device type', 'Channel type']);
    await table.locator('[data-filter-key="type"]').fill('DIMMER');
    await expect(page.getByTestId('link-new-receiver')).toHaveCount(3);
    await box('00000000000006:4').check();
    await expect(page).toHaveURL(/receiver=HmIP-RF%2F00000000000006%3A4/);
    const row = table.locator('.hmm-tr', {has: box('00000000000006:4')});
    await expect(row).toHaveClass(/lgc-picked/);
    await box('00000000000006:5').check();
    await expect(table.locator('.hmm-tr.lgc-picked')).toHaveCount(2);
    // a receiver of another type cannot join; the chosen ones stay when the filter changes
    await table.locator('[data-filter-key="type"]').fill('');
    await expect(box('00000000000004:4')).toBeDisabled();
    await table.locator('[data-filter-key="name"]').fill('Dimmer');
    await expect(box('00000000000006:4')).toBeChecked();
    await box('00000000000006:4').uncheck();
    await expect(row).not.toHaveClass(/lgc-picked/);
    await expect(page.getByTestId('link-new-apply')).toBeVisible();
});
