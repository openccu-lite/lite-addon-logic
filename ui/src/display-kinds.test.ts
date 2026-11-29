import {addMessages, i18n} from 'occulite-ui/i18n';
import {beforeAll, describe, expect, it} from 'vitest';

import {DISPLAY_KINDS, displayForm, displayFormAs, displayKind, displayOf, displayProblem, displayText, previewText, shows, SPECS, submitDisplay} from './display.js';
import {deviceTypes, listedDatapoints, pickable, pickerRows, type Device, type Env, type Param} from './editor.js';
import {MESSAGES} from './messages.js';
import type {Context} from './model.js';
import {runView} from './trace.js';

beforeAll(() => {
    addMessages(MESSAGES);
    i18n.language = 'en';
});

const SUBMIT: Param = {id: 'SUBMIT', type: 'STRING', read: false, write: true};
const PRESS: Param = {id: 'PRESS_SHORT', type: 'ACTION', read: true, write: true};
const COMBINED: Param = {id: 'COMBINED_PARAMETER', type: 'STRING', read: false, write: true};
const ctx = {variables: {}, programs: {}, names: {'BidCos-RF/D:1': 'Statusanzeige'}} as unknown as Context;
const env: Env = {ctx, params: {'BidCos-RF/D:1': [PRESS, SUBMIT], 'BidCos-RF/K:1': [PRESS]}};

describe('which kind of display a channel is', () => {
    it('follows the device type, the channel type and the datapoints', () => {
        expect(displayKind('HmIP-WRCD', 'ACOUSTIC_DISPLAY_RECEIVER', [COMBINED])).toBe('');
        expect(displayKind('HmIP-WRCD', 'ACOUSTIC_DISPLAY_RECEIVER', undefined)).toBe('');
        expect(displayKind('HmIP-WRCD', 'ACOUSTIC_DISPLAY_RECEIVER', [PRESS])).toBeUndefined();
        expect(displayKind('HmIP-WRCD', 'KEY_TRANSCEIVER', [PRESS])).toBeUndefined();
        expect(displayKind('HM-Dis-WM55', 'KEY', [PRESS, SUBMIT])).toBe('HM-Dis-WM55');
        expect(displayKind('HM-Dis-EP-WM55', 'KEY', [SUBMIT])).toBe('HM-Dis-EP-WM55');
        expect(displayKind('HB-DIS-EP-42BW-MAINS', 'KEY', [SUBMIT])).toBe('HB-DIS-EP-42BW');
        expect(displayKind('HB-DIS-EP-75BW', 'KEY', [SUBMIT])).toBe('HB-DIS-EP-75BW');
        // a key of the same device without SUBMIT, its maintenance channel, another device's key
        expect(displayKind('HM-Dis-EP-WM55', 'KEY', [PRESS])).toBeUndefined();
        expect(displayKind('HM-Dis-WM55', 'MAINTENANCE', undefined)).toBeUndefined();
        expect(displayKind('HM-PB-2-WM55', 'KEY', [PRESS, SUBMIT])).toBeUndefined();
        // not described: a key of a display device is taken
        expect(displayKind('HM-Dis-WM55', 'KEY', undefined)).toBe('HM-Dis-WM55');
        expect(displayKind(undefined, undefined, undefined)).toBeUndefined();
    });
});

