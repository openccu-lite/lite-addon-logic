import {describe, expect, it} from 'vitest';

import {
    byRoom,
    counts,
    descriptionOf,
    displayName,
    downFamilies,
    familyOf,
    isNew,
    listed,
    messageState,
    nodeName,
    passes,
    search,
    select,
    stateOf,
    stateTexts,
    type Device,
    type View,
} from './model.js';

const t = (k: string, v?: Record<string, string | number>) => `«${k}»${v ? JSON.stringify(v) : ''}`;
const dev = (over: Partial<Device>): Device => ({
    id: `HmIP-RF/${over.address ?? 'A'}`,
    interface: 'HmIP-RF',
    address: 'A',
    type: 'HmIP-BBL',
    name: '',
    firmware: '1.0',
    update: false,
    rooms: [],
    functions: [],
    messages: [],
    channels: 2,
    channel_list: [],
    ...over,
});

const devices = [
    dev({
        address: 'R1',
        name: 'Rollladen Wohnzimmer',
        rooms: ['room/wohnzimmer'],
        functions: ['function/verschluss'],
        description: {de: 'Jalousieaktor', en: 'Blind actuator'},
    }),
    dev({
        interface: 'BidCos-RF',
        id: 'BidCos-RF/F1',
        address: 'F1',
        type: 'HM-Sec-SC',
        name: 'Fensterkontakt Küche',
        rooms: ['room/kueche'],
        messages: ['LOWBAT'],
    }),
    dev({address: 'W1', type: 'HMIP-WRC2', name: '', new: true, update: true}),
    dev({
        interface: 'VirtualDevices',
        id: 'VirtualDevices/INT1',
        address: 'INT1',
        type: 'HmIP-HEATING',
        name: '',
        group: true,
        rooms: ['room/og/bad', 'room/gone'],
    }),
    dev({interface: 'CUxD', id: 'CUxD/X', address: 'X', type: 'CUX', foreign: true}),
];
const view: View = {
    revision: 3,
    devices,
    interfaces: [
        {name: 'BidCos-RF', up: true, devices: 1},
        {name: 'VirtualDevices', up: false, devices: 1},
        {name: 'HmIP-RF', up: false, devices: 2},
        {name: 'CUxD', up: false, devices: 1},
    ],
    rooms: [
        {id: 'room/wohnzimmer', name: {de: 'Wohnzimmer', en: 'Living room'}},
        {id: 'room/kueche', name: {de: 'Küche', en: 'Kitchen'}},
        {id: 'room/og/bad', name: {de: 'OG › Bad', en: 'Upper › Bath'}},
        {id: 'room/leer', name: {de: 'Leer'}},
    ],
    functions: [{id: 'function/verschluss', name: {de: 'Verschluss', en: 'Closure'}}],
};
const all = {q: '', filter: 'all' as const, room: '', func: ''};

