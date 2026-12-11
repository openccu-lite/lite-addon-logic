import {afterEach, describe, expect, it, vi} from 'vitest';

import {calibrationCalls, calibrationPath, offersRun, readMeasured, takeMeasured, unsavedFlag} from './calibration.js';
import type {DeviceSettings, Entry} from './settings.js';

const MASTER = {
    ENDPOSITION_AUTO_DETECT: {TYPE: 'BOOL', OPERATIONS: 3},
    REFERENCE_RUNNING_TIME_BOTTOM_TOP_VALUE: {TYPE: 'INTEGER', OPERATIONS: 3, MIN: 0, MAX: 8191},
} as const;

const entry = (extra: Partial<Entry> = {}): Entry => ({
    address: 'D:3',
    index: 3,
    type: 'BLIND_TRANSMITTER',
    visible: true,
    description: MASTER,
    values: {ENDPOSITION_AUTO_DETECT: true, REFERENCE_RUNNING_TIME_BOTTOM_TOP_VALUE: 50},
    calibration: true,
    ...extra,
});

function respond(status: number, body: unknown) {
    return new Response(JSON.stringify(body), {status, headers: {'Content-Type': 'application/json'}});
}

afterEach(() => {
    vi.unstubAllGlobals();
    vi.useRealTimers();
});

describe('calibration', () => {
    it('names the route of a channel', () => {
        expect(calibrationPath('HmIP-RF', 'D 1', 3)).toBe('api/v1/devices/HmIP-RF/D%201/channels/3/calibration');
    });

    it('offers the run where the channel has it and the flag is on', () => {
        const e = entry();
        expect(offersRun(e, e.values!)).toBe(true);
        expect(offersRun(e, {ENDPOSITION_AUTO_DETECT: false})).toBe(false);
        expect(offersRun(entry({calibration: undefined}), e.values!)).toBe(false);
        expect(offersRun(entry({description: {}}), e.values!)).toBe(false);
        // ticked, not written yet: offered, and waiting for the write
        const off = entry({values: {ENDPOSITION_AUTO_DETECT: false}});
        expect(offersRun(off, {ENDPOSITION_AUTO_DETECT: true})).toBe(true);
        expect(unsavedFlag(off, {ENDPOSITION_AUTO_DETECT: true})).toBe(true);
        expect(unsavedFlag(e, e.values!)).toBe(false);
        expect(unsavedFlag(entry({values: undefined}), {ENDPOSITION_AUTO_DETECT: false})).toBe(false);
    });

    it('reads the result and writes the start and the stop through the daemon, nothing else', async () => {
        const fetch = vi.fn<typeof globalThis.fetch>();
        vi.stubGlobal('fetch', fetch);
        const rpc = calibrationCalls('api/v1/devices/HmIP-RF/D/channels/3/calibration');
        fetch.mockResolvedValueOnce(respond(200, {result: true}));
        expect(await rpc.getValue('SELF_CALIBRATION_RESULT')).toBe(true);
        fetch.mockResolvedValueOnce(respond(200, {result: null}));
        expect(await rpc.getValue('SELF_CALIBRATION_RESULT')).toBeUndefined();
        fetch.mockResolvedValueOnce(respond(502, {error: 'system'}));
        expect(await rpc.getValue('SELF_CALIBRATION_RESULT')).toBeUndefined();
        expect(await rpc.getValue('LEVEL')).toBeUndefined();
        fetch.mockResolvedValueOnce(respond(200, {ok: true}));
        expect(await rpc.setValue('SELF_CALIBRATION', 'START')).toBe(true);
        const [url, init] = fetch.mock.calls.at(-1)!;
        expect(String(url)).toMatch(/channels\/3\/calibration$/);
        expect(init?.method).toBe('POST');
        expect(JSON.parse(String(init?.body))).toEqual({action: 'START'});
        fetch.mockResolvedValueOnce(respond(404, {error: 'not-found'}));
        expect(await rpc.setValue('SELF_CALIBRATION', 'STOP')).toBe(false);
        expect(await rpc.setValue('LEVEL', '1')).toBe(false);
        expect(fetch).toHaveBeenCalledTimes(5);
    });

    it('reads the settings after a run until the running times move', async () => {
        const fetch = vi.fn<typeof globalThis.fetch>();
        vi.stubGlobal('fetch', fetch);
        const e = entry();
        const page = (time: number): DeviceSettings => ({
            interface: 'HmIP-RF',
            address: 'D',
            type: 'HmIP-BBL',
            descriptions: [],
            paramsets: [{...e, values: {...e.values, REFERENCE_RUNNING_TIME_BOTTOM_TOP_VALUE: time}}],
        });
        fetch.mockResolvedValueOnce(respond(200, page(50)));
        fetch.mockResolvedValueOnce(respond(502, {error: 'system'}));
        fetch.mockResolvedValueOnce(respond(200, page(77)));
        const seen: unknown[] = [];
        // the reads are due at the schedule's times: fake time, so a slow runner skips none
        vi.useFakeTimers();
        const reading = readMeasured(
            'api/v1/devices/HmIP-RF/D/settings',
            e,
            (v) => seen.push(v.REFERENCE_RUNNING_TIME_BOTTOM_TOP_VALUE),
            () => true,
            [0, 1000, 2000],
        );
        await vi.runAllTimersAsync();
        const outcome = await reading;
        vi.useRealTimers();
        expect(outcome).toBe('changed');
        expect(seen).toEqual([50, 77]);
        // the page went away: no further read
        expect(
            await readMeasured(
                'x',
                e,
                () => {},
                () => false,
                [0],
            ),
        ).toBe('abandoned');
        // a channel the answer does not have counts as "not yet"
        fetch.mockResolvedValueOnce(respond(200, {...page(1), paramsets: []}));
        expect(
            await readMeasured(
                'x',
                e,
                () => {},
                () => true,
                [0],
            ),
        ).toBe('unchanged');
        // the default schedule is the engine's
        vi.useFakeTimers();
        fetch.mockResolvedValue(respond(200, page(99)));
        const late = readMeasured(
            'x',
            e,
            () => {},
            () => true,
        );
        await vi.runAllTimersAsync();
        expect(await late).toBe('changed');
    });

    it("takes a reading: the channel's values, and an edited running time gives way", () => {
        const s: DeviceSettings = {
            interface: 'HmIP-RF',
            address: 'D',
            type: 'T',
            descriptions: [],
            paramsets: [entry(), entry({address: 'D:4', index: 4})],
        };
        const edits = {
            'D:3': {REFERENCE_RUNNING_TIME_BOTTOM_TOP_VALUE: 60, ENDPOSITION_AUTO_DETECT: false},
            'D:4': {X: 1},
        };
        const next = takeMeasured(s, edits, 'D:3', {
            REFERENCE_RUNNING_TIME_BOTTOM_TOP_VALUE: 77,
            ENDPOSITION_AUTO_DETECT: true,
        });
        expect(next.settings.paramsets[0]!.values).toEqual({
            REFERENCE_RUNNING_TIME_BOTTOM_TOP_VALUE: 77,
            ENDPOSITION_AUTO_DETECT: true,
        });
        expect(next.settings.paramsets[1]).toBe(s.paramsets[1]);
        expect(next.edits).toEqual({'D:3': {ENDPOSITION_AUTO_DETECT: false}, 'D:4': {X: 1}});
        // only running times edited: nothing left for the channel
        expect(takeMeasured(s, {'D:3': {REFERENCE_RUNNING_TIME_BOTTOM_TOP_VALUE: 60}}, 'D:3', {}).edits).toEqual({});
    });
});
