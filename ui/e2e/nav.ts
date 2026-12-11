import type {FrameLocator, Locator, Page} from '@playwright/test';

// The way to a page of the addon since tasks 104 and 109: the sidebar's places (Programs, Direct
// links, System variables, Activity, Settings), and inside Activity and Settings the second row
// of tabs (History, Schedule, Triggers; Settings, Import). The specs name the page they want, in
// either language; this knows which place it is in.

type Scope = Page | FrameLocator;

/** The pages that are a tab of a place, with the place's name in both languages. */
const IN_PLACE: Record<string, RegExp> = {
    History: /^Activity/,
    Schedule: /^Activity/,
    Triggers: /^Activity/,
    Verlauf: /^Abläufe/,
    Zeitplan: /^Abläufe/,
    Auslöser: /^Abläufe/,
    Import: /^(Settings|Einstellungen)/,
    Settings: /^Settings/,
    Einstellungen: /^Einstellungen/,
};

const escape = (text: string) => text.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');

/** A place of the sidebar, by its label (an alarm count after it does not matter). */
export function place(scope: Scope, name: string | RegExp): Locator {
    // (a count may follow the label: "System variables 2", or without a space in the open panel)
    const label = typeof name === 'string' ? new RegExp('^' + escape(name) + '(?!\\p{L})', 'u') : name;
    return scope.getByTestId('sidebar-nav').getByRole('link', {name: label});
}

/** A tab of the place's second row. */
export function subTab(scope: Scope, name: string): Locator {
    return scope.getByTestId('subtabs').getByRole('tab', {name, exact: true});
}

/** The alarm count on System variables: after its label, or on its icon in the rail. */
export function alarmCount(scope: Scope): Locator {
    return scope.getByTestId('sidebar-nav').locator('[data-nav=variables] :is(.hmm-sidebar-badge, .hmm-sidebar-dot)');
}

/** An entry of the sidebar's foot: `help`, `version`. */
export function footEntry(scope: Scope, id: string): Locator {
    return scope.getByTestId('sidebar').locator(`[data-action=${id}]`);
}

/** Opens a page: its place, and the place's tab where it has one. */
export async function goTo(scope: Scope, name: string): Promise<void> {
    const inPlace = IN_PLACE[name];
    if (!inPlace) {
        await place(scope, name).click();
        return;
    }
    await place(scope, inPlace).click();
    await subTab(scope, name).click();
}
