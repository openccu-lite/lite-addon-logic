import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest';

import {loadPrefs, setExpert, userPrefs} from './prefs.svelte.js';

const store = new Map<string, string>();
const fetchMock = vi.fn();

beforeEach(() => {
    store.clear();
    fetchMock.mockReset();
    vi.stubGlobal('fetch', fetchMock);
    vi.stubGlobal('localStorage', {getItem: (k: string) => store.get(k) ?? null, setItem: (k: string, v: string) => store.set(k, v)});
    Object.assign(userPrefs, {expert: false, kept: 'account', loaded: false, all: {}});
});
afterEach(() => vi.unstubAllGlobals());

const answer = (status: number, body: unknown) => new Response(JSON.stringify(body), {status, headers: {'Content-Type': 'application/json'}});

describe('the account settings', () => {
    it('reads the expert view from the account', async () => {
        fetchMock.mockResolvedValueOnce(answer(200, {expert: true, other: 1}));
        await loadPrefs();
        expect(userPrefs).toMatchObject({expert: true, kept: 'account', loaded: true, all: {expert: true, other: 1}});
    });
    it('takes the browser where the account says nothing', async () => {
        store.set('logic.links.expert', '1');
        fetchMock.mockResolvedValueOnce(answer(200, []));
        await loadPrefs();
        expect(userPrefs).toMatchObject({expert: true, kept: 'account', all: {}});
    });
    it('falls back to the browser where the account cannot be read', async () => {
        store.set('logic.links.expert', '0');
        fetchMock.mockResolvedValueOnce(answer(409, {error: 'no-account', message: 'x'}));
        await loadPrefs();
        expect(userPrefs).toMatchObject({expert: false, kept: 'browser', loaded: true});
    });
    it('keeps the switch with the account, the other settings untouched', async () => {
        userPrefs.all = {other: 1};
        fetchMock.mockResolvedValueOnce(answer(200, {other: 1, expert: true}));
        await setExpert(true);
        expect(JSON.parse(fetchMock.mock.calls[0]?.[1].body)).toEqual({other: 1, expert: true});
        expect(userPrefs).toMatchObject({expert: true, kept: 'account'});
    });
    it('keeps it in the browser without an account', async () => {
        fetchMock.mockResolvedValueOnce(answer(409, {error: 'no-account', message: 'x'}));
        await setExpert(true);
        expect(store.get('logic.links.expert')).toBe('1');
        expect(userPrefs).toMatchObject({expert: true, kept: 'browser'});
    });
    it('survives a browser that keeps nothing', async () => {
        vi.stubGlobal('localStorage', {
            getItem: () => {
                throw new Error('no');
            },
            setItem: () => {
                throw new Error('no');
            },
        });
        fetchMock.mockRejectedValue(new Error('offline'));
        await loadPrefs();
        expect(userPrefs.expert).toBe(false);
        await setExpert(true);
        expect(userPrefs.kept).toBe('browser');
    });
});
