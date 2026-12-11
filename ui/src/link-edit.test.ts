import {addMessages, i18n} from 'occulite-ui/i18n';
import {beforeAll, describe, expect, it} from 'vitest';

import {
    changedWrites,
    changePlan,
    createPlan,
    journalAction,
    journalChange,
    journalNote,
    journalSubject,
    journalTime,
    newLinkItem,
    parseNewLink,
    proposedName,
    resultLines,
    resultText,
    type JournalEntry,
    type PlanResult,
} from './link-edit.js';
import type {LinkEnd} from './links.js';
import {MESSAGES} from './messages.js';

beforeAll(() => {
    addMessages(MESSAGES);
    i18n.language = 'en';
});

const end = (address: string, name: string, device = 'Dev'): LinkEnd => ({address, name, device: address.split(':')[0], device_name: device, type: 'KEY'}) as unknown as LinkEnd;

describe('changedWrites', () => {
    it('keeps only what differs', () => {
        expect(changedWrites({A: 1, B: true, C: 'x', D: 0.5}, {A: 1, B: 'true', C: 'y', D: 0.5000000000001, E: 3} as never)).toEqual({C: 'y', E: 3});
        expect(changedWrites({B: 1}, {B: false})).toEqual({B: false});
        expect(changedWrites({B: true}, {B: 'maybe'})).toEqual({B: 'maybe'});
        expect(changedWrites({N: 2}, {N: 3})).toEqual({N: 3});
    });
});

describe('plans', () => {
    const edit = {receiver: {X: 1}, sender: {Y: true}};
    it('creates one link per receiver with its values', () => {
        const p = createPlan('HmIP-RF', 'r1', 'S:1', [{address: 'R:1', name: 'a', description: ''}, {address: 'R:2', name: 'b', description: 'd'}], edit);
        expect(p.revision).toBe('r1');
        expect(p.steps.map((s) => `${s.op} ${s.receiver} ${s.side ?? ''}`)).toEqual(['add R:1 ', 'link R:1 receiver', 'link R:1 sender', 'add R:2 ', 'link R:2 receiver', 'link R:2 sender']);
        expect(createPlan('HmIP-RF', '', 'S:1', [{address: 'R:1', name: 'a', description: ''}], {receiver: {}, sender: {}}).steps).toHaveLength(1);
    });
    it('changes a link', () => {
        expect(changePlan('HmIP-RF', 'r', 'S:1', 'R:1', edit, {name: 'n', description: ''}).steps.map((s) => s.op)).toEqual(['link', 'link', 'info']);
        expect(changePlan('HmIP-RF', 'r', 'S:1', 'R:1', {receiver: {}, sender: {}}).steps).toEqual([]);
    });
    it('proposes a name', () => {
        expect(proposedName(end('S:1', 'Taster'), end('R:1', 'Licht'))).toContain('Taster');
    });
});

describe('results', () => {
    const res = (status: PlanResult['status'], steps: PlanResult['steps'], extra: Partial<PlanResult> = {}): PlanResult => ({interface: 'HmIP-RF', status, steps, revision: '', ...extra});
    it('says per receiver what happened', () => {
        const r = res('done', [
            {step: {op: 'add', receiver: 'R:1'}, status: 'done'},
            {step: {op: 'link', receiver: 'R:1'}, status: 'done', differs: ['X']},
            {step: {op: 'add', receiver: 'R:2'}, status: 'done'},
            {step: {op: 'link', receiver: 'R:3'}, status: 'pending'},
            {step: {op: 'master', channel: 'V:1'}, status: 'done'},
        ]);
        expect(resultLines(r).map((l) => `${l.receiver} ${l.status}`)).toEqual(['R:1 done', 'R:2 done', 'R:3 pending', 'V:1 done']);
        expect(resultLines(r)[0]?.text).toContain('X');
        expect(resultText(r)).toBe('Done.');
        expect(resultText(res('pending', []))).toContain('device');
    });
    it('says what failed and what was undone', () => {
        const r = res('failed', [
            {step: {op: 'add', receiver: 'R:1'}, status: 'undone'},
            {step: {op: 'add', receiver: 'R:2'}, status: 'failed', error: 'boom'},
            {step: {op: 'info'}, status: 'skipped'},
        ], {rolled_back: true});
        const lines = resultLines(r);
        expect(lines[0]?.status).toBe('failed');
        expect(lines[1]?.text).toContain('boom');
        expect(resultText(r)).toContain('undone');
        expect(resultText(res('failed', []))).toBe('Failed.');
        expect(resultText(res('failed', [], {undo_errors: ['x', 'y']}))).toContain('x; y');
    });
});

