import {describe, expect, it} from 'vitest';

import type {Device} from './model.js';
import {
    anyActive,
    codeText,
    foundDevices,
    groupSgtin,
    httpsAddress,
    modeText,
    sectionTitle,
    startLabel,
    textOf,
    tick,
    topHref,
    type Status,
} from './teachin.js';

const t = (key: string, values?: Record<string, string | number>) =>
    key.replace(/\{(\w+)\}/g, (_, k: string) => String(values?.[k] ?? ''));

const dev = (id: string, name = ''): Device => ({
    id,
    interface: 'HmIP-RF',
    address: id.split('/')[1] ?? id,
    type: 'HMIP-PSM',
    name,
    new: !name,
    firmware: '1.0',
    update: false,
    rooms: [],
    functions: [],
    messages: [],
    channels: 2,
    channel_list: [],
});

const status: Status = {
    sections: [
        {id: 'hmip', interface: 'HmIP-RF', up: true, remaining: 3},
        {id: 'bidcos', interface: 'BidCos-RF', up: true, remaining: 0},
    ],
    found: ['HmIP-RF/A', 'HmIP-RF/B'],
    failures: [],
};

describe('the teach-in dialog', () => {
    it('names the sections and their buttons as the WebUI does', () => {
        expect(['hmip', 'bidcos', 'wired'].map((s) => sectionTitle(s as 'hmip'))).toEqual([
            'Homematic IP',
            'Homematic',
            'Homematic Wired',
        ]);
        expect(startLabel('hmip', t)).toBe('Teach-in HmIP device');
        expect(startLabel('bidcos', t)).toBe('Teach-in HM device');
    });
    it("says the install mode's time", () => {
        expect(modeText(47, t)).toBe('Teach-in mode 47 s active');
        expect(modeText(0, t)).toBe('Teach-in mode not active');
    });
    it('counts down between two reads, never below zero', () => {
        const next = tick(status, 5);
        expect(next.sections.map((s) => s.remaining)).toEqual([0, 0]);
        expect(status.sections[0]?.remaining).toBe(3);
        expect(anyActive(status)).toBe(true);
        expect(anyActive(next)).toBe(false);
        expect(anyActive(null)).toBe(false);
    });
    it('groups an SGTIN as the sticker does', () => {
        expect(groupSgtin('3014F711A000000000001234')).toBe('3014 F711 A000 0000 0000 1234');
    });
    it("says what became of a code, in the system's words when it failed", () => {
        const m = {en: 'declined', de: 'abgelehnt'};
        expect(codeText({sgtin: 's', key: true, state: 'waiting'}, 'de', t)).toBe(
            'Code recorded - waiting for the device',
        );
        expect(codeText({sgtin: 's', key: true, state: 'paired'}, 'de', t)).toBe('Taught in');
        expect(codeText({sgtin: 's', key: true, state: 'failed', message: m}, 'de', t)).toBe('abgelehnt');
        expect(codeText({sgtin: 's', key: true, state: 'failed', message: m}, 'en', t)).toBe('declined');
        expect(codeText({sgtin: 's', key: true, state: 'failed'}, 'en', t)).toBe('Not taught in');
        expect(textOf(undefined, 'de')).toBe('');
    });
    it('splits the devices found into new ones and those that have a name', () => {
        const f = foundDevices(status, [dev('HmIP-RF/A'), dev('HmIP-RF/B', 'Lampe'), dev('HmIP-RF/C')]);
        expect(f.fresh.map((d) => d.id)).toEqual(['HmIP-RF/A']);
        expect(f.done.map((d) => d.id)).toEqual(['HmIP-RF/B']);
        expect(foundDevices(null, [dev('HmIP-RF/A')])).toEqual({fresh: [], done: []});
    });
});

describe('the way to the live scanner', () => {
    it('is the page over HTTPS on the default port, only from plain HTTP', () => {
        expect(httpsAddress('http://ccu.local/addons/logic/#/devices')).toBe(
            'https://ccu.local/addons/logic/#/devices',
        );
        expect(httpsAddress('http://10.0.0.2:8080/x')).toBe('https://10.0.0.2/x');
        expect(httpsAddress('https://ccu.local/')).toBeUndefined();
    });
    it("is the shell's address when the page is in its frame, else the page's", () => {
        const page = {location: {href: 'http://a/addons/logic/'}} as unknown as Window;
        expect(topHref({...page, top: {location: {href: 'http://a/#/addons/logic'}}} as unknown as Window)).toBe(
            'http://a/#/addons/logic',
        );
        expect(topHref({...page, top: null} as unknown as Window)).toBe('http://a/addons/logic/');
        const foreign = {
            ...page,
            get top(): Window {
                throw new Error('cross-origin');
            },
        } as unknown as Window;
        expect(topHref(foreign)).toBe('http://a/addons/logic/');
    });
});
