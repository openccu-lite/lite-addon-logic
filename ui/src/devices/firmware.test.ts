import {describe, expect, it} from 'vitest';

import {
    availableOf,
    batchRuns,
    eta,
    firmwareDevices,
    fwFilter,
    fwState,
    hasUpdate,
    hint,
    isRunning,
    itemsById,
    newer,
    pill,
    startable,
    type FwDevice,
    type Item,
    type Status,
} from './firmware.js';

const t = (k: string, v?: Record<string, string | number>) =>
    k.replace(/\{(\w+)\}/g, (_, n: string) => String(v?.[n] ?? ''));

const dev = (o: Partial<FwDevice>): FwDevice => ({
    id: `${o.interface ?? 'HmIP-RF'}/${o.address ?? 'A'}`,
    interface: 'HmIP-RF',
    address: 'A',
    type: 'HmIP-X',
    name: '',
    firmware: '1.0.0',
    update: false,
    rooms: [],
    functions: [],
    messages: [],
    channels: 1,
    channel_list: [],
    ...o,
});

describe('versions', () => {
    it('compares number by number, major.minor against a longer one', () => {
        expect(newer('1.10.0', '1.9.2')).toBe(true);
        expect(newer('1.2', '1.2.5')).toBe(false);
        expect(newer('2.0', '1.9')).toBe(true);
        expect(newer('1.0', '1.0')).toBe(false);
        expect(newer('x', '0')).toBe(false);
    });
});

describe('the state of a device', () => {
    it('reads the interface, the transfer and eQ-3', () => {
        expect(fwState(dev({stale: true}))).toBe('unknown');
        expect(fwState(dev({}), {not_updatable: true})).toBe('not-updatable');
        expect(fwState(dev({update_state: 'READY_FOR_UPDATE'}))).toBe('ready');
        expect(fwState(dev({update_state: 'DO_UPDATE_PENDING'}))).toBe('pending');
        expect(fwState(dev({update_state: 'PERFORMING_UPDATE'}))).toBe('installing');
        expect(fwState(dev({update_state: 'NEW_FIRMWARE_AVAILABLE'}))).toBe('transfer-waits');
        expect(fwState(dev({update_state: 'DELIVER_FIRMWARE_IMAGE'}))).toBe('transferring');
        expect(fwState(dev({update_state: 'NEW_FIRMWARE_AVAILABLE', transfer: {state: 'running', percent: 3}}))).toBe(
            'transferring',
        );
        expect(fwState(dev({update_state: 'NEW_FIRMWARE_AVAILABLE', transfer: {state: 'running', percent: -1}}))).toBe(
            'transfer-waits',
        );
        expect(fwState(dev({update_state: 'DELIVER_FIRMWARE_IMAGE', transfer: {state: 'paused', percent: 3}}))).toBe(
            'paused',
        );
        expect(
            fwState(dev({update_state: 'DELIVER_FIRMWARE_IMAGE', transfer: {state: 'interrupted', percent: 3}})),
        ).toBe('interrupted');
        expect(fwState(dev({interface: 'BidCos-RF', firmware: '2.8', available_firmware: '2.11'}))).toBe('available');
        expect(fwState(dev({interface: 'BidCos-RF', firmware: '2.8', available_firmware: '0.0.0'}))).toBe('current');
        expect(fwState(dev({update_state: 'UP_TO_DATE'}), {latest: '1.2.0'})).toBe('fetch');
        expect(fwState(dev({update_state: 'UP_TO_DATE'}), {latest: '1.0.0'})).toBe('current');
        expect(fwState(dev({update_state: 'LIVE_UP_TO_DATE', available_firmware: '1.0.0'}))).toBe('current');
        expect(fwState(dev({type: 'HmIP-HAP', firmware: '2.2.18', update_state: 'LIVE_NEW_FIRMWARE_AVAILABLE'}))).toBe(
            'ready',
        );
        expect(fwState(dev({type: 'HmIP-HAP', firmware: '2.0.4', update_state: 'LIVE_NEW_FIRMWARE_AVAILABLE'}))).toBe(
            'unsupported',
        );
        expect(fwState(dev({type: 'HmIP-HAP2', update_state: 'LIVE_NEW_FIRMWARE_AVAILABLE'}))).toBe('automatic');
        expect(fwState(dev({update_state: 'LIVE_DELIVER_FIRMWARE_IMAGE'}))).toBe('installing');
        // rfd's update states are none: a BidCos device goes by its offer
        expect(
            fwState(
                dev({
                    interface: 'BidCos-RF',
                    firmware: '1.0',
                    available_firmware: '1.1',
                    update_state: 'NEW_FIRMWARE_AVAILABLE',
                }),
            ),
        ).toBe('available');
    });
    it('starts what is ready or offered', () => {
        expect(startable(dev({update_state: 'READY_FOR_UPDATE'}))).toBe(true);
        expect(startable(dev({interface: 'BidCos-RF', firmware: '1.0', available_firmware: '1.1'}))).toBe(true);
        expect(startable(dev({update_state: 'DELIVER_FIRMWARE_IMAGE'}))).toBe(false);
        expect(hasUpdate(dev({update_state: 'DELIVER_FIRMWARE_IMAGE'}))).toBe(true);
        expect(hasUpdate(dev({}))).toBe(false);
        expect(isRunning(dev({update_state: 'PERFORMING_UPDATE'}))).toBe(true);
        expect(isRunning(dev({}), undefined, {id: 'x', state: 'queued'})).toBe(true);
        expect(isRunning(dev({}), undefined, {id: 'x', state: 'waiting'})).toBe(true);
        expect(isRunning(dev({}), undefined, {id: 'x', state: 'running'})).toBe(true);
        expect(isRunning(dev({}), undefined, {id: 'x', state: 'done'})).toBe(false);
    });
    it('leaves the groups and the foreign devices out', () => {
        expect(
            firmwareDevices([dev({}), dev({address: 'G', group: true}), dev({address: 'F', foreign: true})]).map(
                (d) => d.address,
            ),
        ).toEqual(['A']);
    });
});

