import {describe, expect, it, vi} from 'vitest';

import type {Plan, PlanResult, Snapshot} from './link-edit.js';
import {applyPairs, common, fitsChosen, madePairs, pairKey, pairStatus, pairText, pairsOf, pairsSummary, removePairs, undoRemoved} from './link-multi.js';

const res = (status: PlanResult['status'], revision: string, receiver = 'R:1', error?: string): PlanResult => ({
    interface: 'HmIP-RF',
    status,
    revision,
    steps: [{step: {op: 'add', sender: 'S:1', receiver}, status: status === 'failed' ? 'failed' : status, ...(error ? {error} : {})}],
});

describe('choosing several', () => {
    const c = (address: string, identity?: string, iface = 'HmIP-RF') => ({interface: iface, address, ...(identity ? {identity} : {})});
    it('lets only channels of the first one\'s identity join', () => {
        expect(fitsChosen([], c('A:1'))).toBe(true);
        expect(fitsChosen([c('A:1', 'x')], c('A:1'))).toBe(true);
        expect(fitsChosen([c('A:1', 'x')], c('B:1', 'x'))).toBe(true);
        expect(fitsChosen([c('A:1', 'x')], c('B:1', 'y'))).toBe(false);
        expect(fitsChosen([c('A:1', 'x')], c('B:1'))).toBe(false);
        expect(fitsChosen([c('A:1', 'x')], c('B:1', 'x', 'BidCos-RF'))).toBe(false);
    });
    it('offers the receivers every sender has', () => {
        expect(common([])).toEqual([]);
        expect(common([[{address: 'a'}, {address: 'b'}, {address: 'c'}], [{address: 'c'}, {address: 'a'}]])).toEqual([{address: 'a'}, {address: 'c'}]);
    });
    it('pairs every sender with every receiver', () => {
        expect(pairsOf(['s1', 's2'], ['r1', 'r2'])).toEqual([['s1', 'r1'], ['s1', 'r2'], ['s2', 'r1'], ['s2', 'r2']]);
        expect(pairKey({sender: 's', receiver: 'r'})).toBe('s>r');
    });
});

describe('applying the pairs', () => {
    const edit = {receiver: {A: 1}, sender: {}};
    const pairs = [
        {sender: 'S:1', receiver: 'R:1', name: 'n1', description: ''},
        {sender: 'S:1', receiver: 'R:2', name: 'n2', description: 'd'},
        {sender: 'S:2', receiver: 'R:1', name: 'n3', description: ''},
    ];
    it('one plan per pair, each with the revision the one before answered; a failure is the pair\'s alone', async () => {
        const plans: Plan[] = [];
        const answers: (PlanResult | Error)[] = [res('done', 'r2'), res('failed', ''), new Error('the links changed')];
        const apply = vi.fn(async (p: Plan) => {
            plans.push(p);
            const a = answers.shift()!;
            if (a instanceof Error) throw a;
            return a;
        });
        const seen: number[] = [];
        const out = await applyPairs(apply, 'HmIP-RF', 'r1', pairs, edit, (d) => seen.push(d.length));
        expect(plans.map((p) => p.revision)).toEqual(['r1', 'r2', 'r2']);
        expect(plans[1]!.steps).toEqual([
            {op: 'add', sender: 'S:1', receiver: 'R:2', name: 'n2', description: 'd'},
            {op: 'link', sender: 'S:1', receiver: 'R:2', side: 'receiver', values: {A: 1}},
        ]);
        expect(out.map(pairStatus)).toEqual(['done', 'failed', 'failed']);
        expect(out[2]!.error).toBe('the links changed');
        expect(seen).toEqual([1, 2, 3]);
        expect(madePairs(out).map(pairKey)).toEqual(['S:1>R:1']);
        expect(pairText(out[0]!)).toBe('set up');
        expect(pairText(out[2]!)).toBe('failed: the links changed');
        expect(pairText({sender: 's', receiver: 'r', result: {interface: 'x', status: 'failed', revision: '', steps: []}})).toBe('failed: ');
        expect(pairText({sender: 's', receiver: 'r', result: {interface: 'x', status: 'done', revision: '', steps: []}})).toBe('set up');
        const throwsText = await applyPairs(async () => Promise.reject('plain'), 'HmIP-RF', '', [pairs[0]!], edit);
        expect(throwsText[0]!.error).toBe('plain');
    });
    it('sums the set up', () => {
        const list = [
            {sender: 'a', receiver: 'b', result: res('done', '')},
            {sender: 'a', receiver: 'c', result: res('pending', '')},
        ];
        expect(pairsSummary(list)).toEqual({status: 'pending', text: '1 of 2 links set up, 1 wait for a device, 0 failed'});
        expect(pairsSummary([...list, {sender: 'x', receiver: 'y', error: 'e'}]).status).toBe('failed');
        expect(pairsSummary([list[0]!]).status).toBe('done');
    });
});

describe('removing a set and undoing it', () => {
    const snap = (sender: string, rev: string): Snapshot => ({interface: 'HmIP-RF', sender, receiver: 'R:1', undo: {interface: 'HmIP-RF', revision: rev, steps: [{op: 'add', sender, receiver: 'R:1'}]}});
    it('removes one after the other, and says what could not be removed', async () => {
        const remove = vi.fn(async (p: {sender: string}) => {
            if (p.sender === 'bad') throw new Error('refused');
            return snap(p.sender, 'rev-' + p.sender);
        });
        const out = await removePairs(remove, [{sender: 'a', receiver: 'R:1'}, {sender: 'bad', receiver: 'R:1'}, {sender: 'b', receiver: 'R:1'}]);
        expect(out.removed.map((s) => s.sender)).toEqual(['a', 'b']);
        expect(out.errors).toEqual(['bad → R:1: refused']);
        const s = await removePairs(async () => Promise.reject('x'), [{sender: 'a', receiver: 'b'}]);
        expect(s.errors).toEqual(['a → b: x']);
    });
    it('undoes with the revision after the last removal, then each next one\'s', async () => {
        const revs: (string | undefined)[] = [];
        const answers: (PlanResult | Error)[] = [res('done', 'u1'), res('failed', 'u2', 'R:1', 'nope'), new Error('gone')];
        const apply = async (p: Plan) => {
            revs.push(p.revision);
            const a = answers.shift()!;
            if (a instanceof Error) throw a;
            return a;
        };
        const out = await undoRemoved(apply, [snap('a', 'r1'), snap('b', 'r2'), snap('c', 'r3')]);
        expect(revs).toEqual(['r3', 'u1', 'u2']);
        expect(out).toEqual({done: 1, remade: [{sender: 'a', receiver: 'R:1'}], errors: ['b → R:1: nope', 'c → R:1: gone']});
        expect(await undoRemoved(apply, [])).toEqual({done: 0, remade: [], errors: []});
        const plain = await undoRemoved(async () => Promise.reject('p'), [snap('a', 'r')]);
        expect(plain.errors).toEqual(['a → R:1: p']);
        const noRev = await undoRemoved(async () => ({interface: 'x', status: 'done', revision: '', steps: []}), [snap('a', 'r'), snap('b', 'r2')]);
        expect(noRev.done).toBe(2);
        expect(noRev.remade).toEqual([{sender: 'a', receiver: 'R:1'}, {sender: 'b', receiver: 'R:1'}]);
    });
});
