<script lang="ts">
    // The program list: search, state, what triggers each, the last run; a click opens the
    // program in the CCU's row layout, from where it is edited, copied or removed; "New
    // program" opens the editor on an empty one. Every row has the same
    // height: a text that does not fit its column is cut, and is whole in its tooltip.
    import {DataTable} from 'occulite-ui';
    import {MediaQuery} from 'svelte/reactivity';
    import {i18n, t} from 'occulite-ui/i18n';
    import type {DataTableColumn} from 'occulite-ui/table';

    import {get} from './api.js';
    import HelpLink from './HelpLink.svelte';
    import Marks from './Marks.svelte';
    import ProgramDetail from './ProgramDetail.svelte';
    import {askAssistant, assistantUI} from './ask.svelte.js';
    import {channelLabels} from './labels.svelte.js';
    import ProgramEditor from './ProgramEditor.svelte';
    import SourceEditor from './SourceEditor.svelte';
    import type {Program, ProgramView} from './model.js';
    import {blockText, context, dateTime, nameTitle, programMarks, programState, triggerSummary, wallTime, type Overview} from './model.js';
    import {PROGRAM_STATES, emptyTable, programStateId, programStateRank, stamp, type TableState} from './tables.js';

    let {
        overview,
        open = $bindable(''),
        table = $bindable(emptyTable()),
        proposal = $bindable(null),
        onactive,
        onrun,
        onimport,
        onsettings,
        onsave,
        ondelete,
        ondirty,
        onrefresh,
        onlink,
    }: {
        overview: Overview;
        /** The key of the program that is shown; '' shows the list. */
        open?: string;
        /** The list's sorting, search and column filters: the address keeps them (task 64). */
        table?: TableState;
        /** An assistant's proposal to open in the editor: the program it changes ('' a new one). */
        proposal?: {key: string; program: Program} | null;
        onactive: (key: string, active: boolean) => void;
        onrun: (key: string, mode: string) => void;
        onimport: () => void;
        onsettings: () => void;
        /** Stores a program (key '' for a new one): answers the key it has now, or what was wrong. */
        onsave: (key: string, program: Program) => Promise<{key?: string; error?: string}>;
        ondelete: (key: string) => Promise<boolean>;
        ondirty: (dirty: boolean) => void;
        /** Something was changed past the page's own actions (a version brought back). */
        onrefresh: () => void;
        /** Opens a direct link (its route item) in the links tab. */
        onlink?: (item: string) => void;
    } = $props();

    let internal = $state(false);
    // under a finger the switch is taller: a card has room for it
    const coarse = new MediaQuery('pointer: coarse');
    // the editor: on a program, on a copy of one, or on a new one
    let editing = $state<{program: Program | null; copy: boolean; at: string; proposed?: Program} | null>(null);
    const edit = (program: Program | null, copy: boolean) => (editing = {program, copy, at: open});
    // the address moved the page to another program or to the list (back, forward, a link): the
    // editor goes with it - with changes in it the page has asked before
    $effect(() => {
        if (editing && editing.at !== open) editing = null;
    });
    // an assistant's proposal: the editor on its program (or on a new one), with the proposal in it
    $effect(() => {
        if (!proposal || proposal.key !== open) return;
        const p = proposal;
        proposal = null;
        editing = {program: p.key ? (overview.programs.find((v) => v.program.key === p.key)?.program ?? null) : null, copy: false, at: open, proposed: p.program};
    });
    // the source editor on the program that is shown: the same program as its file's text
    let source = $state('');
    $effect(() => {
        if (source && source !== open) source = '';
    });

    async function save(program: Program): Promise<string> {
        const res = await onsave(editing?.copy ? '' : program.key, program);
        if (res.error) return res.error;
        open = res.key ?? '';
        editing = null;
        return '';
    }

    async function remove(key: string) {
        if (await ondelete(key)) open = '';
    }

    // the datapoints in the devices' words where there are some (the list's triggers, the program's page)
    const ctx = $derived({...context(overview), labels: channelLabels});
    $effect(() => channelLabels.want([], i18n.language));
    const hidden = $derived(overview.programs.filter((p) => p.program.internal).length);
    // narrowed to a device (`#/programs?device=HmIP-RF/0001…`, task 83): the daemon says which
    // programs name it - the same answer other addons get - and the device's name; asked again
    // when the programs change
    let using = $state<{ref: string; name: string; keys: Set<string>; error?: string} | null>(null);
    $effect(() => {
        const ref = table.device;
        void overview.programs;
        if (!ref) return;
        let gone = false;
        get<{name: string; programs: {key: string}[]}>(`api/v1/devices/using?device=${encodeURIComponent(ref)}&lang=${i18n.language}`).then(
            (a) => {
                if (!gone) using = {ref, name: a.name, keys: new Set(a.programs.map((p) => p.key))};
            },
            (e: unknown) => {
                if (!gone) using = {ref, name: '', keys: new Set(), error: e instanceof Error ? e.message : String(e)};
            },
        );
        return () => (gone = true);
    });
    const byDevice = $derived(table.device && using?.ref === table.device ? using : null);
    const rows = $derived(overview.programs.filter((p) => (internal || !p.program.internal) && (!table.device || (byDevice?.keys.has(p.program.key) ?? false))));
    const current = $derived(overview.programs.find((p) => p.program.key === open));

    const lastRun = (p: ProgramView) => (p.state.last_run ? dateTime(p.state.last_run.time, i18n.language) + ' · ' + blockText(p.state.last_run.block) : '');
    const nextTime = (p: ProgramView) => (p.state.next_time ? wallTime(p.state.next_time, i18n.language) : '');
    // The columns are homematic-manager's kind (the kit's DataTable): each has its width, so
    // nothing moves when the list is sorted or filtered; what a cell shows is drawn below, what
    // it sorts and filters by is said here. A narrow window leaves columns out instead of
    // scrolling sideways (task 100): the higher a column's `priority`, the sooner it goes - the
    // description, the last run, the marks, the next time; under 40 rem a row is a card (below).
    const columns = $derived<DataTableColumn<ProgramView>[]>([
        // the switch comes first and needs no word: a pill in State says only what needs attention
        {key: 'active', label: '', width: 68, fixed: true, sortable: false, filterable: false},
        {key: 'name', label: t('Name'), width: 280, minWidth: 150, value: (p) => p.program.name},
        {
            key: 'state', label: t('State'), width: 112, fixed: true,
            value: (p) => programState(p).label, sortValue: (p) => programStateRank(p), filterValue: (p) => programStateId(p),
            filterOptions: PROGRAM_STATES.map((id) => ({value: id, label: t(id)})),
        },
        {key: 'note', label: t('Description'), width: 200, minWidth: 110, priority: 4, value: (p) => p.program.note ?? '', emptyLast: true},
        {key: 'marks', label: t('Marks'), width: 164, fixed: true, priority: 2, value: (p) => programMarks(p).map((m) => m.label).join(', '), emptyLast: true},
        {key: 'triggers', label: t('Triggered by'), width: 220, minWidth: 120, value: (p) => triggerSummary(p, ctx).join(', '), emptyLast: true},
        {key: 'last', label: t('Last run'), width: 196, fixed: true, priority: 3, value: lastRun, sortValue: (p) => stamp(p.state.last_run?.time), emptyLast: true},
        {key: 'next', label: t('Next time'), width: 132, fixed: true, priority: 1, value: nextTime, sortValue: (p) => p.state.next_time, emptyLast: true},
    ]);
    // (every row is drawn, as the list always did - `overscan` - so the browser's own search finds a
    // row that is scrolled out of sight; a system has some hundred programs at most)
    const shownText = (shown: number, total: number) => t('{shown} of {n} programs', {shown, n: total}, total);
    // the column filters are behind the toolbar's button; a filter the address names opens them
    let filtersOpen = $state(Object.keys(table.columnFilters).length > 0);
    // what a card's second line says: what triggers the program, and when it runs next
    const cardLine = (p: ProgramView) => {
        const triggers = triggerSummary(p, ctx);
        const next = nextTime(p);
        return [triggers.length > 0 ? triggers.join(', ') : t('no trigger'), next ? t('next run') + ' ' + next : ''].filter(Boolean).join(' · ');
    };
