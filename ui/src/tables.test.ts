import {compareCells, buildRows, type DataTableColumn} from 'occulite-ui/table';
import {describe, expect, it} from 'vitest';

import type {ProgramView, VariableView} from './model.js';
import {
    PROGRAM_STATES, TABLE_COLUMNS, VARIABLE_TYPES, emptyTable, isTableTab, parseTable, programStateId, programStateRank, sameTable, stamp, tableQuery, valueSortKey, variableTypeId,
    type TableState,
} from './tables.js';

const COLS = TABLE_COLUMNS.variables;

describe('the table state in the address', () => {
    it.each<[string, TableState]>([
        ['#/variables', emptyTable()],
        ['#/variables?', emptyTable()],
        ['', emptyTable()],
        ['#/variables?sort=name', {sort: {key: 'name', direction: 'asc'}, filter: '', columnFilters: {}}],
        ['#/variables?sort=-value', {sort: {key: 'value', direction: 'desc'}, filter: '', columnFilters: {}}],
        ['#/variables?q=regen+markise', {sort: undefined, filter: 'regen markise', columnFilters: {}}],
        ['#/variables?q=T%C3%BCr%20%26%20Tor', {sort: undefined, filter: 'Tür & Tor', columnFilters: {}}],
        ['#/variables?f.type=number&f.name=au%C3%9Fen', {sort: undefined, filter: '', columnFilters: {type: 'number', name: 'außen'}}],
        ['#/variables?sort=-time&q=x&f.type=bool', {sort: {key: 'time', direction: 'desc'}, filter: 'x', columnFilters: {type: 'bool'}}],
        // what the list has no column for, an empty filter and anything else are left out
        ['#/variables?sort=nothing&f.nothing=1&f.type=&x=1', emptyTable()],
        ['#/variables?sort=-', emptyTable()],
    ])('%s', (hash, want) => {
        expect(parseTable(hash, COLS)).toEqual(want);
    });

    it.each<[TableState, string]>([
        [emptyTable(), ''],
        [{sort: {key: 'name', direction: 'asc'}, filter: '', columnFilters: {}}, '?sort=name'],
        [{sort: {key: 'value', direction: 'desc'}, filter: 'Tür & Tor', columnFilters: {type: 'number', name: 'außen'}}, '?sort=-value&q=T%C3%BCr+%26+Tor&f.name=au%C3%9Fen&f.type=number'],
        // an empty field is no filter
        [{sort: undefined, filter: '', columnFilters: {type: ''}}, ''],
    ])('%o -> %s', (state, want) => {
        expect(tableQuery(state)).toBe(want);
        // and back: what the address says is what the list shows
        expect(tableQuery(parseTable('#/variables' + want, COLS))).toBe(want);
    });

    it('knows the same state in another spelling, and the tabs that have a list', () => {
        expect(sameTable(parseTable('#/x?f.type=bool&f.name=a', COLS), parseTable('#/x?f.name=a&f.type=bool&f.note=', COLS))).toBe(true);
        expect(sameTable(parseTable('#/x?sort=name', COLS), parseTable('#/x?sort=-name', COLS))).toBe(false);
        expect(isTableTab('programs')).toBe(true);
        expect(isTableTab('variables')).toBe(true);
        expect(isTableTab('history')).toBe(false);
        // a column of the other list is not this one's
        expect(parseTable('#/programs?sort=value&f.state=active', TABLE_COLUMNS.programs)).toEqual({sort: undefined, filter: '', columnFilters: {state: 'active'}});
    });

    it('narrows the program list to a device (task 83)', () => {
        const P = TABLE_COLUMNS.programs;
        expect(parseTable('#/programs?device=HmIP-RF/0001D3C99C3C93', P)).toEqual({sort: undefined, filter: '', columnFilters: {}, device: 'HmIP-RF/0001D3C99C3C93'});
        expect(parseTable('#/programs?device=HmIP-RF%2F0001D3C99C3C93%3A1&q=x', P).device).toBe('HmIP-RF/0001D3C99C3C93:1');
        // what is no device, and the variables' list, take none
        for (const bad of ['0001D3C99C3C93', 'HmIP-RF/', 'Hm IP/X', 'HmIP-RF/X:1:2', 'a/b/c']) {
            expect(parseTable('#/programs?device=' + encodeURIComponent(bad), P).device).toBeUndefined();
        }
        expect(parseTable('#/variables?device=HmIP-RF/X', COLS).device).toBeUndefined();
        // first in the address, slash and colon as they are
        const state = {sort: {key: 'name', direction: 'asc' as const}, filter: 'licht', columnFilters: {}, device: 'HmIP-RF/0001D3C99C3C93:1'};
        expect(tableQuery(state)).toBe('?device=HmIP-RF/0001D3C99C3C93:1&sort=name&q=licht');
        expect(tableQuery(parseTable('#/programs' + tableQuery(state), P))).toBe(tableQuery(state));
        expect(tableQuery({...emptyTable(), device: 'HmIP-RF/X'})).toBe('?device=HmIP-RF/X');
        expect(sameTable({...emptyTable(), device: 'HmIP-RF/X'}, emptyTable())).toBe(false);
    });
});