describe('the pill and the hint', () => {
    const words = (d: FwDevice, info?: Parameters<typeof pill>[1], item?: Item) => pill(d, info, item, t);
    it('says the batch first, then the device', () => {
        expect(words(dev({}), undefined, {id: 'x', state: 'queued'})).toEqual({key: 'In the queue', tone: 'info'});
        expect(words(dev({}), undefined, {id: 'x', state: 'waiting'}).tone).toBe('warn');
        expect(words(dev({}), undefined, {id: 'x', state: 'running'}).key).toBe('Being updated');
        expect(words(dev({update_state: 'READY_FOR_UPDATE'}), undefined, {id: 'x', state: 'failed'}).key).toBe(
            'Update failed',
        );
        expect(words(dev({}), undefined, {id: 'x', state: 'failed'}).key).toBe('Up to date');
        expect(words(dev({stale: true})).key).toBe('Unknown');
        expect(words(dev({}), {not_updatable: true}).key).toBe('Not updatable over the air');
        expect(words(dev({interface: 'BidCos-RF', firmware: '1.0', available_firmware: '1.1'})).key).toBe(
            'Update available',
        );
        expect(words(dev({update_state: 'NEW_FIRMWARE_AVAILABLE'})).key).toBe('Waits for the transfer');
        expect(
            words(dev({update_state: 'DELIVER_FIRMWARE_IMAGE', transfer: {state: 'running', percent: 37}})).key,
        ).toBe('Being transferred · 37 %');
        expect(words(dev({update_state: 'DELIVER_FIRMWARE_IMAGE'})).key).toBe('Being transferred');
        expect(words(dev({update_state: 'DELIVER_FIRMWARE_IMAGE', transfer: {state: 'paused', percent: 3}})).key).toBe(
            'Transfer paused',
        );
        expect(
            words(dev({update_state: 'DELIVER_FIRMWARE_IMAGE', transfer: {state: 'interrupted', percent: 3}})).key,
        ).toBe('Transfer interrupted');
        expect(words(dev({update_state: 'READY_FOR_UPDATE'})).key).toBe('Ready to install');
        expect(words(dev({update_state: 'DO_UPDATE_PENDING'})).key).toBe('Waits for the device');
        expect(words(dev({update_state: 'PERFORMING_UPDATE'})).key).toBe('Being installed');
        expect(words(dev({}), {latest: '2.0.0'}).key).toBe('Newer at eQ-3');
        expect(words(dev({type: 'HmIP-HAP2', update_state: 'LIVE_NEW_FIRMWARE_AVAILABLE'})).key).toBe('Updates itself');
        expect(
            words(dev({type: 'HmIP-HAP', firmware: '1.4.0', update_state: 'LIVE_NEW_FIRMWARE_AVAILABLE'})).tone,
        ).toBe('warn');
        expect(words(dev({})).tone).toBe('ok');
    });
    it('says what to do', () => {
        const say = (d: FwDevice, info?: Parameters<typeof hint>[1], item?: Item) => hint(d, info, item, t);
        expect(say(dev({}), undefined, {id: 'x', state: 'failed', error: 'down'})).toBe('The system answered: down');
        expect(say(dev({}), undefined, {id: 'x', state: 'failed'})).toBe('The device refused the update.');
        expect(say(dev({}), undefined, {id: 'x', state: 'skipped', reason: 'transferring'})).toMatch(
            /still being transferred/,
        );
        expect(say(dev({update_state: 'DO_UPDATE_PENDING'}))).toMatch(/system button/);
        expect(
            say(
                dev({
                    update_state: 'DELIVER_FIRMWARE_IMAGE',
                    transfer: {state: 'running', percent: 3, eta_seconds: 600},
                }),
            ),
        ).toBe('about 10 min left');
        expect(
            say(
                dev({
                    update_state: 'DELIVER_FIRMWARE_IMAGE',
                    transfer: {state: 'running', percent: 3, eta_seconds: null},
                }),
            ),
        ).toMatch(/8 to 42 hours/);
        expect(say(dev({update_state: 'NEW_FIRMWARE_AVAILABLE'}))).toMatch(/one device after the other/);
        expect(say(dev({update_state: 'DELIVER_FIRMWARE_IMAGE', transfer: {state: 'paused', percent: 3}}))).toMatch(
            /radio has been busy/,
        );
        expect(
            say(
                dev({
                    update_state: 'DELIVER_FIRMWARE_IMAGE',
                    transfer: {state: 'interrupted', percent: 3, reason: 'unreachable'},
                }),
            ),
        ).toMatch(/could not be reached/);
        expect(say(dev({update_state: 'DELIVER_FIRMWARE_IMAGE', transfer: {state: 'interrupted', percent: 3}}))).toBe(
            'The system continues by itself.',
        );
        expect(say(dev({interface: 'BidCos-RF', firmware: '1.0', available_firmware: '1.1'}))).toMatch(
            /configuration button/,
        );
        expect(say(dev({interface: 'BidCos-Wired', firmware: '1.0', available_firmware: '1.1'}))).toBe('');
        expect(say(dev({}), {latest: '2.0.0'})).toMatch(/Updates/);
        expect(say(dev({}))).toBe('');
        expect(say(dev({type: 'HmIP-HAP2', update_state: 'LIVE_NEW_FIRMWARE_AVAILABLE'}))).toMatch(/automatically/);
        expect(say(dev({type: 'HmIP-HAP', firmware: '1.4.0', update_state: 'LIVE_NEW_FIRMWARE_AVAILABLE'}))).toMatch(
            /does not support/,
        );
    });
    it('gives the time left in minutes, then hours', () => {
        expect(eta(10, t)).toBe('about 1 min left');
        expect(eta(7140, t)).toBe('about 119 min left');
        expect(eta(36000, t)).toBe('about 10 h left');
    });
    it("shows the offer, else eQ-3's newer version", () => {
        expect(availableOf(dev({interface: 'BidCos-RF', firmware: '1.0', available_firmware: '1.1'}))).toBe('1.1');
        expect(availableOf(dev({available_firmware: '1.0.0'}), {latest: '1.4.0'})).toBe('1.4.0');
        expect(availableOf(dev({available_firmware: '0.0.0'}))).toBe('');
    });
});

describe('the batch and the chips', () => {
    it('knows whether it runs', () => {
        const batch: Item[] = [
            {id: 'a', state: 'done'},
            {id: 'b', state: 'queued'},
        ];
        expect(batchRuns(batch)).toBe(true);
        expect(batchRuns([{id: 'a', state: 'done'}])).toBe(false);
        expect(itemsById(batch).get('b')?.state).toBe('queued');
    });
    it('filters by chip', () => {
        const list = [
            dev({address: 'A', update_state: 'READY_FOR_UPDATE'}),
            dev({address: 'B'}),
            dev({address: 'C', update_state: 'PERFORMING_UPDATE'}),
            dev({address: 'D'}),
        ];
        const s: Status = {fetch: true, devices: {}, batch: [{id: 'HmIP-RF/D', state: 'queued'}]};
        expect(fwFilter(list, 'update', s).map((d) => d.address)).toEqual(['A', 'C', 'D']);
        expect(fwFilter(list, 'running', s).map((d) => d.address)).toEqual(['C', 'D']);
        expect(fwFilter(list, 'all', null)).toHaveLength(4);
        expect(fwFilter(list, 'update', null).map((d) => d.address)).toEqual(['A', 'C']);
    });
});