</script>

{#snippet toggle(p: ProgramView)}
    <input type="checkbox" class="lgc-toggle" role="switch" checked={p.program.active} aria-label={t('active')} title={p.program.active ? t('Active: click to switch it off') : t('Inactive: click to switch it on')} disabled={p.script || p.problems.length > 0} onchange={(e) => onactive(p.program.key, e.currentTarget.checked)} data-testid="program-active" />
{/snippet}

{#if editing}
    <ProgramEditor program={editing.program} copy={editing.copy} proposed={editing.proposed} {ctx} onsave={save} onclose={() => (editing = null)} {ondirty} />
{:else if current && source === current.program.key}
    <SourceEditor view={current} {ctx} onclose={() => (source = '')} {ondirty} onsaved={onrefresh} />
{:else if current}
    <ProgramDetail view={current} {ctx} {overview} onback={() => (open = '')} {onactive} {onrun} {onsettings} onrestored={onrefresh} {onlink}
        onedit={() => edit(current.program, false)} onsource={() => (source = current.program.key)} oncopy={() => edit(current.program, true)} ondelete={() => remove(current.program.key)} />
{:else}
    <section class="lgc-section lgc-section-wide lgc-tablepage">
        {#if overview.programs.length === 0}
            <div class="lgc-section-head">
                <h2>{t('Programs')}</h2>
                <HelpLink topic="program-list" />
                <span class="lgc-spacer"></span>
                <button class="hmm-button lgc-primary" onclick={() => edit(null, false)} data-testid="program-new">{t('New program')}</button>
            </div>
            <div class="lgc-notice" data-testid="no-programs">
                <p>{t('There are no programs yet. Programs of a CCU come in through the import.')}</p>
                <button class="hmm-button" onclick={onimport} data-testid="go-import">{t('Import')}</button>
            </div>
            {#if assistantUI.ready}
                <div class="lgc-notice" data-testid="no-programs-ask">
                    <p>{t('Or describe what you want: the assistant proposes a program, and you decide whether it is saved.')}</p>
                    <button class="hmm-button" onclick={() => askAssistant(t('A program that '), {}, false)} data-testid="describe-program">{t('Describe what you want')}</button>
                    <HelpLink topic="assistant-context" />
                </div>
            {/if}
        {:else}
            <div class="lgc-tablebox lgc-programs">
                <DataTable {rows} {columns} overscan={rows.length} getId={(p) => p.program.key} bind:sort={table.sort} bind:filter={table.filter} bind:columnFilters={table.columnFilters}
                    caption={t('Programs')} searchBox searchLabel={t('Search…')} countText={t('{n} programs', {n: rows.length}, rows.length)} showingText={shownText}
                    emptyText={table.device ? t('No program uses this device.') : t('No program matches the search.')} noMatchText={t('No program matches the search.')} toolbarLabel={t('Programs')}
                    onactivate={(p) => (open = p.program.key)} rowTestId={(p) => 'program-' + p.program.key} rowClass={(p) => (p.program.active ? undefined : 'lgc-off')}
                    testId="program-list" filterToggle bind:filtersOpen cardHeight={coarse.current ? 66 : 56} onrowclick={(p) => (open = p.program.key)}>
                    {#snippet toolbar()}
                        <HelpLink topic="program-list" />
                        {#if table.device}
                            <span class="lgc-chip lgc-device-filter" title={byDevice?.error ?? table.device} data-testid="device-filter">
                                <span class="lgc-cut">{t('Device: {name}', {name: byDevice?.name || table.device})}</span>
                                <button aria-label={t('Show all programs')} title={t('Show all programs')} onclick={() => (table.device = undefined)} data-testid="device-filter-clear">✕</button>
                            </span>
                            <HelpLink topic="program-list-device" />
                        {/if}
                        <button class="hmm-button lgc-primary" onclick={() => edit(null, false)} data-testid="program-new">{t('New program')}</button>
                        {#if hidden > 0}
                            <label class="lgc-check lgc-small lgc-table-option"><input type="checkbox" bind:checked={internal} data-testid="show-internal" /> <span>{t('show the {n} internal programs', {n: hidden}, hidden)}</span></label>
                        {/if}
                    {/snippet}
                    {#snippet status()}
                        <HelpLink topic="lists" />
                    {/snippet}
                    {#snippet card(p)}
                        <!-- a phone: the switch, the name and its state, then what triggers it, when it runs next and its marks -->
                        {@const st = programState(p)}
                        {@const next = nextTime(p)}
                        {@const triggers = triggerSummary(p, ctx)}
                        <div class="lgc-card-line">
                            {@render toggle(p)}
                            <button class="lgc-linklike lgc-cut lgc-card-name" title={nameTitle(p.program.name, p.program.note)} onclick={() => (open = p.program.key)} data-testid="program-open">{p.program.name}</button>
                            <!-- (a pill only for what needs attention - its place is kept, so the name keeps its width) -->
                            <span class="lgc-card-state">{#if st.kind !== 'ok'}<span class={'lgc-pill ' + st.kind} data-testid="program-state">{st.label}</span>{/if}</span>
                        </div>
                        <div class="lgc-card-line">
                            <span class="lgc-cut lgc-muted" title={cardLine(p)} data-testid="program-card-line"
                                >{triggers.length > 0 ? triggers.join(', ') : t('no trigger')}{#if next}{' · ' + t('next run') + ' '}<span data-testid="program-next">{next}</span>{/if}</span>
                            {#if programMarks(p).length > 0}<Marks marks={programMarks(p)} />{/if}
                        </div>
                    {/snippet}
                    {#snippet cell(p, column)}
                        {#if column.key === 'state'}
                            {@const st = programState(p)}
                            {#if st.kind !== 'ok'}<span class={'lgc-pill ' + st.kind} data-testid="program-state">{st.label}</span>{/if}
                        {:else if column.key === 'name'}
                            <button class="lgc-linklike lgc-cut" title={nameTitle(p.program.name, p.program.note)} onclick={() => (open = p.program.key)} data-testid="program-open">{p.program.name}</button>
                        {:else if column.key === 'note'}
                            <span class="lgc-cut lgc-muted" title={p.program.note ?? ''}>{p.program.note || '–'}</span>
                        {:else if column.key === 'marks'}
                            <Marks marks={programMarks(p)} />
                        {:else if column.key === 'triggers'}
                            {@const triggers = triggerSummary(p, ctx)}
                            {#if triggers.length === 0}
                                <span class="lgc-cut lgc-muted" title={t('Only "check only" lines: it never runs by itself.')}>{t('no trigger')}</span>
                            {:else}
                                <span class="lgc-cut" title={triggers.join(', ')}>{triggers.join(', ')}</span>
                            {/if}
                        {:else if column.key === 'last'}
                            {@const last = lastRun(p)}
                            <span class="lgc-cut" class:lgc-muted={!last} title={last}>{last || '–'}</span>
                        {:else if column.key === 'next'}
                            <span class="lgc-cut" class:lgc-muted={!p.state.next_time} data-testid="program-next">{nextTime(p) || '–'}</span>
                        {:else}
                            {@render toggle(p)}
                        {/if}
                    {/snippet}
                </DataTable>
            </div>
        {/if}
    </section>
{/if}
