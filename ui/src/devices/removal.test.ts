import {describe, expect, it} from 'vitest';

import type {Device, View} from './model.js';
import {
    callText,
    candidates,
    channelName,
    devicePath,
    FLAG_DEFER,
    FLAG_FORCE,
    FLAG_RESET,
    flagsOf,
    logicUses,
    linkText,
    replaceable,
    shownLinks,
    unreachable,
} from './removal.js';

const dev = (over: Partial<Device>): Device => ({
    id: 'BidCos-RF/A',
    interface: 'BidCos-RF',
    address: 'A',
    type: 'HM-LC-Sw1-Pl',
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

const view: View = {
    revision: 1,
    interfaces: [],
    rooms: [],
    functions: [],
    devices: [
        dev({
            name: 'Stehlampe',
            channel_list: [{address: 'A:1', index: 1, name: 'Stehlampe Schalter', rooms: [], functions: []}],
        }),
        dev({id: 'BidCos-RF/B', address: 'B', name: 'Taster'}),
        dev({id: 'HmIP-RF/B', interface: 'HmIP-RF', address: 'B', name: 'IP'}),
    ],
};

describe('removal', () => {
    it('makes the flags of a choice', () => {
        expect(flagsOf('reset', '')).toBe(FLAG_RESET);
        expect(flagsOf('remove', '')).toBe(0);
        expect(flagsOf('reset', 'defer')).toBe(FLAG_RESET | FLAG_DEFER);
        expect(flagsOf('remove', 'force')).toBe(FLAG_FORCE);
    });
    it('knows a device that cannot be reached and one that can be exchanged', () => {
        expect(unreachable(dev({messages: ['LOWBAT', 'UNREACH']}))).toBe(true);
        expect(unreachable(dev({messages: ['STICKY_UNREACH']}))).toBe(false);
        expect(replaceable(dev({}))).toBe(true);
        expect(replaceable(dev({interface: 'BidCos-Wired'}))).toBe(true);
        expect(replaceable(dev({interface: 'HmIP-RF'}))).toBe(false);
        expect(replaceable(dev({group: true}))).toBe(false);
        expect(replaceable(dev({foreign: true}))).toBe(false);
    });
    it('names the links by the channels the list knows', () => {
        expect(channelName(view, 'BidCos-RF', 'A:1')).toBe('Stehlampe Schalter');
        expect(channelName(view, 'BidCos-RF', 'B:2')).toBe('Taster:2');
        expect(channelName(view, 'BidCos-RF', 'B')).toBe('Taster');
        expect(channelName(view, 'BidCos-RF', 'X:1')).toBe('X:1');
        expect(channelName(view, 'HmIP-RF', 'B:1')).toBe('IP:1');
        expect(linkText(view, 'BidCos-RF', {sender: 'B:1', receiver: 'A:1'})).toBe('Taster:1 → Stehlampe Schalter');
        expect(linkText(view, 'BidCos-RF', {sender: 'B:1', receiver: 'A:1', name: 'Flur'})).toBe(
            'Flur (Taster:1 → Stehlampe Schalter)',
        );
        const links = [
            {sender: 'A:1', receiver: 'A:2', internal: true},
            {sender: 'B:1', receiver: 'A:1'},
        ];
        expect(shownLinks(links, false)).toEqual([links[1]]);
        expect(shownLinks(links, true)).toEqual(links);
    });
    it('finds the candidates and the paths', () => {
        expect(candidates(view, ['BidCos-RF/B', 'BidCos-RF/NOPE']).map((d) => d.id)).toEqual(['BidCos-RF/B']);
        expect(callText('A', 5)).toBe('deleteDevice("A", 5)');
        expect(devicePath(dev({address: 'A B'}), 'delete')).toBe('api/v1/devices/BidCos-RF/A%20B/delete');
        expect(devicePath(dev({}), 'replace')).toBe('api/v1/devices/BidCos-RF/A/replace');
    });
});

describe('logicUses', () => {
    const def = (key: string, name: string) => ({key, name, type: 'bool', visible: true});
    it('names programs, variables once and a helper as itself', () => {
        const u = logicUses(
            {
                programs: [{key: 'p1', name: 'Abends'}, {key: 'p2', name: ''}],
                variables: [{key: 'energie', name: 'Energie'}, {key: 'v1', name: 'Fenster'}, {key: 'v2', name: ''}],
            },
            {
                helpers: [{kind: 'energy', channel: 'HmIP-RF/X:6', variable: 'energie', name: 'Energie'}],
                variables: [
                    {channel: 'HmIP-RF/X:1', def: def('v1', 'Fenster'), value: true},
                    {channel: 'HmIP-RF/X:1', def: def('v3', 'Tür'), value: false},
                ],
            },
        );
        expect(u.programs).toEqual([{key: 'p1', name: 'Abends'}, {key: 'p2', name: 'p2'}]);
        expect(u.variables).toEqual([
            {key: 'v1', name: 'Fenster'},
            {key: 'v2', name: 'v2'},
            {key: 'v3', name: 'Tür'},
        ]);
        expect(u.helpers).toEqual([{key: 'energie', name: 'Energie'}]);
    });
    it('is empty before Logic answered', () => {
        expect(logicUses(null, {helpers: [{kind: 'energy', channel: 'c', variable: 'h', name: ''}], variables: []})).toEqual({
            programs: [],
            variables: [],
            helpers: [{key: 'h', name: 'h'}],
        });
    });
});
