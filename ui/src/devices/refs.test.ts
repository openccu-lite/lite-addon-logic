import {describe, expect, it} from 'vitest';

import {byDevice, deviceOf, helperTitle, refsOf, variableHash, variablesByChannel, type Refs} from './refs.js';

const refs: Refs = {
    helpers: [{kind: 'energy', channel: 'HmIP-RF/000A:6', variable: 'energie', name: 'Energie Waschmaschine'}],
    variables: [
        {channel: 'HmIP-RF/000A:6', def: {key: 'b', name: 'B', type: 'bool'} as never, value: true},
        {channel: 'HmIP-RF/000A:1', def: {key: 'a', name: 'A', type: 'number'} as never, value: 3},
        {channel: 'HmIP-RF/000A', def: {key: 'd', name: 'D', type: 'string'} as never, value: 'x'},
        {channel: 'HmIP-RF/000A:1', def: {key: 'c', name: 'C', type: 'number'} as never, value: 4},
    ],
};

describe("Logic's references to the devices", () => {
    it('are grouped by device', () => {
        const m = byDevice(refs);
        expect(refsOf(m, 'HmIP-RF/000A').helpers).toHaveLength(1);
        expect(refsOf(m, 'HmIP-RF/000A').variables).toHaveLength(4);
        expect(refsOf(m, 'HmIP-RF/NONE')).toEqual({helpers: [], variables: []});
        expect(byDevice(null).size).toBe(0);
        expect(deviceOf('BidCos-RF/ABC:12')).toBe('BidCos-RF/ABC');
    });
    it('name the helper and link the variable', () => {
        expect(helperTitle(refs.helpers)).toContain('Energie Waschmaschine');
        expect(variableHash('a b')).toBe('#/variables/a%20b');
    });
    it('list the variables by channel, the device first', () => {
        expect(variablesByChannel(refs.variables).map(([c, vs]) => [c, vs.map((v) => v.def.key)])).toEqual([
            ['HmIP-RF/000A', ['d']],
            ['HmIP-RF/000A:1', ['a', 'c']],
            ['HmIP-RF/000A:6', ['b']],
        ]);
    });
});
