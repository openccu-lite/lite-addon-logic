import {expect, test} from '@playwright/test';
import {alarmCount, goTo} from './nav';

// System variables on the page: create, set, change, the alarm messages, remove - against the
// daemon on the fake system. Every project makes variables of its own name: the four projects
// share one daemon.
test.describe.configure({mode: 'serial'});

test('a number: created with limits, set, refused outside them, changed, removed', async ({page}, info) => {
    const name = `Temperatur ${info.project.name}`;
    const key = `variable-temperatur-${info.project.name}`;
    await page.goto('./');
    await goTo(page, 'System variables');
    await page.getByTestId('variable-new').click();
    const dialog = page.getByTestId('variable-dialog');
    // a variable needs a name: the dialog says so and stays
    await dialog.getByTestId('var-save').click();
    await expect(dialog.getByTestId('var-name-error')).toHaveText('A variable needs a name.');
    await dialog.getByTestId('var-name').fill(name);
    await dialog.getByTestId('var-type').selectOption('number');
    await dialog.getByTestId('var-unit').fill('°C');
    await dialog.getByTestId('var-min').fill('10');
    await dialog.getByTestId('var-max').fill('5');
    await dialog.getByTestId('var-save').click();
    await expect(dialog.getByTestId('var-max-error')).toHaveText('The maximum is below the minimum.');
    await dialog.getByTestId('var-min').fill('-40');
    await dialog.getByTestId('var-max').fill('60');
    await dialog.getByTestId('var-save').click();
    await expect(dialog).toHaveCount(0);

    const row = page.getByTestId(key);
    await expect(row).toContainText(name);
    await expect(row).toContainText('Number');
    await expect(row.getByTestId('value')).toHaveValue('0');
    // set a value; one outside the limits is refused before it is sent
    await row.getByTestId('value').fill('21,5');
    await row.getByTestId('value-set').click();
    await expect(row.getByTestId('value')).toHaveValue('21.5');
    // what is wrong is said in the line above the list, which is always there: the row does not grow
    const before = (await row.boundingBox())!.height;
    await row.getByTestId('value').fill('99');
    await row.getByTestId('value-set').click();
    await expect(page.getByTestId('value-error')).toHaveText(`${name}: The largest value is 60.`);
    expect((await row.boundingBox())!.height).toBe(before);
    await row.getByTestId('value').fill('warm');
    await row.getByTestId('value-set').click();
    await expect(page.getByTestId('value-error')).toHaveText(`${name}: Enter a number.`);

    // change: a description, logged
    await row.getByTestId('variable-edit').click();
    await dialog.getByTestId('var-note').fill('Wohnzimmer');
    await dialog.getByTestId('var-logged').check();
    await dialog.getByTestId('var-save').click();
    await expect(dialog).toHaveCount(0);
    // (the description has a column of its own only where the window has room for it; the name's tooltip has it always)
    await expect(row.locator('[title*="Wohnzimmer"]').first()).toBeAttached();
    // (a phone's card has no marks: the dialog says it there)
    if (!info.project.name.startsWith('phone')) await expect(row).toContainText('logged');

    // remove, with the page's own question
    await row.getByTestId('variable-delete').click();
    await expect(page.getByTestId('confirm-delete')).toContainText(name);
    await page.getByTestId('confirm-delete-yes').click();
    await expect(row).toHaveCount(0);
});

test('a value list: entries, a renamed entry keeps the value', async ({page}, info) => {
    const name = `Modus ${info.project.name}`;
    const row = page.getByTestId(`variable-modus-${info.project.name}`);
    await page.goto('./');
    await goTo(page, 'System variables');
    await page.getByTestId('variable-new').click();
    const dialog = page.getByTestId('variable-dialog');
    await dialog.getByTestId('var-name').fill(name);
    await dialog.getByTestId('var-type').selectOption('list');
    await dialog.getByTestId('var-save').click();
    await expect(dialog.getByTestId('var-entries-error')).toHaveText('Every entry needs a text.');
    await dialog.getByTestId('var-entry').nth(0).fill('Auto');
    await dialog.getByTestId('var-entry-add').click();
    await dialog.getByTestId('var-entry').nth(1).fill('Manuell');
    await dialog.getByTestId('var-save').click();
    await expect(dialog).toHaveCount(0);
    await expect(row.getByTestId('value')).toHaveValue('Auto');
    await row.getByTestId('value').selectOption('Manuell');
    await expect(row.getByTestId('value')).toHaveValue('Manuell');

    await row.getByTestId('variable-edit').click();
    await dialog.getByTestId('var-entry').nth(1).fill('Hand');
    await dialog.getByTestId('var-save').click();
    await expect(dialog).toHaveCount(0);
    await expect(row.getByTestId('value')).toHaveValue('Hand');

    await row.getByTestId('variable-delete').click();
    await page.getByTestId('confirm-delete-yes').click();
    await expect(row).toHaveCount(0);
});

