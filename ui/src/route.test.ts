import {describe, expect, it} from 'vitest';

import {parseRoute, routeHash, sameRoute} from './route.js';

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
        // only the tabs that show one program of many take a name
        ['#/variables/regen', {tab: 'variables', item: ''}],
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
