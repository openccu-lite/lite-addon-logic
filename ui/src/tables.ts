// The lists of programs and system variables as the kit's DataTable draws them (task 64): what
// each column sorts and filters by, and the table's state in the address. The hash of task 62
// names the tab; what follows its `?` is the list's sorting, its search and its column filters -
// `#/variables?sort=-value&q=regen&f.type=number` - so a reload, a link and the back button show
// the same rows in the same order.
import type {SortState} from 'occulite-ui/table';

import type {ProgramView, VariableView} from './model.js';

/** What a list shows of its rows: the sorting, the search over all columns, the columns' own filters. */
export interface TableState {
    sort: SortState | undefined;
    filter: string;
    columnFilters: Record<string, string>;
    /**
     * The device the list is narrowed to, `Interface/ADDRESS` or `Interface/ADDRESS:CHANNEL`
     * (task 83): only the programs that name it. lite-addon-devices' "Programs" button links
     * `#/programs?device=HmIP-RF/0001D3C99C3C93`.
     */
    device?: string;
}

/** What the address may name as a device: an interface, a slash, an address with an optional channel. */
const DEVICE = /^[A-Za-z][A-Za-z0-9_-]{0,31}\/[A-Za-z0-9_.-]{1,64}(:[0-9]{1,3})?$/;
export const isDeviceRef = (s: string) => DEVICE.test(s);

export const emptyTable = (): TableState => ({sort: undefined, filter: '', columnFilters: {}});

/** The tabs whose list keeps its state in the address. */
export const TABLE_TABS = ['programs', 'variables'] as const;
export type TableTab = (typeof TABLE_TABS)[number];
export const isTableTab = (tab: string): tab is TableTab => (TABLE_TABS as readonly string[]).includes(tab);

/** The columns each list has: a sorting or a filter for another one is not taken from an address. */
export const TABLE_COLUMNS: Record<TableTab, readonly string[]> = {
    programs: ['state', 'name', 'note', 'marks', 'triggers', 'last', 'next', 'active'],
    variables: ['name', 'note', 'type', 'marks', 'channel', 'users', 'value', 'time'],
};

/** The table state a hash names after its `?`; what it does not name, or names wrongly, is left out. */
export function parseTable(hash: string, columns: readonly string[]): TableState {
    const state = emptyTable();
    const at = hash.indexOf('?');
    if (at < 0) return state;
    for (const [name, value] of new URLSearchParams(hash.slice(at + 1))) {
        if (name === 'sort') {
            const key = value.replace(/^-/, '');
            if (columns.includes(key)) state.sort = {key, direction: value.startsWith('-') ? 'desc' : 'asc'};
        } else if (name === 'device' && columns === TABLE_COLUMNS.programs && isDeviceRef(value)) {
            state.device = value;
        } else if (name === 'q') {
            state.filter = value;
        } else if (name.startsWith('f.') && columns.includes(name.slice(2)) && value !== '') {
            state.columnFilters[name.slice(2)] = value;
        }
    }
    return state;
}

/** What follows the route in the hash for a table state: '' for a list as it comes. */
export function tableQuery(state: TableState): string {
    const params = new URLSearchParams();
    if (state.sort) params.set('sort', (state.sort.direction === 'desc' ? '-' : '') + state.sort.key);
    if (state.filter !== '') params.set('q', state.filter);
    for (const key of Object.keys(state.columnFilters).sort()) {
        if (state.columnFilters[key]) params.set('f.' + key, state.columnFilters[key]);
    }
    // (the device first, its slash and colon as they are: `?device=HmIP-RF/0001D3C99C3C93:1`)
    const device = state.device ? 'device=' + encodeURIComponent(state.device).replace(/%2F/g, '/').replace(/%3A/g, ':') : '';
    const query = [device, params.toString()].filter(Boolean).join('&');
    return query ? '?' + query : '';
}

export const sameTable = (a: TableState, b: TableState) => tableQuery(a) === tableQuery(b);

/** The time of a stamp as a number to sort by; none for no stamp, or one that is no date. */
export function stamp(iso: string | undefined): number | undefined {
    if (!iso) return undefined;
    const ms = Date.parse(iso);
    return Number.isNaN(ms) || new Date(ms).getFullYear() < 2000 ? undefined : ms;
}

/** A program's state as the id its filter and the address use, whatever the language. */
export function programStateId(p: ProgramView, now = Date.now()): 'faulty' | 'paused' | 'active' | 'inactive' {
    if (p.problems.length > 0) return 'faulty';
    if (p.state.paused_until && Date.parse(p.state.paused_until) > now) return 'paused';
    return p.program.active ? 'active' : 'inactive';
}

/** The order the states sort in: what needs attention first. */
export const PROGRAM_STATES = ['faulty', 'paused', 'active', 'inactive'] as const;
export const programStateRank = (p: ProgramView, now = Date.now()) => PROGRAM_STATES.indexOf(programStateId(p, now));

/** A variable's type as the list names it: a computed value is a type of its own there. */
export const variableTypeId = (v: VariableView) => (v.def.computed ? 'computed' : v.def.type);
export const VARIABLE_TYPES = ['bool', 'alarm', 'number', 'list', 'string', 'computed'] as const;

/**
 * What a variable's value sorts by: a number as a number, a truth value as 0 or 1, anything else
 * as its text - and nothing for a value that is not known, which stands last.
 */
export function valueSortKey(v: VariableView, text: string): number | string | undefined {
    if (v.unknown || v.value === null || v.value === undefined) return undefined;
    if (typeof v.value === 'number') return v.value;
    if (typeof v.value === 'boolean') return v.value ? 1 : 0;
    return text;
}
