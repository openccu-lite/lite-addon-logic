import {describe, expect, it} from 'vitest';

import {channelName, draft, modeText, roleText, senderChoices, stateClass, stateText, stateTitle, stepText, type BridgeView, type Channel, type PlanStep} from './bridges.js';

const view = (x: Partial<BridgeView>): Pick<BridgeView, 'inactive' | 'status'> => ({status: {state: 'active'}, ...x});
const ch = (iface: string, address: string, name?: string): Channel => ({interface: iface, address, type: 'KEY', device: 'X', name});

describe('bridges', () => {
    it('name a channel by its name, else its address', () => {
        expect(channelName({name: 'Flur', address: 'A:1'})).toBe('Flur');
        expect(channelName({address: 'A:1'})).toBe('A:1');
    });
    it('say a state in a word, with a colour and a tooltip', () => {
        const states = ['active', 'pending', 'changed', 'missing-link', 'error', 'unknown'] as const;
        const words = states.map((s) => stateText(view({status: {state: s}})));
        expect(new Set(words).size).toBe(6);
        expect(states.map((s) => stateClass(view({status: {state: s}})))).toEqual(['ok', 'warn', 'bad', 'bad', 'bad', 'warn']);
        expect(stateText(view({inactive: true}))).toBe('inactive');
        expect(stateClass(view({inactive: true}))).toBe('');
        expect(stateTitle(view({inactive: true}))).toMatch(/longpressdim/);
        expect(stateTitle(view({status: {state: 'error', detail: 'down'}}))).toBe('down');
        expect(stateTitle(view({}))).toBe('');
    });
    it('say what a sender does and the mode', () => {
        expect(roleText('up', 'two-key')).toMatch(/brighter/);
        expect(roleText('down', 'two-key')).toMatch(/darker/);
        expect(roleText('up', 'one-key')).toBe(roleText('both', 'two-key'));
        expect(modeText('one-key')).not.toBe(modeText('two-key'));
    });
    it('offer only keys of another interface as senders, each once', () => {
        const all = [ch('HmIP-RF', 'K:1'), ch('BidCos-RF', 'R:1'), ch('BidCos-RF', 'R:2')];
        expect(senderChoices(all, null, [])).toEqual([]);
        expect(senderChoices(all, {interface: 'HmIP-RF'}, [{interface: 'BidCos-RF', address: 'R:1', role: 'up'}]).map((c) => c.address)).toEqual(['R:2']);
    });
    it('make the draft: one-key senders do both, a step other than 5 % goes along', () => {
        const target = ch('BidCos-Wired', 'D:1');
        const two = draft(target, 'two-key', [{interface: 'HmIP-RF', address: 'K:1', role: 'both'}, {interface: 'HmIP-RF', address: 'K:2', role: 'down'}], 5);
        expect(two).toEqual({id: '', target: {interface: 'BidCos-Wired', address: 'D:1'}, mode: 'two-key', up: '', down: '', senders: [{interface: 'HmIP-RF', address: 'K:1', role: 'up'}, {interface: 'HmIP-RF', address: 'K:2', role: 'down'}], options: {}});
        const one = draft(target, 'one-key', [{interface: 'HmIP-RF', address: 'K:1', role: 'up'}], 3);
        expect(one.senders[0]!.role).toBe('both');
        expect(one.options).toEqual({step: 0.03});
        expect(draft(target, 'two-key', [], 0).options).toEqual({});
    });
    it('say each step of a plan', () => {
        const s = (x: Partial<PlanStep>): PlanStep => ({kind: 'setMeta', interface: 'I', key: 'K:50', ...x});
        expect(stepText(s({kind: 'addLink', receiver: 'D:1'}))).toBe('link K:50 to D:1');
        expect(stepText(s({kind: 'addLink'}))).toBe('link K:50 to ');
        expect(stepText(s({kind: 'putParamset', params: {A: 1, B: 2}}))).toBe('write 2 values of the link K:50');
        expect(stepText(s({kind: 'putParamset'}))).toBe('the link K:50 is as it should be');
        expect(stepText(s({kind: 'removeLink', receiver: 'D:1'}))).toBe('remove the link K:50 → D:1');
        expect(stepText(s({kind: 'removeLink'}))).toBe('remove the link K:50 → ');
        expect(stepText(s({unchanged: true}))).toBe('K:50 is marked already');
        expect(stepText(s({name: 'Licht ▲'}))).toBe('mark K:50 and name it "Licht ▲"');
        expect(stepText(s({}))).toBe('mark K:50');
    });
});
