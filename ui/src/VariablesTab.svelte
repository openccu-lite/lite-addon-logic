<script lang="ts">
    // The system variables: the alarm messages on top, then every variable with its value, which
    // can be set here; create, change, remove.
    import {DataTable} from 'occulite-ui';
    import {MediaQuery} from 'svelte/reactivity';
    import {i18n, t} from 'occulite-ui/i18n';
    import type {DataTableColumn} from 'occulite-ui/table';

    import ConfirmDialog from './ConfirmDialog.svelte';
    import HelperDialog from './HelperDialog.svelte';
    import HelpLink from './HelpLink.svelte';
    import Marks from './Marks.svelte';
    import VariableDialog from './VariableDialog.svelte';
    import VersionsDialog from './VersionsDialog.svelte';
    import {VARIABLE_TYPES, emptyTable, stamp, valueSortKey, variableTypeId, type TableState} from './tables.js';
    import {computedText, context, dateTime, isSunValue, nameTitle, parseValue, unknownText, valueText, variableMarks, variableName, type Overview, type Value, type VariableDef, type VariableView} from './model.js';

    let {
        overview,
        table = $bindable(emptyTable()),
        onvalue,
        onacknowledge,
        onacknowledgeall,
        onsave,
        ondelete,
        ondeletehelper,
        onrefresh,
        onsettings,
        open = $bindable(''),
    }: {
        overview: Overview;
        /** The key of the variable whose dialog is open ('' for none): the address keeps it, `#/variables/<key>`. */
        open?: string;
        /** The list's sorting, search and column filters: the address keeps them (task 64). */
        table?: TableState;
        onvalue: (key: string, value: Value) => Promise<boolean>;
        onacknowledge: (key: string) => void;
        onacknowledgeall: () => void;
        onsave: (key: string, body: {variable: VariableDef; renames: Record<string, string>; value?: Value}) => Promise<string>;
        ondelete: (key: string) => void;
        /** Removes the device helper a variable belongs to, with all its variables. */
        ondeletehelper: (key: string) => void;
        /** A version was brought back: the page's data is asked again. */
        onrefresh: () => void;
        /** To the settings, where the location is set. */
        onsettings: () => void;
    } = $props();

    let internal = $state(false);
    // under a finger the controls are taller: a card has room for two rows of them
    const coarse = new MediaQuery('pointer: coarse');
    // the dialog of the variable the address names (a key that is not there opens none)
    const editing = $derived(open ? (overview.variables.find((v) => v.def.key === open) ?? null) : null);
    let creating = $state(false);
    let removing = $state<VariableView | null>(null);
    let versionsOf = $state<VariableView | null>(null);
    let addingHelper = $state(false);
    // the variables of the helper the variable to remove belongs to
    const helperOf = (v: VariableView | null) => (v?.def.helper ? overview.variables.filter((o) => o.def.helper?.kind === v.def.helper?.kind && o.def.helper?.channel === v.def.helper?.channel) : []);
    // the value being typed, per variable, and what is wrong with it
    let drafts = $state<Record<string, string>>({});
    let errors = $state<Record<string, string>>({});

    const rows = $derived(overview.variables.filter((v) => internal || !v.def.internal));
    const ctx = $derived(context(overview));
    // the channel a variable is shown at (task 65): its own, else its device helper's
    const boundChannel = (v: VariableView) => v.def.channel || v.def.helper?.channel || '';
    const channelText = (v: VariableView) => {
        const ch = boundChannel(v);
        return ch ? (ctx.names[ch] ?? ch) : '';
    };
    const programName = (key: string) => overview.programs.find((p) => p.program.key === key)?.program.name ?? key;
    const usersOf = (v: VariableView) => v.users.map(programName).join(', ');
    const shownValue = (v: VariableView) => (v.unknown ? '' : valueText(v.def, v.value));
    const written = (v: VariableView) => (stamp(v.time) === undefined ? '' : dateTime(v.time, i18n.language));
    // The columns are homematic-manager's kind (the kit's DataTable): each has its width, so
    // nothing moves when the list is sorted or filtered or a value is typed; what a cell shows is
    // drawn below, what it sorts and filters by is said here.
    // A narrow window leaves columns out instead of scrolling sideways (task 100): the higher a
    // column's `priority`, the sooner it goes - the description first, then the time of the last
    // write, the channel, the marks, the number of programs and the type. Name, value and the
    // buttons stay; under 40 rem a row is a card (below).
    const columns = $derived<DataTableColumn<VariableView>[]>([
        {key: 'name', label: t('Name'), width: 260, minWidth: 130, value: (v) => variableName(v.def)},
        {key: 'note', label: t('Description'), width: 200, minWidth: 90, priority: 6, value: (v) => v.def.note ?? '', emptyLast: true},
        {
            key: 'type', label: t('Type'), width: 116, fixed: true, priority: 1,
            value: (v) => t('type.' + variableTypeId(v)), filterValue: variableTypeId,
            filterOptions: VARIABLE_TYPES.map((id) => ({value: id, label: t('type.' + id)})),
        },
        {key: 'marks', label: t('Marks'), width: 164, fixed: true, priority: 3, value: (v) => variableMarks(v, ctx).map((m) => m.label).join(', '), emptyLast: true},
        {key: 'channel', label: t('Channel'), width: 180, minWidth: 80, priority: 4, value: channelText, emptyLast: true},
        {key: 'users', label: t('Programs'), width: 84, fixed: true, priority: 2, align: 'right', value: (v) => v.users.length},
        {key: 'value', label: t('Value'), width: 236, fixed: true, align: 'right', value: shownValue, sortValue: (v) => valueSortKey(v, shownValue(v)), emptyLast: true},
        {key: 'time', label: t('Last written'), width: 150, fixed: true, priority: 5, value: written, sortValue: (v) => stamp(v.time), emptyLast: true},
        {key: 'actions', label: '', width: 180, fixed: true, align: 'right', sortable: false, filterable: false},
    ]);
    // the column filters are behind the toolbar's button; a filter the address names opens them
    let filtersOpen = $state(Object.keys(table.columnFilters).length > 0);
    // what a card's second line says: the type, then the channel or the description, the programs
    const cardLine = (v: VariableView) =>
        [t('type.' + variableTypeId(v)), channelText(v) || v.def.note || '', v.users.length > 0 ? t('{n} programs', {n: v.users.length}, v.users.length) : ''].filter(Boolean).join(' · ');
    const shownText = (shown: number, total: number) => t('{shown} of {n} variables', {shown, n: total}, total);
    const hidden = $derived(overview.variables.filter((v) => v.def.internal).length);
    // the variable whose typed value was refused last
    let failedKey = $state('');
    const failed = $derived(errors[failedKey] === undefined ? undefined : overview.variables.find((v) => v.def.key === failedKey));

    async function set(v: VariableView, input: string | boolean) {
        const parsed = parseValue(v.def, input);
        if (parsed.error) {
            errors[v.def.key] = parsed.error;
            failedKey = v.def.key;
            return;
        }
        delete errors[v.def.key];
        if (await onvalue(v.def.key, parsed.value)) delete drafts[v.def.key];
    }
