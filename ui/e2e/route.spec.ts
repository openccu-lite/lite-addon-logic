import {expect, test} from '@playwright/test';
import {goTo, place, subTab} from './nav';

// The page in the address (task 62): `#/<tab>`, `#/programs/<key>` for a program that is open,
// `#/history/<key>` for one program's history. A reload stays where it was, a link opens it, back
// and forward walk through what was shown, and what the page does not know is its start. On the
// daemon with the programs of e2e/table-seed; the last test opens the page in a frame, as the
// system's shell does.

const BASE = 'http://127.0.0.1:18303/addons/logic/';
test.use({baseURL: BASE});

const hash = (url: string) => new URL(url).hash;

test('every tab is in the address: a reload stays, back and forward walk the tabs', async ({page}) => {
    // opened without a hash the page is the programs, and its address stays as it was given
    await page.goto('./');
    await expect(page.getByTestId('page-programs')).toBeVisible();
    expect(hash(page.url())).toBe('');

    for (const [name, id] of [['System variables', 'variables'], ['Schedule', 'schedule'], ['Triggers', 'triggers'], ['History', 'history'], ['Import', 'import'], ['Settings', 'settings'], ['Programs', 'programs']] as const) {
        await goTo(page, name);
        await expect(page.getByTestId(`page-${id}`)).toBeVisible();
        await expect(page).toHaveURL(new RegExp(`#/${id}$`));
        await page.reload();
        await expect(page.getByTestId(`page-${id}`)).toBeVisible();
        // a place of the sidebar is the current one; a page inside Activity or Settings is its selected tab
        if (['System variables', 'Programs'].includes(name)) await expect(place(page, name)).toHaveAttribute('aria-current', 'page');
        // (Settings' own tab is "General")
        else await expect(subTab(page, name === 'Settings' ? 'General' : name)).toHaveAttribute('aria-selected', 'true');
        await expect(page).toHaveURL(new RegExp(`#/${id}$`));
    }
    // back: the pages in reverse, down to the address the page was opened with - a place opens
    // on its first page before its tab is chosen (Activity on History, Settings on Settings)
    for (const id of ['settings', 'import', 'settings', 'history', 'triggers', 'schedule', 'history', 'variables']) {
        await page.goBack();
        await expect(page.getByTestId(`page-${id}`)).toBeVisible();
        await expect(page).toHaveURL(new RegExp(`#/${id}$`));
    }
    await page.goBack();
    await expect(page.getByTestId('page-programs')).toBeVisible();
    expect(hash(page.url())).toBe('');
    await page.goForward();
    await expect(page.getByTestId('page-variables')).toBeVisible();
    await page.goForward();
    await expect(page.getByTestId('page-history')).toBeVisible();
    await expect(subTab(page, 'History')).toHaveAttribute('aria-selected', 'true');
    await expect(place(page, 'Activity')).toHaveAttribute('aria-current', 'page');
});

