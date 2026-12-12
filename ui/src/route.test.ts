import {describe, expect, it} from 'vitest';

import {currentHash, parseRoute, routeHash, sameRoute} from './route.js';

const TABS = ['programs', 'variables', 'history', 'import', 'settings'];

describe('parseRoute', () => {
    it.each([
        ['#/import', {tab: 'import', item: ''}],
        ['#import', {tab: 'import', item: ''}],
        ['#/import/', {tab: 'import', item: ''}],
        ['#/import?x=1', {tab: 'import', item: ''}],
        ['#/settings', {tab: 'settings', item: ''}],
        ['#/programs', {tab: 'programs', item: ''}],
        ['#/programs/licht-aus', {tab: 'programs', item: 'licht-aus'}],
        ['#/programs/licht-aus/more', {tab: 'programs', item: 'licht-aus'}],
        ['#/programs/licht-aus?x=1', {tab: 'programs', item: 'licht-aus'}],
        ['#/programs/t%C3%BCr%20auf', {tab: 'programs', item: 'tür auf'}],
        ['#/programs/%E0%A4%A', {tab: 'programs', item: ''}],
        ['#/history/markise', {tab: 'history', item: 'markise'}],
        // a variable's dialog; only the tabs that show one thing of many take a name
        ['#/variables/regen', {tab: 'variables', item: 'regen'}],
        ['#/settings/regen', {tab: 'settings', item: ''}],
        ['#/nothing', null],
        ['#/nothing/licht-aus', null],
        ['#/', null],
        ['#', null],
        ['', null],
        ['#/IMPORT', null],
    ])('%s -> %o', (hash, want) => {
        expect(parseRoute(hash, TABS)).toEqual(want);
    });
});

describe('routeHash', () => {
    it('round-trips', () => {
        for (const tab of TABS) expect(parseRoute(routeHash({tab, item: ''}), TABS)).toEqual({tab, item: ''});
        for (const item of ['licht-aus', 'tür auf', 'a/b?c#d']) {
            expect(parseRoute(routeHash({tab: 'programs', item}), TABS)).toEqual({tab: 'programs', item});
            expect(parseRoute(routeHash({tab: 'history', item}), TABS)).toEqual({tab: 'history', item});
        }
    });
    it('names a program only where the tab shows one', () => {
        expect(routeHash({tab: 'programs', item: 'licht-aus'})).toBe('#/programs/licht-aus');
        expect(routeHash({tab: 'programs', item: ''})).toBe('#/programs');
        expect(routeHash({tab: 'settings', item: 'licht-aus'})).toBe('#/settings');
    });
    it('compares routes by what the address would be', () => {
        expect(sameRoute({tab: 'settings', item: 'x'}, {tab: 'settings', item: ''})).toBe(true);
        expect(sameRoute({tab: 'programs', item: 'x'}, {tab: 'programs', item: ''})).toBe(false);
    });
});

