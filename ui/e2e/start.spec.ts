import {expect, test} from '@playwright/test';
import {goTo} from './nav';

// The start of the system, the loop guard and the pause between write commands, on the third
// daemon (playwright.config.ts): its tree (e2e/table-seed) has a program with "evaluate at
// system start" on, and the daemon's first start in its fresh data directory is the first one
// after this boot - so the program was evaluated once before the tests look.

const BASE = 'http://127.0.0.1:18303/addons/logic/';
test.use({baseURL: BASE});

test('a program with "evaluate at system start" ran once after the start, and its view says so', async ({page, request}) => {
    await page.goto('./');
    await page.getByTestId('program-start').getByTestId('program-open').click();
    await expect(page.getByTestId('detail-last-run')).toContainText('· Then · system start');
    // only once: the other programs have the switch off and did not run
    const overview = await (await request.get(BASE + 'api/v1/overview')).json();
    const ran = overview.programs.filter((p: {state: {last_run?: {trigger: string}}}) => p.state.last_run?.trigger === 'start').map((p: {program: {key: string}}) => p.program.key);
    expect(ran).toEqual(['start']);

    // the page says it among the properties; it is switched in the editor, kept in the program's file
    await expect(page.getByTestId('detail-properties')).toHaveText('evaluated at system start');
    await page.getByTestId('program-edit').click();
    const sw = page.getByTestId('ed-at-start');
    await expect(sw).toBeChecked();
    await sw.uncheck();
    await page.getByTestId('editor-save').click();
    await expect.poll(async () => (await (await request.get(BASE + 'api/v1/overview')).json()).programs.find((p: {program: {key: string}}) => p.program.key === 'start').program.at_start ?? false).toBe(false);
    // a program as a new one is has no properties line
    await expect(page.getByTestId('detail-properties')).toHaveCount(0);
    await page.getByTestId('program-edit').click();
    await page.getByTestId('ed-at-start').check();
    await page.getByTestId('editor-save').click();
    await expect.poll(async () => (await (await request.get(BASE + 'api/v1/overview')).json()).programs.find((p: {program: {key: string}}) => p.program.key === 'start').program.at_start).toBe(true);

    // the properties say in their tooltip what it does (the guide's section is behind the editor's ?-icon)
    await expect(page.getByTestId('detail-properties')).toHaveAttribute('title', /Once after every start of the system/);
    const guide = await request.get(BASE + 'docs/en/');
    expect(await guide.text()).toContain('id="start"');
});

