import {describe, expect, it} from 'vitest';

import {deviceOf, memberName, toggle, typeName, validName} from './groups.js';
import type {Device} from './model.js';

const t = (k: string) => k;
const dev = (o: Partial<Device>): Device => ({
    id: '',
    interface: 'HmIP-RF',
    address: 'A',
    type: 'HmIP-eTRV-2',
    name: '',
    firmware: '',
    update: false,
    rooms: [],
    functions: [],
    messages: [],
    channels: 1,
    channel_list: [],
    ...o,
});

describe('the groups', () => {
    it("names the types in the WebUI's words", () => {
        expect(typeName('Heating_Control', t)).toBe('Heating control');
        expect(typeName('HmIP-Heizungssteuerung', t)).toBe('HmIP heating control');
        expect(typeName('Light_Control', t)).toBe('Light_Control');
    });
    it('names a member by its device, a channel with its index', () => {
        const devices = [dev({address: 'A', name: 'Thermostat Bad'}), dev({address: 'G', group: true, name: 'Group'})];
        expect(memberName({id: 'A', serial: 'A', type: 'HmIP-eTRV-2'}, devices)).toBe('Thermostat Bad');
        expect(memberName({id: 'A:1', serial: 'A', type: 'HmIP-eTRV-2'}, devices)).toBe('Thermostat Bad:1');
        expect(memberName({id: 'B', serial: 'B', type: 'HM-CC-RT-DN'}, devices)).toBe('HM-CC-RT-DN B');
        expect(memberName({id: 'C', serial: '', type: ''}, devices)).toBe('C');
        expect(deviceOf({id: 'G', serial: 'G', type: ''}, devices)).toBeUndefined();
    });
    it('adds and removes members, and checks the name', () => {
        expect(toggle(['a'], 'b')).toEqual(['a', 'b']);
        expect(toggle(['a', 'b'], 'a')).toEqual(['b']);
        expect(validName(' Bad ')).toBe(true);
        expect(validName('  ')).toBe(false);
        expect(validName('x'.repeat(65))).toBe(false);
        expect(validName('a\nb')).toBe(false);
    });
});