describe('the direct links routes', () => {
    const tabs = ['programs', 'links', 'history'];
    it.each([
        ['#/links', {tab: 'links', item: ''}],
        ['#/links?device=HmIP-RF/0001', {tab: 'links', item: ''}],
        ['#/links/HmIP-RF/0001:1/0002:3', {tab: 'links', item: 'HmIP-RF/0001:1/0002:3'}],
        ['#/links/HmIP-RF/0001%3A1/0002%3A3', {tab: 'links', item: 'HmIP-RF/0001:1/0002:3'}],
        ['#/links/HmIP-RF/0001:1', {tab: 'links', item: ''}],
        ['#/links/HmIP-RF//0002:3', {tab: 'links', item: ''}],
        ['#/outputs/HmIP-RF/0014:1', {tab: 'links', item: 'outputs/HmIP-RF/0014:1'}],
        ['#/outputs/HmIP-RF', {tab: 'links', item: ''}],
        ['#/outputs/HmIP-RF/0014:5?rule=0014:8', {tab: 'links', item: 'outputs/HmIP-RF/0014:5?rule=0014:8'}],
        ['#/outputs/HmIP-RF/0014:5?other=1', {tab: 'links', item: 'outputs/HmIP-RF/0014:5'}],
        ['#/links/journal', {tab: 'links', item: 'journal'}],
        ['#/bridges', {tab: 'links', item: 'bridges'}],
        ['#/bridges/new', {tab: 'links', item: 'bridges/new'}],
        ['#/bridges/flur-3', {tab: 'links', item: 'bridges/flur-3'}],
        ['#/bridges/flur-3/x', {tab: 'links', item: ''}],
        ['#/bridges/%E0', {tab: 'links', item: ''}],
        ['#/links/journal/x', {tab: 'links', item: ''}],
        ['#/links/new', {tab: 'links', item: 'new'}],
        ['#/links/new?sender=HmIP-RF/0001:1&receiver=HmIP-RF/0002:3', {tab: 'links', item: 'new?sender=HmIP-RF/0001:1&receiver=HmIP-RF/0002:3'}],
    ])('%s -> %o', (hash, want) => {
        expect(parseRoute(hash, tabs)).toEqual(want);
    });
    it('has no outputs without the links tab', () => {
        expect(parseRoute('#/outputs/HmIP-RF/0014:1', ['programs'])).toBeNull();
    });
    it.each([
        [{tab: 'links', item: 'HmIP-RF/0001:1/0002:3'}, '#/links/HmIP-RF/0001:1/0002:3'],
        [{tab: 'links', item: 'outputs/HmIP-RF/0014:1'}, '#/outputs/HmIP-RF/0014:1'],
        [{tab: 'links', item: 'outputs/HmIP-RF/0014:5?rule=0014:8'}, '#/outputs/HmIP-RF/0014:5?rule=0014:8'],
        [{tab: 'links', item: 'BidCos-RF/A B:1/C:2'}, '#/links/BidCos-RF/A%20B:1/C:2'],
        [{tab: 'links', item: ''}, '#/links'],
        [{tab: 'links', item: 'journal'}, '#/links/journal'],
        [{tab: 'links', item: 'bridges'}, '#/bridges'],
        [{tab: 'links', item: 'bridges/new'}, '#/bridges/new'],
        [{tab: 'links', item: 'bridges/a b'}, '#/bridges/a%20b'],
        [{tab: 'links', item: 'new'}, '#/links/new'],
        [{tab: 'links', item: 'new?sender=HmIP-RF%2F0001%3A1'}, '#/links/new?sender=HmIP-RF%2F0001%3A1'],
    ])('%o -> %s', (route, hash) => {
        expect(routeHash(route)).toBe(hash);
        expect(parseRoute(hash, tabs)).toEqual(route);
    });
});

describe('an area that owns its part of the address', () => {
    const tabs = [...TABS, 'devices'];
    it.each([
        ['#/devices', ''],
        ['#/devices/', ''],
        ['#/devices/HmIP-RF/0001%20A', 'HmIP-RF/0001%20A'],
        ['#/devices/HmIP-RF/0001?tab=links', 'HmIP-RF/0001?tab=links'],
        ['#/devices?room=Flur', '?room=Flur'],
    ])('%s is the area with its rest %s as it stands', (hash, item) => {
        expect(parseRoute(hash, tabs)).toEqual({tab: 'devices', item});
        expect(routeHash({tab: 'devices', item})).toBe(hash.replace(/\/$/, ''));
    });
    it('is nothing while the page has no such area', () => {
        expect(parseRoute('#/devices/x', TABS)).toBeNull();
    });
    it('gives the rooms and functions and the groups places of their own, and puts their old addresses right', () => {
        const tabs = [...TABS, 'devices', 'rooms', 'groups'];
        expect(parseRoute('#/rooms', tabs)).toEqual({tab: 'rooms', item: ''});
        expect(parseRoute('#/groups', tabs)).toEqual({tab: 'groups', item: ''});
        expect(routeHash({tab: 'rooms', item: ''})).toBe('#/rooms');
        expect(parseRoute('#/devices/rooms', tabs)).toEqual({tab: 'rooms', item: ''});
        expect(parseRoute('#/devices/groups', tabs)).toEqual({tab: 'groups', item: ''});
        expect(currentHash('#/devices/rooms')).toBe('#/rooms');
        expect(currentHash('#devices/groups?x=1')).toBe('#/groups?x=1');
        // (a device of an interface called "rooms" would have an address after it)
        expect(currentHash('#/devices/rooms/1')).toBe('#/devices/rooms/1');
        expect(currentHash('#/devices/firmware')).toBe('#/devices/firmware');
        expect(currentHash('#/programs')).toBe('#/programs');
    });
});