test('the settings: the pause between write commands and the loop guard', async ({page, request}) => {
    await page.goto('./');
    await goTo(page, 'Settings');
    const box = page.getByTestId('settings-runtime');
    await expect(box).toBeVisible();
    // what is not set shows its default
    await expect(page.getByTestId('pacing')).toHaveValue('300');
    await expect(page.getByTestId('loop-runs')).toHaveValue('20');
    await expect(page.getByTestId('loop-window')).toHaveValue('10');
    await expect(page.getByTestId('loop-pause')).toHaveValue('60');
    await expect(page.getByTestId('save-every')).toHaveValue('360');
    await expect(page.getByTestId('save-every').locator('option:checked')).toHaveText('6 hours (default)');
    await expect(page.getByTestId('save-every').locator('option')).toHaveText(['1 minute', '5 minutes', '15 minutes', '30 minutes', '1 hour', '3 hours', '6 hours (default)', '12 hours', '24 hours']);
    await expect(page.getByTestId('changes-every')).toHaveValue('15');
    await expect(page.getByTestId('changes-every').locator('option')).toHaveText(['1 minute', '5 minutes', '15 minutes (default)', '30 minutes', '1 hour']);
    await expect(page.getByTestId('reset-runtime')).toBeDisabled();
    // what the addon wrote since its start: a line that is there from the first look
    await expect(page.getByTestId('written')).toHaveText(/^Since the addon started \(.+\): the state written \d+ times, the delayed activities \d+ times - [\d.,]+ (bytes?|kB) with the run history and the logged values\.$/);

    // a figure outside its limits is refused, and the message takes the line kept for it
    const height = (await box.boundingBox())!.height;
    await page.getByTestId('pacing').fill('50');
    await page.getByTestId('save-runtime').click();
    await expect(page.getByTestId('runtime-message')).toHaveText('Pause between write commands: a whole number from 100 to 10000.');
    expect((await box.boundingBox())!.height).toBe(height);

    await page.getByTestId('pacing').fill('500');
    await page.getByTestId('loop-runs').fill('5');
    await page.getByTestId('save-every').selectOption('15');
    await page.getByTestId('changes-every').selectOption('5');
    await page.getByTestId('save-runtime').click();
    await expect(page.getByTestId('runtime-message')).toHaveText('The settings were saved.');
    expect((await box.boundingBox())!.height).toBe(height);
    const stored = await (await request.get(BASE + 'api/v1/settings')).json();
    expect(stored).toMatchObject({pacing_ms: 500, loop_guard: {runs: 5}, save_minutes: 15, changes_minutes: 5});
    // they are there after a reload, and the location's form leaves them alone
    await page.reload();
    await goTo(page, 'Settings');
    await expect(page.getByTestId('pacing')).toHaveValue('500');
    await expect(page.getByTestId('save-every')).toHaveValue('15');
    await expect(page.getByTestId('changes-every')).toHaveValue('5');
    await page.getByTestId('latitude').fill('52.52');
    await page.getByTestId('longitude').fill('13.405');
    await page.getByTestId('save-location').click();
    await expect(page.getByTestId('settings-message')).toHaveText('The location was saved.');
    expect(await (await request.get(BASE + 'api/v1/settings')).json()).toMatchObject({pacing_ms: 500, loop_guard: {runs: 5}, save_minutes: 15, changes_minutes: 5, location: {latitude: 52.52}});
    await page.getByTestId('clear-location').click();
    await expect(page.getByTestId('settings-message')).toHaveText('The location was removed.');

    // back to the defaults: nothing is stored any more
    await page.getByTestId('reset-runtime').click();
    await expect(page.getByTestId('runtime-message')).toHaveText('The settings were saved.');
    await expect(page.getByTestId('pacing')).toHaveValue('300');
    await expect(page.getByTestId('loop-runs')).toHaveValue('20');
    await expect(page.getByTestId('save-every')).toHaveValue('360');
    await expect(page.getByTestId('changes-every')).toHaveValue('15');
    expect(await (await request.get(BASE + 'api/v1/settings')).json()).toEqual({});

    // an interval the page does not offer, set in the file's way: it is among the choices
    expect((await request.put(BASE + 'api/v1/settings', {headers: {'X-CCU-Addon-Request': '1'}, data: {save_minutes: 45, changes_minutes: 10}})).status()).toBe(200);
    await page.reload();
    await goTo(page, 'Settings');
    await expect(page.getByTestId('save-every').locator('option:checked')).toHaveText('45 minutes');
    await expect(page.getByTestId('save-every').locator('option')).toHaveCount(10);
    await expect(page.getByTestId('changes-every').locator('option:checked')).toHaveText('10 minutes');
    expect((await request.put(BASE + 'api/v1/settings', {headers: {'X-CCU-Addon-Request': '1'}, data: {changes_minutes: 0.5}})).status()).toBe(400);
    expect((await request.put(BASE + 'api/v1/settings', {headers: {'X-CCU-Addon-Request': '1'}, data: {save_minutes: 2000}})).status()).toBe(422);
    await page.getByTestId('reset-runtime').click();
    await expect(page.getByTestId('save-every')).toHaveValue('360');
    await expect(page.getByTestId('changes-every')).toHaveValue('15');

    // the ?-icons
    await expect(page.getByTestId('help-pacing')).toHaveAttribute('href', /#pacing$/);
    await expect(page.getByTestId('help-loop-guard')).toHaveAttribute('href', /#loop-guard$/);
    await expect(page.getByTestId('help-storage')).toHaveAttribute('href', /#storage$/);
    // nothing scrolls sideways
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth)).toBe(true);
});

test.describe('in German', () => {
    test.use({locale: 'de-DE'});
    test('the run after the start and the settings speak German', async ({page}) => {
        await page.goto('./');
        await page.getByTestId('program-start').getByTestId('program-open').click();
        await expect(page.getByTestId('detail-last-run')).toContainText('· Dann · Systemstart');
        await expect(page.getByTestId('detail-properties')).toHaveText('wird beim Systemstart geprüft');
        await page.getByTestId('program-back').click();
        await goTo(page, 'Einstellungen');
        await expect(page.getByRole('heading', {name: 'Schleifenschutz'})).toBeVisible();
        await expect(page.getByRole('heading', {name: 'Schreibbefehle'})).toBeVisible();
        await expect(page.getByRole('heading', {name: 'Schreiben auf den Speicher'})).toBeVisible();
        await expect(page.getByTestId('save-every').locator('option:checked')).toHaveText('6 Stunden (Vorgabe)');
        await expect(page.getByTestId('changes-every').locator('option:checked')).toHaveText('15 Minuten (Vorgabe)');
        await expect(page.getByText('Geänderte Werte spätestens nach')).toBeVisible();
        await expect(page.getByText('Alles Übrige schreiben alle')).toBeVisible();
        await expect(page.getByTestId('written')).toHaveText(/^Seit dem Start des Addons \(.+\): der Zustand \d+-mal geschrieben, die verzögerten Aktivitäten \d+-mal – [\d.,]+ (Bytes?|kB) mit dem Verlauf der Ausführungen und den protokollierten Werten\.$/);
    });
});
