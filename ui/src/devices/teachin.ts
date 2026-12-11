// "Geräte anlernen" (D-16, plan §9.1): the dialog's sections per radio type as the daemon
// answers them (GET api/v1/teach-in), and what the dialog says about them in the WebUI's words.

import {isNew, type Device, type T} from './model.js';

/** A failed pairing's sentence, as the system words it. */
export interface Text {
    en: string;
    de: string;
}

/** A code of the HmIP section: waiting for its device, paired, or failed with the system's sentence. */
export interface CodeState {
    sgtin: string;
    key: boolean;
    state: 'waiting' | 'paired' | 'failed';
    message?: Text;
}

/** One radio type's part of the dialog. */
export interface Section {
    id: 'hmip' | 'bidcos' | 'wired';
    interface: string;
    up: boolean;
    /** The install mode's time left, seconds; 0: not active. */
    remaining: number;
    codes?: CodeState[];
    /** The serial number of a BidCos device that holds another security key. */
    mismatch?: string;
    /** How many devices the last wired search found. */
    searched?: number;
    error?: string;
}

/** A failed HmIP pairing of a device that is on no code of the list. */
export interface Failure {
    sgtin: string;
    reason: string;
    message?: Text;
}

/** The dialog's state (internal/teachin's Status). */
export interface Status {
    sections: Section[];
    found: string[];
    failures: Failure[];
    keyserver_mode?: string;
}

/** The section's heading: the family's name, as the WebUI calls it. */
export function sectionTitle(id: Section['id']): string {
    return id === 'hmip' ? 'Homematic IP' : id === 'bidcos' ? 'Homematic' : 'Homematic Wired';
}

/** The section's start button, as the WebUI labels it. */
export function startLabel(id: Section['id'], t: T): string {
    return id === 'hmip' ? t('Teach-in HmIP device') : t('Teach-in HM device');
}

/** The install mode's state line: "Anlernmodus noch 47 s aktiv" or "Anlernmodus nicht aktiv". */
export function modeText(remaining: number, t: T): string {
    return remaining > 0 ? t('Teach-in mode {n} s active', {n: remaining}) : t('Teach-in mode not active');
}

/** An SGTIN in the sticker's groups of four. */
export const groupSgtin = (sgtin: string): string => sgtin.replace(/(.{4})(?=.)/g, '$1 ');

/** A sentence of the system in the page's language. */
export const textOf = (m: Text | undefined, lang: string): string => (m ? (lang === 'de' ? m.de : m.en) : '');

/** What a code's line says. */
export function codeText(c: CodeState, lang: string, t: T): string {
    switch (c.state) {
        case 'paired':
            return t('Taught in');
        case 'failed':
            return textOf(c.message, lang) || t('Not taught in');
    }
    return t('Code recorded - waiting for the device');
}

/** The devices found since the dialog opened, as the model lists them, new ones first. */
export function foundDevices(status: Status | null, devices: Device[]): {fresh: Device[]; done: Device[]} {
    const ids = new Set(status?.found ?? []);
    const found = devices.filter((d) => ids.has(d.id));
    return {fresh: found.filter(isNew), done: found.filter((d) => !isNew(d))};
}

/** Counts a status's install modes down by the seconds passed since it was read (the page's tick between two reads). */
export function tick(status: Status, seconds: number): Status {
    return {...status, sections: status.sections.map((s) => ({...s, remaining: Math.max(0, s.remaining - seconds)}))};
}

/** Whether any install mode of the dialog runs. */
export const anyActive = (status: Status | null): boolean => !!status?.sections.some((s) => s.remaining > 0);

/**
 * The address of the page over HTTPS, for the live scanner (the camera wants a secure context):
 * `undefined` when the page is not on plain HTTP. The default port, since the system serves HTTPS
 * on its own.
 */
export function httpsAddress(href: string): string | undefined {
    const u = new URL(href);
    if (u.protocol !== 'http:') return undefined;
    u.protocol = 'https:';
    u.port = '';
    return u.toString();
}

/** The address of the window the page shows in: the shell's when the page is in its frame. */
export function topHref(win: Window): string {
    try {
        return win.top?.location.href ?? win.location.href;
    } catch {
        return win.location.href;
    }
}
