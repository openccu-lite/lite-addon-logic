import {describe, expect, it} from 'vitest';

import {
    deviceHash,
    format,
    listHash,
    NO_QUERY,
    TAXONOMY_HASH,
    FIRMWARE_HASH,
    GROUPS_HASH,
    PAGES,
    parse,
    parseRoute,
    routeHash,
    START,
    teachInHash,
} from './route.js';

describe('the page in the address', () => {
    it('reads every spelling of a page', () => {
        expect(parseRoute('#devices')).toBe('devices');
        expect(parseRoute('#/devices?q=bad')).toBe('devices');
        expect(parseRoute('#/devices/HmIP-RF/000A00000001')).toBe('devices');
    });
    it('knows no other page', () => {
        expect(parseRoute('')).toBeNull();
        expect(parseRoute('#/programs')).toBeNull();
        expect(parseRoute('#/links')).toBeNull();
    });
    it('writes the hash of every page, which reads back as that page', () => {
        for (const p of PAGES) expect(parseRoute(routeHash(p))).toBe(p);
        expect(START).toBe('devices');
    });
    it("reads and writes the list's query and view", () => {
        const r = parse('#/devices?q=k%C3%BCche&filter=service&room=room%2Fkueche&func=function%2Flicht&view=rooms');
        expect(r).toEqual({
            page: 'devices',
            device: '',
            query: {q: 'küche', filter: 'service', room: 'room/kueche', func: 'function/licht'},
            rooms: true,
        });
        expect(parse(format(r))).toEqual(r);
        expect(parse('#/devices?filter=bogus').query.filter).toBe('all');
        expect(format(parse('#/devices'))).toBe('#/devices');
        expect(parse('')).toEqual({page: 'devices', device: '', query: NO_QUERY, rooms: false});
    });
    it('opens the teach-in dialog over the list as it is, and leads back to it', () => {
        const r = parse('#/devices?q=bad&view=rooms');
        const h = teachInHash(r);
        expect(h).toBe('#/devices/teach-in?q=bad&view=rooms');
        expect(parse(h)).toEqual({...r, teachIn: true});
        expect(listHash(parse(h))).toBe('#/devices?q=bad&view=rooms');
    });
    it("opens a channel's device (occulited's Status page, Logic)", () => {
        expect(parse('#/devices/HmIP-RF/000A00000001:3').device).toBe('HmIP-RF/000A00000001');
        expect(parse('#/devices/BidCos-RF/LEQ0000001%3A0?q=x').device).toBe('BidCos-RF/LEQ0000001');
        expect(parse('#/devices/VirtualDevices/INT0000001:12').device).toBe('VirtualDevices/INT0000001');
        // only a trailing channel number is cut
        expect(parse('#/devices/X/a:b').device).toBe('X/a:b');
    });

    it('names a device by its interface and serial number', () => {
        expect(deviceHash('HmIP-RF/000A00000001')).toBe('#/devices/HmIP-RF/000A00000001');
        expect(parse('#/devices/HmIP-RF/000A00000001').device).toBe('HmIP-RF/000A00000001');
        expect(parse('#/devices/Odd%20If/a%2Fb').device).toBe('Odd If/a/b');
        expect(parse('#/devices/%E0/x').device).toBe('%E0/x');
        expect(parse('#/devices/HmIP-RF').device).toBe('');
        expect(parse('#/devices/HmIP-RF/:3').device).toBe('');
    });

    it("keeps the list's query on a device's page, so the way back restores it after a reload", () => {
        const list = parse('#/devices?q=bad&filter=service&view=rooms');
        const hash = deviceHash('HmIP-RF/000A00000001', list);
        expect(hash).toBe('#/devices/HmIP-RF/000A00000001?q=bad&filter=service&view=rooms');
        const page = parse(hash);
        expect(page.device).toBe('HmIP-RF/000A00000001');
        expect(listHash(page)).toBe('#/devices?q=bad&filter=service&view=rooms');
        expect(listHash(parse('#/devices/HmIP-RF/1'))).toBe('#/devices');
    });

    it('names the editor of the rooms and functions', () => {
        const r = parse(TAXONOMY_HASH);
        expect(r).toEqual({page: 'devices', device: '', taxonomy: true, query: NO_QUERY, rooms: false});
        expect(format(r)).toBe('#/rooms');
        // (its former address below the devices names it still)
        expect(parse('#/devices/rooms')).toEqual(r);
        expect(listHash(r)).toBe('#/devices');
    });
    it('names the heating groups', () => {
        const r = parse(GROUPS_HASH);
        expect(r).toEqual({page: 'devices', device: '', groups: true, query: NO_QUERY, rooms: false});
        expect(format(r)).toBe('#/groups');
        expect(parse('#/devices/groups')).toEqual(r);
        expect(listHash(r)).toBe('#/devices');
    });
    it('names the device firmware', () => {
        const r = parse(FIRMWARE_HASH);
        expect(r).toEqual({page: 'devices', device: '', firmware: true, query: NO_QUERY, rooms: false});
        expect(format(r)).toBe('#/devices/firmware');
        expect(listHash(r)).toBe('#/devices');
    });
});