describe('the form of each kind', () => {
    it('has the lines, defaults and signals of its kind', () => {
        expect(displayForm(undefined, 'HM-Dis-WM55').lines).toHaveLength(6);
        expect(displayForm(undefined, 'HM-Dis-WM55').lines[0]).toEqual({text: '', preset: 0, icon: '', align: 'CENTER', color: 'WHITE', background: 'WHITE'});
        expect(displayForm(undefined, 'HM-Dis-EP-WM55')).toMatchObject({kind: 'HM-Dis-EP-WM55', interval: 10, flash: '', sound: ''});
        expect(displayForm(undefined, 'HB-DIS-EP-42BW').lines).toHaveLength(10);
        expect(displayForm(undefined, 'HB-DIS-EP-75BW').lines).toHaveLength(0);
        expect(displayForm({kind: 'HM-Dis-WM55', lines: [{preset: 3, color: 'RED'}]}).lines[0]).toMatchObject({preset: 3, color: 'RED'});
        expect(displayForm({kind: 'nonsense'}).kind).toBe('');
        for (const k of DISPLAY_KINDS) expect(SPECS[k].param).toBe(k ? 'SUBMIT' : 'COMBINED_PARAMETER');
    });
    it('is stored with its kind and without what the kind does not have', () => {
        const wm55 = displayForm(undefined, 'HM-Dis-WM55');
        Object.assign(wm55.lines[0]!, {text: 'Tür', color: 'RED', icon: 'SIGNAL_RED', align: 'LEFT', background: 'BLACK'});
        Object.assign(wm55.lines[2]!, {text: 'ignored', preset: 4});
        wm55.sound = 'EVENT';
        wm55.flash = 'RED';
        expect(displayOf(wm55)).toEqual({kind: 'HM-Dis-WM55', lines: [{text: 'Tür', color: 'RED', icon: 'SIGNAL_RED'}, {}, {preset: 4}]});
        const ep = displayForm(undefined, 'HM-Dis-EP-WM55');
        Object.assign(ep, {sound: 'SHORT', repetitions: 15, interval: 10, flash: 'GREEN'});
        expect(displayOf(ep)).toEqual({kind: 'HM-Dis-EP-WM55', sound: 'SHORT', repetitions: 15, flash: 'GREEN'});
        expect(displayOf({...ep, interval: 30})).toMatchObject({interval: 30});
        expect(displayOf({...displayForm(undefined, 'HB-DIS-EP-75BW'), raw: ' 0x02,0x03 '})).toEqual({kind: 'HB-DIS-EP-75BW', raw: '0x02,0x03'});
    });
    it('carries texts and the icons the other kind has over when the kind changes', () => {
        const f = displayForm({lines: [{text: 'Hallo', icon: 'CLOCK'}, {text: 'Welt', icon: 'BELL'}]});
        expect(displayFormAs(f, '')).toBe(f);
        const hb = displayFormAs(f, 'HB-DIS-EP-42BW');
        expect(hb.lines.slice(0, 2)).toMatchObject([{text: 'Hallo', icon: ''}, {text: 'Welt', icon: 'BELL'}]);
        const ep = displayFormAs({...displayForm(undefined, 'HM-Dis-WM55'), lines: displayForm({kind: 'HM-Dis-WM55', lines: [{preset: 15}, {preset: 2}]}).lines}, 'HM-Dis-EP-WM55');
        expect(ep.lines.map((l) => l.preset)).toEqual([0, 2, 0]);
    });
    it('says what is wrong for its kind', () => {
        const wm55 = (lines: object[], more: object = {}) => displayProblem('BidCos-RF/D:1', displayForm({kind: 'HM-Dis-WM55', lines, ...more}), env);
        expect(wm55([{text: 'Größe & Maß'}])).toBe('');
        expect(wm55([{text: '1234567890123'}])).toBe('Line 1: the display shows 12 characters of a line.');
        expect(wm55([{text: 'a_b'}])).toBe('Line 1: the display cannot show "_".');
        expect(wm55([{text: 'a, b = c'}])).toBe('');
        expect(wm55([{preset: 2}])).toBe('');
        expect(wm55([])).toBe('Enter a text, choose an icon or a signal tone.');
        expect(displayProblem('BidCos-RF/K:1', displayForm({kind: 'HM-Dis-WM55', lines: [{text: 'a'}]}), env)).toBe('This channel is no display.');
        expect(displayProblem('BidCos-RF/D:1', displayForm({lines: [{text: 'a'}]}), env)).toBe('This channel is no display.');
        const ep = displayForm({kind: 'HM-Dis-EP-WM55', flash: 'RED'});
        expect(displayProblem('BidCos-RF/D:1', ep, env)).toBe('');
        const raw = (r: string) => displayProblem('BidCos-RF/D:1', displayForm({kind: 'HB-DIS-EP-75BW', raw: r}), env);
        expect(raw('0x02,0x10,0x41,0x03')).toBe('');
        expect(raw('0x02,0x41')).toBe('The command is the bytes the display takes, separated by commas: 0x02 first, 0x03 last.');
        expect(raw('0x02,' + '0x41,'.repeat(900) + '0x03')).toContain('0x02 first');
        expect(shows('ß', SPECS['HB-DIS-EP-42BW'])).toBe(true);
        expect(shows('~', SPECS['HB-DIS-EP-42BW'])).toBe(false);
        expect(previewText('{value} und mehr', 12)).toBe('‹value› und ');
    });
    it('says it in words', () => {
        expect(displayText({kind: 'HM-Dis-WM55', lines: [{text: 'Tür', icon: 'SIGNAL_RED'}, {preset: 3}]})).toBe('Signal red Tür | text 3');
        expect(displayText({kind: 'HM-Dis-EP-WM55', sound: 'LONG_SHORT', flash: 'ORANGE'})).toBe('signal tone: Long short · flash: orange');
        expect(displayText({kind: 'HB-DIS-EP-75BW', raw: '0x02,0x03'})).toBe('0x02,0x03');
        i18n.language = 'de';
        expect(displayText({kind: 'HB-DIS-EP-42BW', lines: [{text: 'a', icon: 'WATER_TAP'}]})).toBe('Wasserhahn a');
        i18n.language = 'en';
    });
});

