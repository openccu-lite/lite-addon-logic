import {addMessages, i18n} from 'occulite-ui/i18n';
import {beforeAll, describe, expect, it} from 'vitest';

import {LEVELS, levelCounts, levelText, levelTitle, programLevel, programNotes, sortByLevel, statusTitle} from './import-notes.js';
import {MESSAGES} from './messages.js';
import type {ProgramReport} from './model.js';

beforeAll(() => {
    addMessages(MESSAGES);
    i18n.language = 'en';
});

const program = (id: number, more: Partial<ProgramReport>): ProgramReport => ({id, name: 'P' + id, status: 'imported', was_active: true, active: true, ...more});
const calm = program(1, {notes: [{code: 'at-start'}, {code: 'order'}]});
const plain = program(2, {});
const script = program(3, {status: 'inactive', active: false, reasons: [{code: 'script'}], notes: [{code: 'at-start'}]});
const skipped = program(4, {status: 'skipped', active: false, reasons: [{code: 'counter-program'}]});
const root = program(5, {notes: [{code: 'order'}, {code: 'command-root', args: ['/sbin/reboot']}]});
const chosen = program(6, {status: 'inactive', active: false, reasons: [{code: 'all-inactive'}]});
const wasOff = program(7, {was_active: false, active: false});

describe('the import notes by level', () => {
    it('each note has its level, the most pressing first', () => {
        expect(programNotes(calm).map((n) => n.level)).toEqual(['calm', 'calm']);
        expect(programNotes(script)).toEqual([{note: {code: 'script'}, level: 'check'}, {note: {code: 'at-start'}, level: 'calm'}]);
        expect(programNotes(skipped)).toEqual([{note: {code: 'counter-program'}, level: 'bad'}]);
        // a note that asks for a look moves up, the others keep their order
        expect(programNotes(root).map((n) => n.note.code)).toEqual(['command-root', 'order']);
        // "import everything inactive" was the reader's own choice
        expect(programNotes(chosen)[0]!.level).toBe('calm');
        expect(programNotes(plain)).toEqual([]);
    });
    it('a program has the level of its most pressing note; without notes it behaves as on the CCU', () => {
        expect([calm, plain, script, skipped, root, chosen].map(programLevel)).toEqual(['calm', 'calm', 'check', 'bad', 'check', 'calm']);
        expect(programLevel(program(8, {status: 'skipped'}))).toBe('bad');
    });
    it('the rows: what needs a look first, else in the order of the report', () => {
        expect(sortByLevel([calm, plain, script, skipped, root, chosen]).map((p) => p.id)).toEqual([4, 3, 5, 1, 2, 6]);
    });
    it('are counted and said', () => {
        expect(levelCounts([calm, plain, script, skipped, root, chosen])).toEqual({bad: 1, check: 2, calm: 3});
        expect(LEVELS.map((l) => levelText(l, 2))).toEqual(['2 not imported', '2 to check', '2 as on the CCU']);
        expect(LEVELS.map(levelTitle).every((s) => s.endsWith('.'))).toBe(true);
        i18n.language = 'de';
        expect(levelText('calm', 13)).toBe('13 wie auf der CCU');
        i18n.language = 'en';
    });
    it('the result pill says why it is what it is', () => {
        expect([skipped, script, calm, wasOff].map(statusTitle)).toEqual([
            'Not imported: the notes say why.',
            'Imported inactive: the notes say why.',
            'Imported active, as it was on the CCU.',
            'Imported inactive, as it was on the CCU.',
        ]);
    });
});
