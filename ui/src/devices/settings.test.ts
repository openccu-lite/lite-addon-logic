import {
    TranslationLookup,
    fieldOfControl,
    type ParamsetDescription,
    type Translations,
} from 'homematic-device-config/engine';
import {describe, expect, it} from 'vitest';

import {
    applyWrites,
    changeCount,
    changes,
    copyFrom,
    formatValue,
    keepFailed,
    merged,
    payload,
    placeOf,
    progressShare,
    progressText,
    resultText,
    sections,
    twins,
    type DeviceSettings,
    type Entry,
} from './settings.js';

const t = (k: string, v?: Record<string, string | number>) => `«${k}»${v ? JSON.stringify(v) : ''}`;

const KEY: ParamsetDescription = {
    LONG_PRESS_TIME: {TYPE: 'FLOAT', OPERATIONS: 7, MIN: 0.4, MAX: 5, UNIT: 's', DEFAULT: 0.4},
    DBL_PRESS_TIME: {TYPE: 'FLOAT', OPERATIONS: 7, MIN: 0, MAX: 1, UNIT: 's'},
    LOCKED: {TYPE: 'BOOL', OPERATIONS: 5},
};
const BLIND: ParamsetDescription = {
    POWERUP_JUMPTARGET: {TYPE: 'ENUM', OPERATIONS: 7, MIN: 0, MAX: 2, VALUE_LIST: ['OFF', 'ON_DELAY', 'ON']},
    LEVEL: {TYPE: 'FLOAT', OPERATIONS: 7, MIN: 0, MAX: 1, UNIT: '100%', SPECIAL: [{ID: 'NOT_USED', VALUE: 1.01}]},
    NAME: {TYPE: 'STRING', OPERATIONS: 7},
    COUNT: {TYPE: 'INTEGER', OPERATIONS: 7, MIN: 0, MAX: 255},
};

const WTH: ParamsetDescription = {SHOW_HUMIDITY: {TYPE: 'BOOL', OPERATIONS: 3, MIN: false, MAX: true, DEFAULT: false}};

const entry = (
    index: number,
    type: string,
    description: ParamsetDescription,
    values: Record<string, number | boolean | string>,
    extra: Partial<Entry> = {},
): Entry => ({
    address: index < 0 ? 'D' : `D:${index}`,
    index,
    type,
    visible: true,
    description,
    values,
    ...extra,
});

const settings = (): DeviceSettings => ({
    interface: 'HmIP-RF',
    address: 'D',
    type: 'HmIP-BBL',
    descriptions: [],
    paramsets: [
        entry(-1, '', {}, {}),
        entry(0, 'MAINTENANCE', {}, {}, {visible: false}),
        entry(1, 'KEY_TRANSCEIVER', KEY, {LONG_PRESS_TIME: 0.4, DBL_PRESS_TIME: 0, LOCKED: false}),
        entry(2, 'KEY_TRANSCEIVER', {...KEY}, {LONG_PRESS_TIME: 0.6, DBL_PRESS_TIME: 0, LOCKED: true}),
        entry(3, 'BLIND_TRANSMITTER', BLIND, {POWERUP_JUMPTARGET: 0, LEVEL: 0.5, NAME: 'a', COUNT: 3}),
        entry(4, 'KEY_TRANSCEIVER', {LONG_PRESS_TIME: KEY.LONG_PRESS_TIME!}, {LONG_PRESS_TIME: 0.4}),
        entry(5, 'HIDDEN', BLIND, {}, {visible: false}),
        entry(6, 'BROKEN', {}, {}, {error: 'no', description: undefined, values: undefined}),
    ],
});

