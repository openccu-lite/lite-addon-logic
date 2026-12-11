// The account's settings of Logic (decided 2026-12-11): the expert view of the direct links, kept
// by the system per account through the daemon (occulited's /me/addon-preferences/logic), so it
// follows the user to every browser. A session without an account (an API token, a system without
// the account mode) cannot keep it there; the switch then lives in this browser.
import {get, put} from './api.js';

/** What the account keeps. */
export interface Prefs {
    /** The expert view of the direct links. */
    expert?: boolean;
    [key: string]: unknown;
}

const LOCAL = 'logic.links.expert';

/** The settings as the page uses them: the account's, and where they are kept. */
export const userPrefs = $state<{expert: boolean; kept: 'account' | 'browser'; loaded: boolean; all: Prefs}>({
    expert: false,
    kept: 'account',
    loaded: false,
    all: {},
});

function local(): boolean | undefined {
    try {
        const v = globalThis.localStorage?.getItem(LOCAL);
        return v === null || v === undefined ? undefined : v === '1';
    } catch {
        return undefined;
    }
}

function keepLocal(on: boolean) {
    try {
        globalThis.localStorage?.setItem(LOCAL, on ? '1' : '0');
    } catch {
        /* a browser that keeps nothing */
    }
}

/** Reads the account's settings once; where they cannot be read, the browser's. */
export async function loadPrefs(): Promise<void> {
    try {
        const p = await get<Prefs>('api/v1/preferences');
        const all = p && typeof p === 'object' && !Array.isArray(p) ? p : {};
        userPrefs.all = all;
        userPrefs.expert = all.expert === true || (all.expert === undefined && local() === true);
        userPrefs.kept = 'account';
    } catch {
        userPrefs.expert = local() === true;
        userPrefs.kept = 'browser';
    }
    userPrefs.loaded = true;
}

/** Switches the expert view, keeping the other settings: with the account, else in this browser. */
export async function setExpert(on: boolean): Promise<void> {
    userPrefs.expert = on;
    const next = {...userPrefs.all, expert: on};
    try {
        userPrefs.all = await put<Prefs>('api/v1/preferences', next);
        userPrefs.kept = 'account';
    } catch {
        keepLocal(on);
        userPrefs.all = next;
        userPrefs.kept = 'browser';
    }
}