describe('the device list', () => {
    it('names a device nobody named as the WebUI does: type and serial number', () => {
        expect(displayName(devices[0]!)).toBe('Rollladen Wohnzimmer');
        expect(displayName(devices[2]!)).toBe('HMIP-WRC2 W1');
    });
    it('leaves the foreign interfaces to the expert mode', () => {
        expect(listed(devices).map((d) => d.address)).toEqual(['R1', 'F1', 'W1', 'INT1']);
        // expert mode shows the foreign interfaces' devices too
        expect(listed(devices, true).length).toBe(devices.length);
        expect(select(view, all, 'de', true).length).toBe(devices.length);
    });
    it('searches name, type, serial number, description, room and function, every word, case and accents ignored', () => {
        const q = (s: string, lang = 'de') => search(listed(devices), s, view, lang).map((d) => d.address);
        expect(q('')).toEqual(['R1', 'F1', 'W1', 'INT1']);
        expect(q('  ')).toHaveLength(4);
        expect(q('kuche')).toEqual(['F1']);
        expect(q('kitchen', 'en')).toEqual(['F1']);
        expect(q('hmip')).toEqual(['R1', 'W1', 'INT1']);
        expect(q('hmip w1')).toEqual(['W1']);
        expect(q('jalousie')).toEqual(['R1']);
        expect(q('blind', 'en')).toEqual(['R1']);
        expect(q('verschluss')).toEqual(['R1']);
        expect(q('bad')).toEqual(['INT1']);
        expect(q('nichts')).toEqual([]);
    });
    it('counts and filters by the chips: Posteingang, Servicemeldungen, Update verfügbar', () => {
        expect(counts(listed(devices))).toEqual({all: 4, inbox: 1, service: 1, update: 1});
        expect(isNew(devices[2]!)).toBe(true);
        expect(isNew(devices[3]!)).toBe(false); // a group
        expect(isNew(dev({stale: true, new: true}))).toBe(false);
        // without a name, but there before the addon first looked: not new
        expect(isNew(dev({name: ''}))).toBe(false);
        expect(isNew(dev({name: 'x', new: true}))).toBe(false);
        expect(passes(devices[1]!, 'service')).toBe(true);
        expect(passes(devices[1]!, 'update')).toBe(false);
        expect(select(view, {...all, filter: 'inbox'}, 'de').map((d) => d.address)).toEqual(['W1']);
        expect(select(view, {...all, room: 'room/kueche'}, 'de').map((d) => d.address)).toEqual(['F1']);
        expect(select(view, {...all, func: 'function/verschluss'}, 'de').map((d) => d.address)).toEqual(['R1']);
        expect(select(view, {...all, q: 'rollladen', filter: 'service'}, 'de')).toEqual([]);
    });
    it("groups by room in the rooms' order, a device in each of its rooms, those without one last", () => {
        const g = byRoom(listed(devices), view, 'de', t);
        expect(g.map((x) => [x.id, x.name, x.devices.map((d) => d.address)])).toEqual([
            ['room/wohnzimmer', 'Wohnzimmer', ['R1']],
            ['room/kueche', 'Küche', ['F1']],
            ['room/og/bad', 'OG › Bad', ['INT1']],
            ['room/gone', 'gone', ['INT1']],
            ['', '«Without a room»', ['W1']],
        ]);
        expect(byRoom([devices[0]!], view, 'en', t).map((x) => x.name)).toEqual(['Living room']);
    });
    it('names rooms by language, English behind it, the path when unknown', () => {
        expect(nodeName(view.rooms, 'room/leer', 'en')).toBe('Leer');
        expect(nodeName(view.rooms, 'room/kueche', 'fr')).toBe('Kitchen');
        expect(nodeName(view.rooms, 'room/a/b', 'de')).toBe('b');
        expect(descriptionOf(devices[0]!, 'fr')).toBe('Blind actuator');
        expect(descriptionOf(devices[2]!, 'de')).toBe('');
    });
    it('names a part of the system that is down by the family a user knows', () => {
        expect(familyOf('BidCos-RF', t)).toBe('Homematic');
        expect(familyOf('HmIP-RF', t)).toBe('Homematic IP');
        expect(familyOf('BidCos-Wired', t)).toBe('Homematic Wired');
        expect(familyOf('VirtualDevices', t)).toBe('«Groups»');
        expect(familyOf('CUxD', t)).toBe('CUxD');
        expect(downFamilies(view, t)).toEqual(['Homematic IP', '«Groups»']);
        // the whole system down is one notice of its own
        expect(downFamilies({...view, system_error: 'x'}, t)).toEqual([]);
    });
});

describe("a device's state", () => {
    it("is the weightiest message in the WebUI's words", () => {
        expect(stateOf(dev({}))).toEqual({key: 'OK', tone: 'ok'});
        expect(stateOf(dev({stale: true, messages: ['UNREACH']}))).toEqual({key: 'Unknown', tone: 'muted'});
        expect(stateOf(dev({messages: ['LOWBAT', 'UNREACH']})).key).toBe('Device communication disturbed');
        expect(stateOf(dev({messages: ['LOW_BAT', 'CONFIG_PENDING']})).key).toBe('Battery status low');
        expect(stateOf(dev({messages: ['STICKY_SABOTAGE']})).tone).toBe('error');
        expect(stateOf(dev({messages: ['ERROR_OVERHEAT']})).key).toBe('Fault');
        expect(stateOf(dev({messages: ['STICKY_UNREACH']})).key).toBe('Device communication has been disturbed');
        expect(stateOf(dev({messages: ['CONFIG_PENDING']})).key).toBe('Configuration data ready for transmission');
        expect(stateOf(dev({messages: ['UPDATE_PENDING']}))).toEqual({key: 'Update available', tone: 'info'});
        expect(stateOf(dev({update: true}))).toEqual({key: 'Update available', tone: 'info'});
        expect(stateOf(dev({messages: ['SOMETHING']}))).toEqual({key: 'SOMETHING', tone: 'warn'});
        expect(messageState('DEVICE_IN_BOOTLOADER').key).toBe('Fault');
    });
    it('lists every message once for the tooltip', () => {
        expect(stateTexts(dev({messages: ['LOWBAT', 'LOW_BAT', 'UPDATE_PENDING'], update: true}), t)).toEqual([
            '«Battery status low»',
            '«Update available»',
        ]);
        expect(stateTexts(dev({}), t)).toEqual([]);
    });
});