describe('the changes', () => {
    it('keep what differs from the values read and forget a value set back', () => {
        const s = settings();
        const ch1 = s.paramsets[2]!;
        let e = applyWrites({}, ch1, {LONG_PRESS_TIME: 0.8});
        expect(e).toEqual({'D:1': {LONG_PRESS_TIME: 0.8}});
        expect(merged(ch1, e)).toEqual({LONG_PRESS_TIME: 0.8, DBL_PRESS_TIME: 0, LOCKED: false});
        e = applyWrites(e, s.paramsets[4]!, {NAME: 'b', COUNT: 3});
        expect(changeCount(e)).toBe(2);
        expect(changes(s, e)).toEqual([
            {address: 'D:1', param: 'LONG_PRESS_TIME', before: 0.4, after: 0.8},
            {address: 'D:3', param: 'NAME', before: 'a', after: 'b'},
        ]);
        e = applyWrites(e, ch1, {LONG_PRESS_TIME: 0.4});
        expect(e).toEqual({'D:3': {NAME: 'b'}});
        // a value the device did not answer counts as changed
        expect(applyWrites({}, s.paramsets[0]!, {X: 1})).toEqual({D: {X: 1}});
        expect(merged(s.paramsets[7]!, {})).toEqual({});
    });
    it('are sent as only the changed parameters, numbers plain, after the shared package checked them', () => {
        const s = settings();
        let e = applyWrites({}, s.paramsets[2]!, {LONG_PRESS_TIME: 0.8});
        e = applyWrites(e, s.paramsets[4]!, {POWERUP_JUMPTARGET: 2, LEVEL: 1.01});
        e = {...e, 'D:6': {X: 1}, nowhere: {X: 1}};
        expect(payload(s, e)).toEqual({
            paramsets: [
                {address: 'D:1', values: {LONG_PRESS_TIME: 0.8}},
                {address: 'D:3', values: {POWERUP_JUMPTARGET: 2, LEVEL: 1.01}},
            ],
            problems: [],
        });
        const bad = payload(s, applyWrites({}, s.paramsets[2]!, {LONG_PRESS_TIME: 9, LOCKED: true}));
        expect(bad.paramsets).toEqual([]);
        expect(bad.problems.map((p) => [p.address, p.param, p.code])).toEqual([
            ['D:1', 'LONG_PRESS_TIME', 'above-max'],
            ['D:1', 'LOCKED', 'not-writable'],
        ]);
        // an ENUM by its name on an interface that takes names
        const cux = {...s, interface: 'CUxD'};
        expect(
            payload(cux, applyWrites({}, s.paramsets[4]!, {POWERUP_JUMPTARGET: 'ON'})).paramsets[0]?.values
                .POWERUP_JUMPTARGET,
        ).toBeDefined();
    });
    it('send a BOOL the form offers as a choice (false/true) as a real boolean', () => {
        // the select's options of SHOW_HUMIDITY are the engine's false and true (hdc B-4), and the
        // form writes the option's value as it is
        const field = fieldOfControl(
            {
                kind: 'param',
                param: 'SHOW_HUMIDITY',
                also: [],
                label: {de: 'Anzeige-Modus'},
                choices: [
                    {value: 0, label: {de: 'Temperatur'}},
                    {value: 1, label: {de: 'Temperatur und Feuchtigkeit'}},
                ],
            },
            {
                description: WTH,
                channelType: 'HEATING_CLIMATECONTROL_TRANSCEIVER',
                language: 'de',
                lookup: new TranslationLookup({
                    language: 'de',
                    channelTypes: {},
                    deviceModels: {},
                    parameters: {},
                    parameterValues: {},
                    parameterHelp: {},
                    uiLabels: {},
                }),
                overrides: {},
                presets: {},
                timeSelectors: {},
            },
        );
        const options = 'kind' in field && field.kind === 'param' ? (field.options ?? []).map((o) => o.value) : [];
        expect(options).toEqual([false, true]);
        const s: DeviceSettings = {
            ...settings(),
            paramsets: [entry(1, 'HEATING_CLIMATECONTROL_TRANSCEIVER', WTH, {SHOW_HUMIDITY: false})],
        };
        const on = payload(s, applyWrites({}, s.paramsets[0]!, {SHOW_HUMIDITY: options[1] as boolean}));
        expect(on.paramsets).toEqual([{address: 'D:1', values: {SHOW_HUMIDITY: true}}]);
        expect(typeof on.paramsets[0]!.values.SHOW_HUMIDITY).toBe('boolean');
        const off = payload(
            {...s, paramsets: [{...s.paramsets[0]!, values: {SHOW_HUMIDITY: true}}]},
            {'D:1': {SHOW_HUMIDITY: options[0] as boolean}},
        );
        expect(off.paramsets).toEqual([{address: 'D:1', values: {SHOW_HUMIDITY: false}}]);
    });
    it('copy a channel onto one with an identical description only', () => {
        const s = settings();
        const pairs = twins(s.paramsets);
        expect([...pairs].map(([to, from]) => [to, from.address])).toEqual([['D:2', 'D:1']]);
        const e = copyFrom(applyWrites({}, s.paramsets[2]!, {DBL_PRESS_TIME: 0.5}), s.paramsets[2]!, s.paramsets[3]!);
        // the source's change goes along; the read-only LOCKED does not
        expect(e['D:2']).toEqual({LONG_PRESS_TIME: 0.4, DBL_PRESS_TIME: 0.5});
        expect(e['D:1']).toEqual({DBL_PRESS_TIME: 0.5});
        // copying the same values again leaves nothing to send for the target
        expect(
            copyFrom({}, s.paramsets[2]!, {
                ...s.paramsets[3]!,
                values: {LONG_PRESS_TIME: 0.4, DBL_PRESS_TIME: 0, LOCKED: false},
            }),
        ).toEqual({});
        expect(copyFrom({}, s.paramsets[2]!, {...s.paramsets[7]!})).toEqual({});
    });
});