const program = (key: string, over: {active?: boolean; problems?: string[]; paused?: string; last?: string} = {}): ProgramView =>
    ({
        program: {key, name: key, active: over.active ?? true},
        problems: over.problems ?? [],
        triggers: [],
        script: false,
        time: false,
        state: {key, paused_until: over.paused, last_run: over.last ? {time: over.last, block: 1} : undefined},
    }) as unknown as ProgramView;

const variable = (key: string, type: string, value: unknown, over: Partial<VariableView> & {computed?: boolean} = {}): VariableView =>
    ({def: {key, name: key, type, computed: over.computed ? {} : undefined}, value, users: [], ...over}) as unknown as VariableView;

describe('what the columns sort and filter by', () => {
    const NOW = Date.parse('2026-11-28T12:00:00Z');

    it('a program\'s state: faulty before paused before active before inactive', () => {
        const ps = [
            program('aus', {active: false}),
            program('an'),
            program('pause', {paused: '2026-11-28T13:00:00Z'}),
            program('pause-vorbei', {paused: '2026-11-28T11:00:00Z'}),
            program('kaputt', {problems: ['x'], active: false}),
        ];
        expect(ps.map((p) => programStateId(p, NOW))).toEqual(['inactive', 'active', 'paused', 'active', 'faulty']);
        expect(ps.map((p) => programStateRank(p, NOW))).toEqual([3, 2, 1, 2, 0]);
        expect([...PROGRAM_STATES]).toEqual(['faulty', 'paused', 'active', 'inactive']);
        // (without a clock handed in: now)
        expect(programStateId(program('x', {paused: '2999-01-01T00:00:00Z'}))).toBe('paused');
        expect(programStateRank(program('x'))).toBe(2);
    });

    it('a stamp: its time, and none for no date', () => {
        expect(stamp('2026-11-28T12:00:00Z')).toBe(NOW);
        expect(stamp(undefined)).toBeUndefined();
        expect(stamp('')).toBeUndefined();
        expect(stamp('gestern')).toBeUndefined();
        // the daemon's "never": the year 1
        expect(stamp('0001-01-01T00:00:00Z')).toBeUndefined();
    });

    it('a variable\'s type: computed is one of its own', () => {
        expect(variableTypeId(variable('a', 'number', 1))).toBe('number');
        expect(variableTypeId(variable('a', 'number', 1, {computed: true}))).toBe('computed');
        expect(VARIABLE_TYPES).toContain('alarm');
    });

    it('a value: numbers as numbers, truth as 0 and 1, text as text, the unknown last', () => {
        expect(valueSortKey(variable('a', 'number', 21.5), '21,5 °C')).toBe(21.5);
        expect(valueSortKey(variable('a', 'bool', true), 'an')).toBe(1);
        expect(valueSortKey(variable('a', 'bool', false), 'aus')).toBe(0);
        expect(valueSortKey(variable('a', 'string', 'Tür'), 'Tür')).toBe('Tür');
        expect(valueSortKey(variable('a', 'number', 0, {unknown: true}), '')).toBeUndefined();
        expect(valueSortKey(variable('a', 'string', null), '–')).toBeUndefined();
    });

    it('sorts a list the German way and keeps equal rows as they came (the kit\'s table)', () => {
        const names = ['Zeit', 'Öl 10', 'äpfel', 'Öl 9', 'Apfel', 'Oben'];
        const rows = names.map((name, i) => variable(name, i % 2 ? 'number' : 'bool', i));
        const columns: DataTableColumn<VariableView>[] = [
            {key: 'name', label: 'Name', value: (v) => v.def.name},
            {key: 'type', label: 'Typ', value: variableTypeId},
            {key: 'value', label: 'Wert', value: (v) => String(v.value), sortValue: (v) => valueSortKey(v, String(v.value))},
        ];
        const order = (key: string, direction: 'asc' | 'desc') =>
            buildRows({rows, columns, getId: (v) => v.def.key, expanded: new Set<string>(), sort: {key, direction}}).map((r) => r.row.def.name);
        // what `localeCompare('de', {numeric: true})` says: umlauts with their base letters, 9 before 10
        const german = [...names].sort((a, b) => a.localeCompare(b, 'de', {numeric: true, sensitivity: 'base'}));
        expect(order('name', 'asc')).toEqual(german);
        expect(german).toEqual(['äpfel', 'Apfel', 'Oben', 'Öl 9', 'Öl 10', 'Zeit']);
        expect(order('name', 'desc')).toEqual(['Zeit', 'Öl 10', 'Öl 9', 'Oben', 'äpfel', 'Apfel']);
        // stable: inside a type the rows keep the order they came in, in both directions
        expect(order('type', 'asc')).toEqual(['Zeit', 'äpfel', 'Apfel', 'Öl 10', 'Öl 9', 'Oben']);
        expect(order('type', 'desc')).toEqual(['Öl 10', 'Öl 9', 'Oben', 'Zeit', 'äpfel', 'Apfel']);
        // by the number, not by its text ("10" before "9")
        expect(order('value', 'desc')[0]).toBe('Oben');
        expect(compareCells('Öl 9', 'Öl 10')).toBeLessThan(0);
    });
});
