import {describe, expect, it} from 'vitest';

import type {Device} from './model.js';
import {configPending, guidanceOf, pendingDevice} from './pending.js';

const dev = (over: Partial<Device>): Device => ({
    id: `${over.interface ?? 'HmIP-RF'}/${over.address ?? 'A'}`,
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

// the devices of hm-simulator's lab and device fixtures, with the RX_MODE they answer
const wrc2 = dev({
    type: 'HMIP-WRC2',
    rx_mode: 4,
    channel_types: ['KEY_TRANSCEIVER'],
    power_params: ['LOW_BAT', 'OPERATING_VOLTAGE'],
});
const pdt = dev({type: 'HmIP-PDT', rx_mode: 0, channel_types: ['DIMMER_TRANSMITTER'], power_params: []});
const rtdn = dev({
    interface: 'BidCos-RF',
    address: 'RTD0000001',
    type: 'HM-CC-RT-DN',
    rx_mode: 14,
    channel_types: ['CLIMATECONTROL_RT_TRANSCEIVER', 'WEATHER'],
    power_params: ['LOWBAT'],
});
const plug = dev({
    interface: 'BidCos-RF',
    type: 'HM-LC-Sw1-Pl-2',
    rx_mode: 1,
    channel_types: ['SWITCH'],
    power_params: [],
});

describe('the config-pending guidance of a device', () => {
    it('an HmIP battery remote: press a key (LOW_BAT decides, not the loose RX_MODE)', () => {
        const g = guidanceOf(wrc2);
        expect(g.kind).toBe('key');
        expect(g.battery).toBe(true);
        expect(g.hint).toMatch(/system button/);
    });
    it('an HmIP mains actuator: it takes the data by itself', () => {
        expect(guidanceOf(pdt)).toMatchObject({kind: 'always', clearsByItself: true, battery: false});
        // RX_MODE 4 on a device without a battery parameter is not a battery device either
        expect(guidanceOf({...pdt, rx_mode: 4}).kind).toBe('always');
    });
    it('a Homematic wake-on-radio thermostat: the system wakes it', () => {
        const g = guidanceOf(rtdn);
        expect(g.kind).toBe('burst');
        expect(g.family).toBe('bidcos');
        expect(g.hint).toMatch(/teach-in button/);
    });
    it('a Homematic plug: always listening', () => {
        expect(guidanceOf(plug).kind).toBe('always');
    });
    it('an active low-battery message makes it a battery device whatever else is known', () => {
        expect(guidanceOf({...pdt, power_params: null, messages: ['LOW_BAT']}).battery).toBe(true);
        expect(guidanceOf({...plug, messages: ['LOWBAT']}).kind).not.toBe('always');
    });
    it('without RX_MODE, channels or power parameters it still answers', () => {
        const g = guidanceOf(dev({type: 'HmIP-XYZ', power_params: null}));
        expect(g.message).toBeTruthy();
        expect(guidanceOf(dev({interface: 'BidCos-Wired', type: 'HMW-IO-12-Sw7-DR'})).kind).toBe('wired');
    });
});

describe('the device as the notice takes it', () => {
    it('names it, keys it by its id and passes the live state', () => {
        const d = {...rtdn, name: 'Heizung Bad', messages: ['CONFIG_PENDING']};
        expect(configPending(d)).toBe(true);
        expect(pendingDevice(d)).toMatchObject({address: 'BidCos-RF/RTD0000001', name: 'Heizung Bad', pending: true});
        expect(pendingDevice(d).guidance?.kind).toBe('burst');
        expect(pendingDevice(plug)).toMatchObject({name: 'HM-LC-Sw1-Pl-2 A', pending: false});
    });
});