describe('the words', () => {
    const translations: Translations = {
        language: 'de',
        channelTypes: {},
        deviceModels: {},
        parameters: {NOT_USED: 'Nicht benutzt'},
        parameterValues: {'POWERUP_JUMPTARGET|ON': 'Ein'},
        parameterHelp: {},
        uiLabels: {},
    };
    const lookup = new TranslationLookup(translations);
    it('say a value as the user knows it', () => {
        const f = (v: number | boolean | string | undefined, param: string, l?: TranslationLookup) =>
            formatValue(v, BLIND[param] ?? KEY[param], param, 'BLIND_TRANSMITTER', l, t, 'de');
        expect(f(undefined, 'LEVEL')).toBe('–');
        expect(f(true, 'LOCKED')).toBe('«on»');
        expect(f(false, 'LOCKED')).toBe('«off»');
        expect(f('x', 'NAME')).toBe('"x"');
        expect(f('ON', 'POWERUP_JUMPTARGET', lookup)).toBe('Ein');
        expect(f(2, 'POWERUP_JUMPTARGET', lookup)).toBe('Ein');
        expect(f(2, 'POWERUP_JUMPTARGET')).toBe('ON');
        expect(f(7, 'POWERUP_JUMPTARGET')).toBe('7');
        expect(f(1.01, 'LEVEL', lookup)).toBe('Nicht benutzt');
        expect(f(1.01, 'LEVEL')).toBe('NOT_USED');
        expect(f(0.5, 'LEVEL')).toBe('50 %');
        expect(f(0.8, 'LONG_PRESS_TIME')).toBe('0,8 s');
        expect(f(3, 'COUNT')).toBe('3');
    });
    it("say how far a save is, the radio's pace included", () => {
        expect(progressText({waiting: true, done: 0, total: 3}, t)).toBe(
            '«Waiting for another change to be transmitted…»',
        );
        expect(progressText({done: 0, total: 3, address: 'D'}, t)).toBe(
            '«Transmitting {done} of {total}…»{"done":1,"total":3}',
        );
        expect(progressText({done: 3, total: 3}, t)).toBe('«Transmitting {done} of {total}…»{"done":3,"total":3}');
        expect(progressShare(null)).toBe(0);
        expect(progressShare({waiting: true, done: 0, total: 2})).toBe(0);
        expect(progressShare({done: 0, total: 0})).toBe(0);
        expect(progressShare({done: 1, total: 2})).toBe(0.5);
    });
    it('say what became of a write', () => {
        const s = settings();
        expect(placeOf(s, 'D', t)).toBe('«Device»');
        expect(placeOf(s, 'D:0', t)).toBe('«Device»');
        expect(placeOf(s, 'D:3', t)).toBe('«Channel {n}»{"n":3}');
        expect(placeOf(s, 'nowhere', t)).toBe('«Device»');
        expect(resultText(s, {results: [{address: 'D:1', ok: true}], pending: false}, t)).toEqual({
            ok: true,
            text: '«Transmitted»',
        });
        expect(resultText(s, {results: [{address: 'D:1', ok: true}], pending: true}, t)).toEqual({
            ok: true,
            text: '«Configuration data ready for transmission»',
        });
        const failed = resultText(
            s,
            {
                results: [
                    {address: 'D:1', ok: false, error: 'busy'},
                    {address: 'D', ok: false},
                ],
                pending: true,
            },
            t,
        );
        expect(failed.ok).toBe(false);
        expect(failed.text).toBe(
            '«{place}: not written ({error})»{"place":"«Channel {n}»{\\"n\\":1}","error":"busy"} · «{place}: not written ({error})»{"place":"«Device»","error":""}',
        );
        const e = {'D:1': {LONG_PRESS_TIME: 0.8}, 'D:3': {NAME: 'b'}};
        expect(
            keepFailed(e, {
                results: [
                    {address: 'D:1', ok: true},
                    {address: 'D:3', ok: false},
                    {address: 'D:9', ok: false},
                ],
                pending: false,
            }),
        ).toEqual({'D:3': {NAME: 'b'}});
    });
});

describe('the page', () => {
    it("shows the device's own paramsets, and the hidden channels in expert mode only", () => {
        const s = settings();
        expect(sections(s, false).device.map((e) => e.address)).toEqual(['D', 'D:0']);
        expect(sections(s, false).channels.map((e) => e.address)).toEqual(['D:1', 'D:2', 'D:3', 'D:4', 'D:6']);
        expect(sections(s, true).channels.map((e) => e.address)).toEqual(['D:1', 'D:2', 'D:3', 'D:4', 'D:5', 'D:6']);
    });
});