describe('the journal', () => {
    const e = (x: Partial<JournalEntry>): JournalEntry => ({at: '2026-12-11T08:00:00Z', action: 'create', interface: 'HmIP-RF', sender: 'S:1', receiver: 'R:1', ...x});
    it('names the action', () => {
        const acts: JournalEntry['action'][] = ['create', 'change', 'delete', 'rule', 'completed', 'failed'];
        const words = acts.flatMap((a) => [journalAction(e({action: a})), journalAction(e({action: a, status: 'failed'}))]);
        expect(new Set(words).size).toBe(10);
        expect(journalAction(e({action: 'other' as never}))).toBe('other');
        const bridges: JournalEntry['action'][] = ['bridge-create', 'bridge', 'bridge-delete', 'bridge-import'];
        const bw = bridges.flatMap((a) => [journalAction(e({action: a})), journalAction(e({action: a, status: 'failed'}))]);
        expect(new Set(bw).size).toBe(7);
    });
    it('names the subject', () => {
        expect(journalSubject(e({sender_name: 'Taster', receiver_name: 'Licht'}))).toBe('Taster → Licht');
        expect(journalSubject(e({sender: undefined, receiver: undefined}))).toBe(' → ');
        expect(journalSubject(e({channel: 'V:1'}))).toBe('V:1');
        expect(journalSubject(e({channel: 'V:1', receiver_name: 'Kanal'}))).toBe('Kanal');
    });
    it('says what changed', () => {
        const s = (de: string, en = de) => ({summary: {de, en}});
        expect(journalChange(e({after: s('Ein', 'On')}), 'en')).toBe('On');
        expect(journalChange(e({action: 'delete', before: s('Aus')}), 'de')).toBe('Aus');
        expect(journalChange(e({action: 'change', before: s('A'), after: s('B')}), 'de')).toBe('A → B');
        expect(journalChange(e({action: 'change', before: {...s('A'), values: {X: 1}}, after: {...s('A'), values: {X: 2.12345, Y: true, UI_HINT: 3}, name: 'n'}}), 'de')).toBe('X 1 → 2.123; Y true');
        expect(journalChange(e({action: 'change', before: {name: 'a'}, after: {name: ''}}), 'en')).toContain('a → –');
        expect(journalChange(e({action: 'rule', before: {values: {L: 0}}, after: {values: {L: 1}}}), 'en')).toBe('L 0 → 1');
        expect(journalChange(e({after: {summary: {de: 'nur de'}}}), 'en')).toBe('nur de');
    });
    it('words its note in the page\'s language', () => {
        expect(journalNote(e({}))).toBe('');
        expect(journalNote(e({note: 'logic-bridge:pdt-3'}))).toBe('logic-bridge:pdt-3');
        expect(journalNote(e({note_key: 'assistant-proposed'}))).toBe('proposed by the assistant');
        expect(journalNote(e({note_key: 'unknown', note: 'x'}))).toBe('x');
        i18n.language = 'de';
        expect(journalNote(e({note_key: 'assistant-proposed', note: 'device answered no'}))).toBe('vom Assistenten vorgeschlagen; device answered no');
        expect(journalNote(e({note_key: 'assistant-undone'}))).toBe('Vorschlag des Assistenten rückgängig gemacht');
        // entries written before the keys: the assistant's notes in English
        expect(journalNote(e({note: 'proposed by the assistant'}))).toBe('vom Assistenten vorgeschlagen');
        expect(journalNote(e({note: "the assistant's proposal undone; timeout"}))).toBe('Vorschlag des Assistenten rückgängig gemacht; timeout');
        expect(journalNote(e({note: 'proposed by the assistants'}))).toBe('proposed by the assistants');
        i18n.language = 'en';
    });
    it('shows the time', () => {
        expect(journalTime('2026-12-11T08:00:00Z', 'de')).toMatch(/11\.12\.26/);
        expect(journalTime('2026-12-11T08:00:00Z', 'en')).toMatch(/11\/12\/2026/);
        expect(journalTime('nonsense', 'en')).toBe('nonsense');
    });
});

describe('the new link route', () => {
    it.each([
        ['new', {iface: '', sender: '', senders: [], receivers: []}],
        ['new?sender=HmIP-RF/S:1&receiver=HmIP-RF/R:1&receiver=R:2&receiver=BidCos-RF/X:1&profile=3', {iface: 'HmIP-RF', sender: 'S:1', senders: ['S:1'], receivers: ['R:1', 'R:2'], profile: 3}],
        ['new?receiver=HmIP-RF/R:1&profile=x', {iface: 'HmIP-RF', sender: '', senders: [], receivers: ['R:1']}],
        ['new?sender=S:1', {iface: '', sender: 'S:1', senders: ['S:1'], receivers: []}],
        // several senders, of one interface, each once
        ['new?sender=HmIP-RF/S:1&sender=HmIP-RF/S:2&sender=BidCos-RF/X:1&sender=HmIP-RF/S:1&receiver=R:1', {iface: 'HmIP-RF', sender: 'S:1', senders: ['S:1', 'S:2'], receivers: ['R:1']}],
    ])('%s', (item, want) => {
        expect(parseNewLink(item)).toEqual(want);
    });
    it('round-trips', () => {
        const n = {iface: 'HmIP-RF', sender: 'S:1', senders: ['S:1', 'S:2'], receivers: ['R:1', 'R:2'], profile: 0};
        expect(parseNewLink(newLinkItem(n))).toEqual(n);
        expect(newLinkItem({iface: 'HmIP-RF', sender: 'S:1', receivers: []})).toBe('new?sender=HmIP-RF%2FS%3A1');
        expect(newLinkItem({iface: '', sender: '', receivers: []})).toBe('new');
    });
});