</script>

{#if overview.alarms.length > 0}
    <section class="lgc-section lgc-section-wide" data-testid="alarm-messages">
        <div class="lgc-section-head">
            <h2>{t('Alarm messages')} <span class="lgc-count">{overview.alarms.length}</span></h2>
            <HelpLink topic="alarms" />
            <span class="lgc-spacer"></span>
            <button class="hmm-button" onclick={onacknowledgeall} data-testid="acknowledge-all">{t('Acknowledge all')}</button>
        </div>
        <div class="lgc-tablewrap">
            <table class="lgc-grid lgc-cardgrid lgc-fixed lgc-alarms">
                <thead>
                    <tr><th class="lgc-w-name">{t('Name')}</th><th>{t('Description')}</th><th class="lgc-w-stamp">{t('First')}</th><th class="lgc-w-stamp">{t('Last')}</th><th class="lgc-num lgc-w-num">{t('Count')}</th><th class="lgc-col-actions lgc-w-button"></th></tr>
                </thead>
                <tbody>
                    {#each overview.alarms as a (a.def.key)}
                        <tr data-testid="alarm-{a.def.key}">
                            <td data-label={t('Name')}><span class="lgc-cut" title={a.def.name}>{a.def.name}</span></td>
                            <td data-label={t('Description')}><span class="lgc-cut lgc-muted" title={a.def.note ?? ''}>{a.def.note || '–'}</span></td>
                            <td data-label={t('First')}><span class="lgc-cut">{dateTime(a.alarm?.first, i18n.language)}</span></td>
                            <td data-label={t('Last')}><span class="lgc-cut">{dateTime(a.time, i18n.language)}</span></td>
                            <td data-label={t('Count')} class="lgc-num"><span class="lgc-cut">{a.alarm?.count ?? 0}</span></td>
                            <td class="lgc-cell-actions lgc-col-actions"><button class="hmm-button" onclick={() => onacknowledge(a.def.key)} data-testid="acknowledge">{t('Acknowledge')}</button></td>
                        </tr>
                    {/each}
                </tbody>
            </table>
        </div>
    </section>
{/if}

{#snippet valueControl(v: VariableView)}
    <div class="lgc-value-cell">
        {#if v.unknown}
            <span class="lgc-cut lgc-muted" title={unknownText(v, overview.settings)} data-testid="value">–</span>
        {:else if v.system || v.def.computed || (v.def.helper && v.def.helper.role !== 'total')}
            <span class="lgc-cut" title={v.def.computed ? computedText(v.def.computed, ctx) + ': ' + valueText(v.def, v.value) : valueText(v.def, v.value)} data-testid="value">{valueText(v.def, v.value)}</span>
        {:else if v.def.type === 'bool' || v.def.type === 'alarm'}
            <select class="hmm-select lgc-value-select" value={String(v.value === true)} onchange={(e) => set(v, e.currentTarget.value)} data-testid="value">
                <option value="false">{valueText(v.def, false)}</option>
                <option value="true">{valueText(v.def, true)}</option>
            </select>
        {:else if v.def.type === 'list'}
            <select class="hmm-select lgc-value-select" value={String(v.value ?? '')} onchange={(e) => set(v, e.currentTarget.value)} data-testid="value">
                {#each v.def.entries ?? [] as entry (entry)}<option value={entry}>{entry}</option>{/each}
            </select>
        {:else}
            <form class="lgc-value-form" onsubmit={(e) => { e.preventDefault(); set(v, drafts[v.def.key] ?? String(v.value ?? '')); }}>
                <input class="hmm-input" class:lgc-num-input={v.def.type === 'number'} class:lgc-invalid={errors[v.def.key] !== undefined} type="text" inputmode={v.def.type === 'number' ? 'decimal' : 'text'} value={drafts[v.def.key] ?? String(v.value ?? '')}
                    oninput={(e) => (drafts[v.def.key] = e.currentTarget.value)} aria-label={t('Value')} aria-invalid={errors[v.def.key] !== undefined} title={errors[v.def.key] ?? String(v.value ?? '')} data-testid="value" />
                <span class="lgc-unit lgc-muted" title={v.def.unit ?? ''}>{v.def.unit ?? ''}</span>
                <button class="hmm-button" type="submit" disabled={drafts[v.def.key] === undefined} data-testid="value-set">{t('Set')}</button>
            </form>
        {/if}
    </div>
{/snippet}

<section class="lgc-section lgc-section-wide lgc-tablepage">
    <!-- what is wrong with a typed value: one line that is always there, so no row grows -->
    <p class="lgc-error-inline lgc-small lgc-table-message" role="status" data-testid="value-error">{failed ? variableName(failed.def) + ': ' + errors[failed.def.key] : ''}</p>
    <div class="lgc-tablebox lgc-variables">
        <DataTable {rows} {columns} overscan={rows.length} getId={(v) => v.def.key} bind:sort={table.sort} bind:filter={table.filter} bind:columnFilters={table.columnFilters}
            caption={t('System variables')} searchBox searchLabel={t('Search…')} countText={t('{n} variables', {n: rows.length}, rows.length)} showingText={shownText}
            emptyText={t('No variable matches the search.')} noMatchText={t('No variable matches the search.')} toolbarLabel={t('System variables')}
            rowTestId={(v) => 'variable-' + v.def.key} testId="variable-list" filterToggle bind:filtersOpen cardHeight={coarse.current ? 80 : 60}
            onrowclick={(v) => { if (!v.system) open = v.def.key; }}>
            {#snippet toolbar()}
                <HelpLink topic="variable-page" />
                <button class="hmm-button lgc-primary" onclick={() => (creating = true)} data-testid="variable-new">{t('New variable')}</button>
                <button class="hmm-button" onclick={() => (addingHelper = true)} data-testid="helper-new">{t('Add a device helper')}</button>
                {#if hidden > 0}
                    <label class="lgc-check lgc-small lgc-table-option"><input type="checkbox" bind:checked={internal} data-testid="show-internal-variables" /> <span>{t('show the {n} internal variables', {n: hidden}, hidden)}</span></label>
                {/if}
            {/snippet}
            {#snippet status()}
                <HelpLink topic="lists" />
            {/snippet}
            {#snippet card(v)}
                {@const rest = cardLine(v).slice(t('type.' + variableTypeId(v)).length)}
                <!-- a phone: the name and the value, then what the left-out columns say and the buttons -->
                <div class="lgc-card-line">
                    <span class="lgc-cut lgc-card-name" title={nameTitle(variableName(v.def), v.def.note)}>{variableName(v.def)}</span>
                    <span class="lgc-card-value">{@render valueControl(v)}</span>
                </div>
                <div class="lgc-card-line">
                    <span class="lgc-cut lgc-muted" title={cardLine(v)} data-testid="variable-card-line"
                        ><span data-testid="variable-type">{t('type.' + variableTypeId(v))}</span>{rest}</span>
                    {#if !v.system}
                        <span class="lgc-cell-buttons">
                            <button class="hmm-button" onclick={() => (open = v.def.key)} data-testid="variable-edit">{t('Edit')}</button>
                            <button class="hmm-button" onclick={() => (removing = v)} disabled={v.users.length > 0} title={v.users.length > 0 ? t('Used by: {programs}', {programs: usersOf(v)}) : ''} data-testid="variable-delete">{t('Delete')}</button>
                        </span>
                    {/if}
                </div>
            {/snippet}
            {#snippet cell(v, column)}
                {#if column.key === 'name'}
                    <span class="lgc-cut" title={nameTitle(variableName(v.def), v.def.note)}>{variableName(v.def)}</span>
                {:else if column.key === 'note'}
                    <span class="lgc-cut lgc-muted" title={v.def.note ?? ''}>{v.def.note || '–'}</span>
                {:else if column.key === 'channel'}
                    {@const ch = boundChannel(v)}
                    <span class="lgc-cut" class:lgc-muted={!ch || !v.def.channel} title={ch ? channelText(v) + ' · ' + ch : ''} data-testid="variable-channel">{channelText(v) || '–'}</span>
                {:else if column.key === 'type'}
                    <span class="lgc-pill lgc-pill-type" data-testid="variable-type">{t('type.' + variableTypeId(v))}</span>
                {:else if column.key === 'marks'}
                    <Marks marks={variableMarks(v, ctx)} />
                {:else if column.key === 'users'}
                    <span class="lgc-cut" class:lgc-muted={v.users.length === 0} title={usersOf(v)} data-testid="variable-users">{v.users.length}</span>
                {:else if column.key === 'value'}
                    {@render valueControl(v)}
                {:else if column.key === 'time'}
                    <span class="lgc-cut">{dateTime(v.time, i18n.language)}</span>
                {:else if !v.system}
                    <span class="lgc-cell-buttons">
                        <button class="hmm-button" onclick={() => (open = v.def.key)} data-testid="variable-edit">{t('Edit')}</button>
                        <button class="hmm-button" onclick={() => (removing = v)} disabled={v.users.length > 0} title={v.users.length > 0 ? t('Used by: {programs}', {programs: usersOf(v)}) : ''} data-testid="variable-delete">{t('Delete')}</button>
                    </span>
                {/if}
            {/snippet}
        </DataTable>
    </div>
    {#if !overview.settings.location && rows.some((v) => v.unknown && isSunValue(v.def.key))}
        <p class="lgc-muted lgc-row lgc-table-hint" data-testid="sun-hint">
            <span>{t('Sun azimuth and sun elevation have no value: no location is set.')}</span>
            <button class="hmm-button" onclick={onsettings} data-testid="sun-hint-settings">{t('Set the location')}</button>
            <HelpLink topic="system-values" />
        </p>
    {/if}
</section>

{#if creating || editing}
    <VariableDialog
        view={editing}
        variables={overview.variables}
        onclose={() => { creating = false; open = ''; }}
        onversions={() => { versionsOf = editing; open = ''; }}
        onsave={async (body) => {
            const error = await onsave(editing?.def.key ?? '', body);
            if (!error) { creating = false; open = ''; }
            return error;
        }}
    />
{/if}
{#if versionsOf}<VersionsDialog kind="variables" key={versionsOf.def.key} name={variableName(versionsOf.def)} onclose={() => (versionsOf = null)} onrestored={onrefresh} />{/if}
<ConfirmDialog
    open={removing !== null}
    title={removing?.def.helper ? t('Delete the device helper?') : t('Delete the variable?')}
    message={removing?.def.helper
        ? t('The device helper is removed with its variables and their values: {names}.', {names: helperOf(removing).map((o) => variableName(o.def)).join(', ')})
        : t('"{name}" and its value are removed.', {name: removing ? variableName(removing.def) : ''})}
    confirmLabel={t('Delete')}
    danger
    testId="confirm-delete"
    onconfirm={() => { if (removing) (removing.def.helper ? ondeletehelper : ondelete)(removing.def.key); removing = null; }}
    onclose={() => (removing = null)}
/>
{#if addingHelper}<HelperDialog onclose={() => (addingHelper = false)} oncreated={() => { addingHelper = false; onrefresh(); }} />{/if}
