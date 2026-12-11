import {addMessages, i18n} from 'occulite-ui/i18n';
import {afterEach, beforeAll, beforeEach, describe, expect, it, vi} from 'vitest';

import {MESSAGES} from './messages.js';
import {deviceKey, guidanceOf, guidanceText, pendingStates, setPendingInterval, watchPending, type PendingDeviceState} from './pending-watch.svelte.js';

const fetchMock = vi.fn();
const answer = (status: number, body: unknown) => new Response(JSON.stringify(body), {status, headers: {'Content-Type': 'application/json'}});
const dev = (address: string, pending: boolean, more: Partial<PendingDeviceState> = {}): PendingDeviceState => ({interface: 'HmIP-RF', address, pending, channels: [], ...more});

beforeAll(() => addMessages(MESSAGES));
beforeEach(() => {
    vi.useFakeTimers();
    fetchMock.mockReset();
    vi.stubGlobal('fetch', fetchMock);
    setPendingInterval(1000);
    i18n.language = 'en';
});
afterEach(() => {
    vi.useRealTimers();
    vi.unstubAllGlobals();
});

const asked = () => fetchMock.mock.calls.map((c) => decodeURIComponent(String(c[0])).replace(/^.*\?/, ''));

describe('the live config pending', () => {
    it('asks once for every device watched, again and again until nothing is watched', async () => {
        fetchMock.mockImplementation(async () => answer(200, {devices: [dev('A', true), dev('B', false)]}));
        const stopA = watchPending(['HmIP-RF/A']);
        const stopB = watchPending(['HmIP-RF/A', 'HmIP-RF/B']);
        await vi.advanceTimersByTimeAsync(0);
        expect(asked()).toEqual(['device=HmIP-RF/A&device=HmIP-RF/B']);
        expect(pendingStates['HmIP-RF/A']!.pending).toBe(true);
        expect(pendingStates['HmIP-RF/B']!.pending).toBe(false);
        await vi.advanceTimersByTimeAsync(1000);
        expect(fetchMock).toHaveBeenCalledTimes(2);
        // a device watched twice is asked until both let go
        stopB();
        await vi.advanceTimersByTimeAsync(1000);
        expect(asked()[2]).toBe('device=HmIP-RF/A');
        // nothing new to watch: no ask out of turn
        const again = watchPending(['HmIP-RF/A']);
        await vi.advanceTimersByTimeAsync(0);
        expect(fetchMock).toHaveBeenCalledTimes(3);
        again();
        stopA();
        await vi.advanceTimersByTimeAsync(5000);
        expect(fetchMock).toHaveBeenCalledTimes(3);
    });
    it('keeps asking when an ask fails, and never twice at once', async () => {
        let release: () => void = () => {};
        fetchMock.mockImplementationOnce(async () => answer(502, {error: 'down'}));
        fetchMock.mockImplementationOnce(() => new Promise<Response>((res) => (release = () => res(answer(200, {devices: [dev('C', true)]})))));
        const stop = watchPending(['HmIP-RF/C']);
        await vi.advanceTimersByTimeAsync(0);
        await vi.advanceTimersByTimeAsync(1000);
        expect(fetchMock).toHaveBeenCalledTimes(2);
        // a new device while the ask hangs: its round finds one under way
        const stop2 = watchPending(['HmIP-RF/D']);
        await vi.advanceTimersByTimeAsync(0);
        expect(fetchMock).toHaveBeenCalledTimes(2);
        release();
        await vi.advanceTimersByTimeAsync(0);
        expect(pendingStates['HmIP-RF/C']!.pending).toBe(true);
        stop();
        stop2();
        await vi.advanceTimersByTimeAsync(5000);
    });
    it('says what to do in the page language', () => {
        expect(deviceKey('HmIP-RF', 'S:3')).toBe('HmIP-RF/S');
        const key = dev('S', true, {type: 'HMIP-WRC2', rx_mode: 4, channels: ['KEY_TRANSCEIVER'], maintenance_params: ['LOW_BAT']});
        expect(guidanceOf(key).kind).toBe('key');
        // hmipserver says 0 of a mains actuator; without LOW_BAT it is always listening
        expect(guidanceOf(dev('M', true, {type: 'HmIP-BBL', rx_mode: 0, maintenance_params: ['CONFIG_PENDING']})).kind).toBe('always');
        expect(guidanceOf(dev('W', true, {type: 'HmIPW-DRS8'})).kind).toBe('wired');
        i18n.language = 'de';
        expect(guidanceText(key)).toBe('Drücken Sie eine Taste am Gerät; dann übernimmt es die Daten. Hilft das nicht, kurz die Systemtaste am Gerät drücken.');
        expect(guidanceText(dev('U', true, {interface: 'Other'}))).toBe('Das Gerät übernimmt die Daten, sobald es erreichbar ist. Ein Batteriegerät braucht einen Tastendruck oder seine Anlerntaste.');
    });
});