test('an alarm: triggered, listed as an alarm message, acknowledged', async ({page}, info) => {
    const name = `Alarm ${info.project.name}`;
    const key = `alarm-${info.project.name}`;
    const row = page.getByTestId(`variable-${key}`);
    await page.goto('./');
    await expect(alarmCount(page)).toHaveCount(0);
    await goTo(page, 'System variables');
    await page.getByTestId('variable-new').click();
    const dialog = page.getByTestId('variable-dialog');
    await dialog.getByTestId('var-name').fill(name);
    await dialog.getByTestId('var-type').selectOption('alarm');
    await dialog.getByTestId('var-label-true').fill('ausgelöst');
    await dialog.getByTestId('var-label-false').fill('ruhig');
    await dialog.getByTestId('var-save').click();
    await expect(dialog).toHaveCount(0);
    await expect(page.getByTestId('alarm-messages')).toHaveCount(0);

    await row.getByTestId('value').selectOption({label: 'ausgelöst'});
    const messages = page.getByTestId('alarm-messages');
    await expect(messages.getByTestId(`alarm-${key}`)).toContainText(name);
    await expect(alarmCount(page)).toHaveText('1');
    // the count of the alarm messages is a system value
    await expect(page.getByTestId('variable-alarm-messages').getByTestId('value')).toHaveText('1');
    if (!test.info().project.name.startsWith('phone')) await expect(page.getByTestId('variable-alarm-messages')).toContainText('system value'); // (no marks on a phone's card)
    await expect(page.getByTestId('variable-alarm-messages').getByTestId('variable-edit')).toHaveCount(0);

    await messages.getByTestId(`alarm-${key}`).getByTestId('acknowledge').click();
    await expect(page.getByTestId('alarm-messages')).toHaveCount(0);
    await expect(row.getByTestId('value')).toHaveValue('false');
    // again, and "acknowledge all"
    await row.getByTestId('value').selectOption({label: 'ausgelöst'});
    await page.getByTestId('acknowledge-all').click();
    await expect(page.getByTestId('alarm-messages')).toHaveCount(0);

    await row.getByTestId('variable-delete').click();
    await page.getByTestId('confirm-delete-yes').click();
    await expect(row).toHaveCount(0);
});

test('the search, and a variable that programs use cannot be removed', async ({page}) => {
    await page.goto('./');
    await goTo(page, 'System variables');
    // the import spec ran before (alphabetical order): its variables are there
    await page.getByTestId('variable-list-search').fill('regen');
    const regen = page.getByTestId('variable-regen');
    await expect(regen).toBeVisible();
    await expect(regen.getByTestId('variable-delete')).toBeDisabled();
    // the column Programs has their number, and their names at the pointer
    if (test.info().project.name.startsWith('phone')) {
        // (a phone's card: their number in words, their names at the disabled Delete)
        await expect(regen.getByTestId('variable-card-line')).toContainText(/\d+ programs?/);
        await expect(regen.getByTestId('variable-delete')).toHaveAttribute('title', /^Used by: \S/);
    } else {
        await expect(regen.getByTestId('variable-users')).not.toHaveText('0');
        await expect(regen.getByTestId('variable-users')).toHaveAttribute('title', /\S/);
    }
    await page.getByTestId('variable-list-search').fill('gibt es nicht');
    await expect(page.getByText('No variable matches the search.')).toBeVisible();
    // the CCU's counter variables are internal: hidden until asked for
    await page.getByTestId('variable-list-search').fill('svenergycounter');
    await expect(page.getByTestId('variable-list').locator('.hmm-tr')).toHaveCount(0);
    await page.getByTestId('show-internal-variables').check();
    await expect(page.getByTestId('variable-svenergycounteroldval-4711')).toBeVisible();
});

test('every ?-icon of the page leads to a section the guide has', async ({page, request}) => {
    await page.goto('./');
    const seen = new Set<string>();
    const collect = async () => {
        for (const href of await page.locator('a[data-testid^="help-"]').evaluateAll((as) => as.map((a) => (a as HTMLAnchorElement).href))) seen.add(href);
    };
    await collect();
    await page.getByTestId('program-list-search').fill('markise regen');
    await page.getByTestId('program-open').click();
    await collect();
    await goTo(page, 'System variables');
    await collect();
    await page.getByTestId('variable-new').click();
    await page.getByTestId('var-type').selectOption('number');
    await collect();
    await page.keyboard.press('Escape');
    await goTo(page, 'Import');
    await collect();
    expect(seen.size).toBeGreaterThan(8);
    const guide = await (await request.get('docs/en/')).text();
    for (const href of seen) {
        const anchor = href.split('#')[1];
        expect(guide, href).toContain(`id="${anchor}"`);
    }
});