describe('a CCU program\'s string of bytes for a display', () => {
    it('is read as the CCU\'s dialogs wrote it', () => {
        // the WebUI's HM-Dis-WM55 dialog: text with Ä and ß, a colour, an icon; a kept text; empty lines
        expect(submitDisplay('HM-Dis-WM55', '0x02,0x12,0x5b,0x5f,0x11,0x81,0x13,0x8b,0x0A,0x12,0x82,0x11,0x80,0x0A,0x0A,0x0A,0x0A,0x0A,0x03')).toEqual(
            {kind: 'HM-Dis-WM55', lines: [{text: 'Äß', color: 'RED', icon: 'SIGNAL_RED'}, {preset: 3}]});
        // node-red-contrib-ccu's: upper case, no colour on a line
        expect(submitDisplay('HM-Dis-WM55', '0x02,0x12,0x48,0x49,0x0A,0x03')).toEqual({kind: 'HM-Dis-WM55', lines: [{text: 'HI'}]});
        expect(submitDisplay('HM-Dis-EP-WM55', '0x02,0x0A,0x12,0x41,0x13,0x85,0x0A,0x0A,0x0A,0x0A,0x14,0xC4,0x1C,0xD2,0x1D,0xE2,0x16,0xF2,0x03')).toEqual(
            {kind: 'HM-Dis-EP-WM55', lines: [{text: 'A', icon: 'EVERYTHING_OKAY'}], sound: 'SHORT', repetitions: 2, interval: 30, flash: 'GREEN'});
        expect(submitDisplay('HM-Dis-EP-WM55', '0x02,0x0A,0x0A,0x0A,0x0A,0x0A,0x14,0xC0,0x1C,0xD0,0x1D,0xE0,0x16,0xF1,0x03')).toEqual({kind: 'HM-Dis-EP-WM55', flash: 'RED'});
        expect(submitDisplay('HB-DIS-EP-42BW', '0x02,0x12,0x47,0x7e,0x13,0x9a,0x0A,0x03')).toEqual({kind: 'HB-DIS-EP-42BW', lines: [{text: 'Gß', icon: 'SPRINKLER'}]});
        expect(submitDisplay('HB-DIS-EP-75BW', ' 0x02,0x41,0x03 ')).toEqual({kind: 'HB-DIS-EP-75BW', raw: '0x02,0x41,0x03'});
    });
    it('stays as it is when it cannot be read whole or shows nothing', () => {
        for (const [kind, text] of [
            ['', '0x02,0x03'], ['HB-DIS-EP-75BW', '0x02'], ['HM-Dis-WM55', ''], ['HM-Dis-WM55', '0x02,0x0A,0x03'.replace('0x0A,', 'x,')],
            ['HM-Dis-WM55', '0x02,0x0A,0x0A,0x0A,0x0A,0x0A,0x0A,0x03'], ['HM-Dis-WM55', '0x02,0x41,0x03'], ['HM-Dis-WM55', '0x02,0x12,0x0A,0x03'],
            ['HM-Dis-WM55', '0x02,0x12,0x95,0x0A,0x03'], ['HM-Dis-WM55', '0x02,0x12,0x5f,0x5f,0x5f,0x5f,0x5f,0x5f,0x5f,0x5f,0x5f,0x5f,0x5f,0x5f,0x5f,0x0A,0x03'],
            ['HM-Dis-WM55', '0x02,0x12,0x7e,0x0A,0x03'], ['HM-Dis-WM55', '0x02,0x12,0x41,0x11,0x89,0x0A,0x03'], ['HM-Dis-WM55', '0x02,0x12,0x41,0x13,0x8f,0x0A,0x03'],
            ['HM-Dis-WM55', '0x02,0x12,0x41,0x03'], ['HM-Dis-WM55', '0x02,0x12,0x41,0x0A,0x03,0x03'],
            ['HM-Dis-WM55', '0x02' + ',0x12,0x41,0x0A'.repeat(7) + ',0x03'],
            ['HM-Dis-EP-WM55', '0x02,0x12,0x41,0x0A,0x03'], ['HM-Dis-EP-WM55', '0x02,0x0A,0x0A,0x0A,0x0A,0x0A,0x14,0xC9,0x03'],
            ['HM-Dis-EP-WM55', '0x02,0x0A,0x0A,0x0A,0x0A,0x0A,0x14,0xC4,0x1C,0xE0,0x03'], ['HM-Dis-EP-WM55', '0x02,0x0A,0x0A,0x0A,0x0A,0x0A,0x14,0xC4,0x1D,0xD0,0x03'],
            ['HM-Dis-EP-WM55', '0x02,0x0A,0x0A,0x0A,0x0A,0x0A,0x16,0xF7,0x03'],
        ] as [Parameters<typeof submitDisplay>[0], string][]) {
            expect(submitDisplay(kind, text), kind + ' ' + text).toBeUndefined();
        }
    });
    it('shows in the history as the lines that went out', () => {
        const def = {kind: 'display', channel: 'BidCos-RF/D:1', display: {kind: 'HM-Dis-WM55', lines: [{text: '{value}'}]}};
        const view = runView({seq: 1, program: 'p', time: '2026-11-29T10:00:00Z', trigger: 'user', block: 0, lines: [], steps: [
            {what: 'sent', action: 1, def, value: '0x02,0x12,0x32,0x31,0x11,0x80,0x0A,0x0A,0x0A,0x0A,0x0A,0x0A,0x03'},
        ]}, ctx, 'en');
        expect(view.steps[0]!.text).toBe('Statusanzeige 21');
    });
});