test('a program that is open is in the address: a link opens it, back is the list', async ({page}) => {
    await page.goto('./#/programs');
    await page.getByTestId('program-kurz').getByTestId('program-open').click();
    await expect(page.getByTestId('program-detail')).toBeVisible();
    await expect(page).toHaveURL(/#\/programs\/kurz$/);
    await page.reload();
    await expect(page.getByTestId('program-detail')).toBeVisible();
    await expect(page.getByTestId('program-detail')).toContainText('Kurz');

    // the list by its button, the program again by "back", the list by "back" again
    await page.getByTestId('program-back').click();
    await expect(page.getByTestId('program-list')).toBeVisible();
    await expect(page).toHaveURL(/#\/programs$/);
    await page.goBack();
    await expect(page.getByTestId('program-detail')).toBeVisible();
    await expect(page).toHaveURL(/#\/programs\/kurz$/);
    await page.goBack();
    await expect(page.getByTestId('program-list')).toBeVisible();

    // a link from somewhere else: a new window on the program
    const other = await page.context().newPage();
    await other.goto(BASE + '#/programs/lang');
    await expect(other.getByTestId('program-detail')).toBeVisible();
    await expect(other).toHaveURL(/#\/programs\/lang$/);
    // from another tab's list the program opens on the Programs tab, and back returns there
    await goTo(other, 'Triggers');
    await expect(other.getByTestId('page-triggers')).toBeVisible();
    await other.getByTestId('trigger-program').first().click();
    await expect(other.getByTestId('program-detail')).toBeVisible();
    await expect(other).toHaveURL(/#\/programs\/[a-z-]+$/);
    await other.goBack();
    await expect(other.getByTestId('page-triggers')).toBeVisible();
    await other.close();
});

test('a variable\'s dialog is in the address: a link opens it, closing it and back walk', async ({page}) => {
    await page.goto('./#/variables/alarm');
    const dialog = page.getByTestId('variable-dialog');
    await expect(dialog).toBeVisible();
    await expect(page.getByTestId('page-variables')).toBeVisible();
    // closed, the address is the list's again - a step of the history
    await dialog.getByRole('button', {name: 'Cancel'}).click();
    await expect(dialog).toHaveCount(0);
    await expect.poll(() => hash(page.url())).toBe('#/variables');
    await page.goBack();
    await expect(dialog).toBeVisible();
    await page.goForward();
    await expect(dialog).toHaveCount(0);
    // Edit in a row opens it and names it
    await page.getByTestId('variable-alarm').getByTestId('variable-edit').click();
    await expect(dialog).toBeVisible();
    await expect.poll(() => hash(page.url())).toBe('#/variables/alarm');
    await page.reload();
    await expect(dialog).toBeVisible();
});

test('the history of one program is in the address', async ({page}) => {
    await page.goto('./#/history');
    await page.getByTestId('run-program-filter').selectOption('kurz');
    await expect(page).toHaveURL(/#\/history\/kurz$/);
    await page.reload();
    await expect(page.getByTestId('page-history')).toBeVisible();
    await expect(page.getByTestId('run-program-filter')).toHaveValue('kurz');
    await expect(page.getByTestId('run-own-note')).toBeVisible();
    await page.goBack();
    await expect(page.getByTestId('run-program-filter')).toHaveValue('');
    await expect(page).toHaveURL(/#\/history$/);
});

test('what the address does not know is the start page, put right in place', async ({page}) => {
    for (const [given, id, want] of [
        ['#/nothing', 'programs', '#/programs'],
        ['#/nothing/kurz', 'programs', '#/programs'],
        ['#/', 'programs', '#/programs'],
        ['#/programs/gibt-es-nicht', 'programs', '#/programs'],
        ['#/history/gibt-es-nicht', 'history', '#/history'],
        ['#/variables/gibt-es-nicht', 'variables', '#/variables'],
        ['#import', 'import', '#/import'],
    ] as const) {
        await page.goto('about:blank');
        await page.goto('./' + given);
        await expect(page.getByTestId(`page-${id}`), given).toBeVisible();
        await expect.poll(() => hash(page.url()), {message: given}).toBe(want);
        // in place: one step back leaves the page, the wrong address is not kept
        await page.goBack();
        expect(page.url(), given).toBe('about:blank');
    }
    // a hash typed into the address of the open page moves it too
    await page.goto('./#/settings');
    await expect(page.getByTestId('page-settings')).toBeVisible();
    await page.evaluate(() => (location.hash = '#/import'));
    await expect(page.getByTestId('page-import')).toBeVisible();
    await page.evaluate(() => (location.hash = '#/weg'));
    await expect(page.getByTestId('page-programs')).toBeVisible();
    await expect.poll(() => hash(page.url())).toBe('#/programs');
});

test('the editor with changes is asked for before the address moves the page', async ({page}) => {
    await page.goto('./#/variables');
    await expect(page.getByTestId('page-variables')).toBeVisible();
    await goTo(page, 'Programs');
    await page.getByTestId('program-kurz').getByTestId('program-open').click();
    // the editor without a change goes with the address, unasked
    await page.getByTestId('program-edit').click();
    await expect(page.getByTestId('program-editor')).toBeVisible();
    await page.goBack();
    await expect(page.getByTestId('program-list')).toBeVisible();
    await page.goForward();
    await expect(page.getByTestId('program-detail')).toBeVisible();
    await page.getByTestId('program-edit').click();
    await page.getByTestId('program-editor').getByTestId('ed-name').fill('Kurz, geändert');
    // back: the question; "no" keeps the editor and the address of the program
    await page.goBack();
    await expect(page.getByTestId('confirm-leave')).toBeVisible();
    await page.getByTestId('confirm-leave').getByRole('button', {name: 'Cancel'}).click();
    await expect(page.getByTestId('confirm-leave')).toBeHidden();
    // (the browser tells a dialog that it closed a moment later; the kit's dialog takes that for
    // a close of the one opened next when it comes that fast - no hand is)
    await page.evaluate(() => new Promise((done) => requestAnimationFrame(() => setTimeout(done, 50))));
    await expect(page.getByTestId('program-editor')).toBeVisible();
    await expect(page).toHaveURL(/#\/programs\/kurz$/);
    // again, and "discard": the page goes where the address pointed
    await page.goBack();
    await expect(page.getByTestId('confirm-leave')).toBeVisible();
    await page.getByTestId('confirm-leave-yes').click();
    await expect(page.getByTestId('program-list')).toBeVisible();
    await expect(page).toHaveURL(/#\/programs$/);
});

test('in a frame, as in the system\'s shell: the frame\'s address follows, back and forward work', async ({page}) => {
    // a page of the same origin that holds the addon's page in a frame, with the shell's parameters
    const hold = (src: string) => page.evaluate((src) => {
        document.body.innerHTML = '<iframe id="addon" style="position:fixed;inset:0;width:100%;height:100%;border:0;background:#fff"></iframe>';
        (document.getElementById('addon') as HTMLIFrameElement).src = src;
    }, src);
    await page.goto('./docs/en/');
    await hold(BASE + '?theme=dark&lang=de');
    const frame = page.frameLocator('#addon');
    const inner = () => page.evaluate(() => (document.getElementById('addon') as HTMLIFrameElement).contentWindow!.location.hash);
    await expect(frame.getByTestId('page-programs')).toBeVisible();
    await goTo(frame, 'Zeitplan');
    await expect(frame.getByTestId('page-schedule')).toBeVisible();
    expect(await inner()).toBe('#/schedule');
    await goTo(frame, 'Einstellungen');
    await expect(frame.getByTestId('page-settings')).toBeVisible();
    expect(await inner()).toBe('#/settings');
    // the browser's back and forward step through the frame's pages; the outer page stays
    await page.evaluate(() => history.back());
    await expect(frame.getByTestId('page-schedule')).toBeVisible();
    // (Abläufe opened on its first page, the Verlauf, before the Zeitplan was chosen)
    await page.evaluate(() => history.back());
    await expect(frame.getByTestId('page-history')).toBeVisible();
    await page.evaluate(() => history.back());
    await expect(frame.getByTestId('page-programs')).toBeVisible();
    await page.evaluate(() => history.forward());
    await expect(frame.getByTestId('page-history')).toBeVisible();
    await page.evaluate(() => history.forward());
    await expect(frame.getByTestId('page-schedule')).toBeVisible();
    expect(await inner()).toBe('#/schedule');
    // the frame's own reload stays on its page
    await page.evaluate(() => (document.getElementById('addon') as HTMLIFrameElement).contentWindow!.location.reload());
    await expect(frame.getByTestId('page-schedule')).toBeVisible();
    // and the shell's link to the import opens it
    await hold(BASE + '?theme=dark&lang=de#/import');
    await expect(page.frameLocator('#addon').getByTestId('page-import')).toBeVisible();
});