test.describe('in German', () => {
    test.use({locale: 'de-DE'});
    test('the variables page is German', async ({page}) => {
        await page.goto('./');
        await goTo(page, 'Systemvariablen');
        await expect(page.getByTestId('variable-new')).toHaveText('Neue Variable');
        await expect(page.getByTestId('variable-alarm-messages')).toContainText('Alarmmeldungen');
        if (!test.info().project.name.startsWith('phone')) await expect(page.getByTestId('variable-alarm-messages')).toContainText('Systemwert'); // (no marks on a phone's card)
        await page.getByTestId('variable-new').click();
        await expect(page.getByTestId('variable-dialog')).toContainText('Werteliste');
        await page.getByTestId('variable-dialog').getByTestId('var-save').click();
        await expect(page.getByTestId('var-name-error')).toHaveText('Eine Variable braucht einen Namen.');
    });
});

// The system values the addon does not keep itself: the number of service messages and the duty
// cycle come from the system's interface processes, the sun's position from the location. What
// is not known is a dash that says why - never a 0 that looks like a value (B-14). On the daemon
// whose clock is the tests' (the sun's position waits for a clock that is set).
test('the system values: a dash until they are known, then what the system says', async ({page, request}) => {
    test.setTimeout(60_000);
    const H = {'X-CCU-Addon-Request': '1'};
    const BASE = 'http://127.0.0.1:18302/addons/logic/';
    const SYSTEM = 'http://127.0.0.1:18082';
    const value = (key: string) => page.getByTestId(`variable-${key}`).getByTestId('value');
    expect((await request.delete(`${SYSTEM}/dev/status`)).ok()).toBeTruthy();
    const settings = (await (await request.get(BASE + 'api/v1/overview')).json()).settings;
    expect((await request.put(BASE + 'api/v1/settings', {headers: H, data: {...settings, location: undefined}})).ok()).toBeTruthy();

    // the interface processes answer: two service messages, a duty cycle of 37.5 %
    expect((await request.put(`${SYSTEM}/dev/status`, {data: {messages: 2, duty_cycle: 37.5}})).ok()).toBeTruthy();
    await page.goto(BASE + '#/variables');
    await expect(value('service-messages')).toHaveText('2');
    await expect(value('duty-cycle')).toHaveText(/^37[.,]5$/);
    await expect(value('alarm-messages')).toHaveText('0');
    // the service messages go: the number follows (rfd answers an empty string then)
    expect((await request.put(`${SYSTEM}/dev/status`, {data: {messages: 0, duty_cycle: 4}})).ok()).toBeTruthy();
    await expect(value('service-messages')).toHaveText('0');
    await expect(value('duty-cycle')).toHaveText('4');

    // the sun: no location, so no value - a dash with the reason, and the way to the settings
    for (const key of ['sun-azimuth', 'sun-elevation']) {
        await expect(value(key)).toHaveText('–');
        await expect(value(key)).toHaveAttribute('title', 'Not known: no location is set. Programs read 0.');
    }
    const box = await page.getByTestId('variable-sun-azimuth').boundingBox();
    await expect(page.getByTestId('sun-hint')).toContainText('no location is set');
    await page.getByTestId('sun-hint-settings').click();
    await expect(page.getByTestId('page-settings')).toBeVisible();
    await page.getByTestId('latitude').fill('52.52');
    await page.getByTestId('longitude').fill('13.405');
    await page.getByTestId('save-location').click();
    await expect(page.getByTestId('settings-message')).toHaveText('The location was saved.');
    await goTo(page, 'System variables');
    await expect(value('sun-azimuth')).toHaveText(/^\d+([.,]\d)?$/);
    await expect(value('sun-elevation')).toHaveText(/^-?\d+([.,]\d)?$/);
    await expect(page.getByTestId('sun-hint')).toHaveCount(0);
    // the row keeps its box whether the value is known or not
    const known = await page.getByTestId('variable-sun-azimuth').boundingBox();
    expect([known?.width, known?.height]).toEqual([box?.width, box?.height]);

    // the location is removed again: the dash is back
    expect((await request.put(BASE + 'api/v1/settings', {headers: H, data: {...settings, location: undefined}})).ok()).toBeTruthy();
    await expect(value('sun-azimuth')).toHaveText('–');
    expect((await request.put(BASE + 'api/v1/settings', {headers: H, data: settings})).ok()).toBeTruthy();
});
