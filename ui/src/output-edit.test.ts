import {addMessages, setLanguage} from 'occulite-ui/i18n';
import {beforeAll, describe, expect, it} from 'vitest';

import type {Output} from './links.js';
import {MESSAGES} from './messages.js';
import {keepsOff, keyMoves, levelParam, levelPlan, pairLabels, parsePercent, previewRule} from './output-edit.js';

beforeAll(() => {
    addMessages(MESSAGES);
    setLanguage('en');
});

const ch = (letter: string, address: string, rule: string | undefined, feeders: Output['channels'][number]['feeders'] = []) => ({letter, address, type: 'SWITCH_VIRTUAL_RECEIVER', rule, feeders});

describe('the output view: a rule changed', () => {
    it('previews every on/off state of A, B and C, before and after', () => {
        const out = {channels: [ch('A', 'X:2', 'LOGIC_OR'), ch('B', 'X:3', 'LOGIC_OR'), ch('C', 'X:4', 'LOGIC_OR')]};
        const p = previewRule(out, 'X:4', 'LOGIC_ANDINVERS')!;
        expect(p.letters).toEqual(['A', 'B', 'C']);
        expect(p.before).toEqual(['LOGIC_OR', 'LOGIC_OR', 'LOGIC_OR']);
        expect(p.after).toEqual(['LOGIC_OR', 'LOGIC_OR', 'LOGIC_ANDINVERS']);
        expect(p.rows).toHaveLength(8);
        // A on, B off, C on: OR gives on, C as a block gives off
        expect(p.rows[5]).toEqual({inputs: [1, 0, 1], before: 1, after: 0});
        expect(p.rows[4]).toEqual({inputs: [1, 0, 0], before: 1, after: 1});
    });
    it('has no preview while a rule is not known, and leaves channels without a letter out', () => {
        expect(previewRule({channels: [ch('A', 'X:2', undefined)]}, 'X:2', 'LOGIC_OR')).toBeNull();
        const p = previewRule({channels: [{address: 'X:1', type: 'T', feeders: []}, ch('A', 'X:2', 'LOGIC_OR')]}, 'X:2', 'LOGIC_AND')!;
        expect(p.letters).toEqual(['A']);
        expect(p.rows).toEqual([{inputs: [0], before: 0, after: 0}, {inputs: [1], before: 1, after: 0}]);
    });
    it('says which rules on A keep the output off', () => {
        for (const r of ['LOGIC_AND', 'LOGIC_MUL', 'LOGIC_ANDINVERS', 'LOGIC_MINUS', 'LOGIC_MULINVERS']) expect(keepsOff(r), r).toBe(true);
        for (const r of ['LOGIC_OR', 'LOGIC_XOR', 'LOGIC_NOR', 'LOGIC_INACTIVE', 'LOGIC_PLUS']) expect(keepsOff(r), r).toBe(false);
    });
});

describe('the output view: a level set', () => {
    it('sets STATE on a switch and LEVEL otherwise, or the datapoint the system reports', () => {
        expect(levelParam({}, 'switch')).toBe('STATE');
        expect(levelParam({}, 'dimmer')).toBe('LEVEL');
        expect(levelParam({level: {value: 0, param: 'LEVEL'}}, 'switch')).toBe('LEVEL');
        expect(levelPlan('HmIP-RF', {address: 'X:3'}, 'switch', 1)).toEqual({interface: 'HmIP-RF', steps: [{op: 'level', channel: 'X:3', parameter: 'STATE', value: true}]});
        expect(levelPlan('HmIP-RF', {address: 'X:3'}, 'switch', 0).steps[0]!.value).toBe(false);
        expect(levelPlan('HmIP-RF', {address: 'X:3'}, 'dimmer', 0.4).steps[0]!.value).toBe(0.4);
    });
    it('reads a percentage, to the half percent a level holds', () => {
        expect(parsePercent('40')).toBe(0.4);
        expect(parsePercent(' 12,5 % ')).toBe(0.125);
        expect(parsePercent('33.3')).toBe(0.335);
        expect(parsePercent('0')).toBe(0);
        for (const bad of ['', 'x', '-1', '101']) expect(parsePercent(bad), bad).toBeNull();
    });
    it('names a pair of values: a blind\'s height and slats, else the level and the second one', () => {
        expect(pairLabels('blind')).toEqual(['Height', 'Slats']);
        expect(pairLabels('dimmer')).toEqual(['Level', 'Level 2']);
    });
});

describe('the output view: the device\'s keys moved to C', () => {
    it('moves each internal link of A to C, unless C has it already', () => {
        const out = {
            channels: [
                ch('A', 'X:2', 'LOGIC_OR', [
                    {kind: 'internal', sender: 'X:7'},
                    {kind: 'internal', sender: 'X:8'},
                    {kind: 'link', sender: 'Y:1'},
                ]),
                ch('B', 'X:3', 'LOGIC_OR'),
                ch('C', 'X:4', 'LOGIC_OR', [{kind: 'internal', sender: 'X:8'}]),
            ],
        };
        expect(keyMoves(out)).toEqual([{op: 'move', sender: 'X:7', receiver: 'X:2', to: 'X:4'}]);
        expect(keyMoves({channels: [out.channels[0]!]})).toEqual([]);
    });
});