describe('the picker opened for a purpose', () => {
    const devices: Device[] = [
        {interface: 'BidCos-RF', address: 'D', type: 'HM-Dis-WM55', channels: [{address: 'D:0', type: 'MAINTENANCE'}, {address: 'D:1', type: 'KEY'}]},
        {interface: 'HmIP-RF', address: 'L', type: 'HmIP-BSL', channels: [{address: 'L:4', type: 'DIMMER_VIRTUAL_RECEIVER'}, {address: 'L:1', type: 'KEY_TRANSCEIVER'}, {address: 'L:9', type: 'X'}]},
    ];
    const params: Record<string, Param[]> = {
        'BidCos-RF/D:0': [{id: 'UNREACH', type: 'BOOL', read: true, write: false}],
        'BidCos-RF/D:1': [PRESS, SUBMIT],
        'HmIP-RF/L:4': [{id: 'COLOR', type: 'ENUM', read: true, write: true}, {id: 'LEVEL', type: 'FLOAT', read: true, write: true}],
        'HmIP-RF/L:1': [{id: 'PRESS_SHORT', type: 'ACTION', read: false, write: true}, {id: 'PRESS_LONG', type: 'ACTION', read: false, write: true}],
    };
    const rows = pickerRows(devices);
    const offered = (purpose: Parameters<typeof pickable>[0]) => rows.filter((r) => pickable(purpose, r, params[r.channel])).map((r) => r.address);
    it('offers only the channels that can do it', () => {
        expect(offered('display')).toEqual(['D:1']);
        expect(offered('values')).toEqual(['L:4', 'L:9']);
        expect(offered('set')).toEqual(['D:1', 'L:4', 'L:1', 'L:9']);
        expect(offered('condition')).toEqual(['D:0', 'D:1', 'L:4', 'L:9']);
        expect(offered('from')).toEqual(offered('condition'));
    });
    it('reads the datapoints of every channel from the devices\' list', () => {
        expect(listedDatapoints({devices})).toEqual({});
        expect(listedDatapoints({devices, datapoints: {sets: [[SUBMIT], [PRESS]], channels: {'BidCos-RF/D:1': 0, 'HmIP-RF/L:1': 1, 'HmIP-RF/L:9': 7}}})).toEqual({'BidCos-RF/D:1': [SUBMIT], 'HmIP-RF/L:1': [PRESS]});
        expect(deviceTypes(devices)['HmIP-RF/L:4']).toBe('HmIP-BSL');
    });
});
