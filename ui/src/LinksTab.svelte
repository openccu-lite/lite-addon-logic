<script lang="ts">
    // The direct links: every link of the system as a table (task 106) - sender, receiver, what
    // happens, the virtual channel, the notes, the output - with a search, a filter per column and
    // sorting; grouped by sender, receiver or room on request (the groups fold). A row opens the link
    // in the editor (read-only for a session that may not change links), "Output" the view of a
    // virtual channel's output ("what drives this output?"), "New link" the editor on a new one,
    // "Changes" the journal. On a phone every link is a card. The list is the daemon's read model;
    // "Reload" reads the interfaces again. A device's own links and the central unit's virtual keys
    // are shown in the expert view (Settings).
    import {Badge, DataTable} from 'occulite-ui';
    import {i18n, t} from 'occulite-ui/i18n';
    import {CARD_BREAKPOINT, compareCells, matchesFilters, sortValue, tableCollator, type DataTableColumn, type SortState} from 'occulite-ui/table';

    import BridgesView from './BridgesView.svelte';
    import HelpLink from './HelpLink.svelte';
    import LinkSummary from 'homematic-device-config/svelte/LinkSummary';
    import LinkDetailView from './LinkDetail.svelte';
    import LinkNew from './LinkNew.svelte';
    import LinksJournal from './LinksJournal.svelte';
    import LinkNotes, {PENDING_WIDTH} from './LinkNotes.svelte';
    import OutputView from './OutputView.svelte';
    import {ApiError, get, post} from './api.js';
    import type {PlanResult, Snapshot} from './link-edit.js';
    import {GROUPINGS, endName, letterText, linkGroups, linkItem, linkLines, linkMarks, outputItem, type LinkLine, type LinkList, type LinkRow, type LinksQuery} from './links.js';
    import {removed} from './links-state.svelte.js';
    import {deviceKey, pendingStates, watchPending} from './pending-watch.svelte.js';
    import {userPrefs} from './prefs.svelte.js';

    let {
        query = $bindable(),
        item = $bindable(''),
        onprogram,
    }: {
        query: LinksQuery;
        /** `<iface>/<sender>/<receiver>` (a link) or `outputs/<iface>/<id>` (an output), '' for the list. */
        item?: string;
        /** Opens a program; absent where the session may not see the programs (configure, operate). */
        onprogram?: (key: string) => void;
    } = $props();

    let list = $state<LinkList | null>(null);
    let error = $state('');
    let busy = $state(false);

    const message = (e: unknown) => (e instanceof ApiError || e instanceof Error ? e.message : String(e));
    async function load() {
        try {
            list = await get<LinkList>(`api/v1/links?lang=${i18n.language === 'de' ? 'de' : 'en'}`);
            error = '';
        } catch (e) {
            error = message(e);
        }
    }
    async function reload() {
        busy = true;
        try {
            await post('api/v1/links/reload');
        } catch (e) {
            error = message(e);
        }
        await load();
        busy = false;
    }
    $effect(() => {
        void i18n.language;
        load();
    });

    const expert = $derived(userPrefs.expert);
    // the devices the list marks as waiting are asked live while it is shown (task 98)
    const pendingKeys = $derived(list && !item ? [...new Set(list.links.flatMap((r) => (r.pending_devices ?? []).map((d) => deviceKey(r.interface, d))))] : []);
    $effect(() => watchPending(pendingKeys));
    const canChange = $derived(list?.can_change ?? false);
    const groups = $derived(list ? linkGroups(list.links, query, i18n.language, expert) : []);

    // the table: flat, or a group's heading with its links below it (not on a phone: a card has no
    // sub-rows, so there the groups' links are listed one after the other)
    let tableWidth = $state(0);
    const grouped = $derived(query.group !== 'none' && (tableWidth === 0 || tableWidth >= CARD_BREAKPOINT));
    const lines = $derived(linkLines(groups, grouped));
    const shownCount = $derived(new Set(groups.flatMap((g) => g.rows.map(linkItem))).size);
    let sort = $state<SortState | undefined>(undefined);
    let columnFilters = $state<Record<string, string>>({});
    // every group open when the grouping (or what is in it) changes; folding one keeps it folded until then
    let expanded = $state<string[]>([]);
    const groupKey = $derived(grouped ? lines.map((l) => l.id).join('\n') : '');
    $effect(() => {
        expanded = groupKey ? groupKey.split('\n') : [];
    });
    const columns = $derived<DataTableColumn<LinkLine>[]>([
        {key: 'sender', label: t('Sender'), width: 220, minWidth: 120, value: (l) => (l.link ? endName(l.link.sender) : ''), filterValue: (l) => (l.link ? endText(l.link, 'sender') : '')},
        {key: 'receiver', label: t('Receiver'), width: 220, minWidth: 120, value: (l) => (l.link ? endName(l.link.receiver) : ''), filterValue: (l) => (l.link ? endText(l.link, 'receiver') : '')},
        {key: 'summary', label: t('What happens'), width: 300, minWidth: 140, priority: 3, value: (l) => l.link?.summary ?? ''},
        {key: 'letter', label: t('Ch.'), width: 90, minWidth: 48, priority: 4, emptyLast: true, value: (l) => (l.link ? letterText(l.link.receiver, expert) : '')},
        {key: 'notes', label: t('Notes'), width: 230, minWidth: 120, priority: 1, emptyLast: true, value: (l) => (l.link ? linkMarks(l.link, pendingStates).map((m) => m.label).join(', ') : '')},
        {key: 'output', label: '', width: 96, fixed: true, priority: 2, sortable: false, filterable: false},
    ]);
    // a group's links: the column filters and the sort apply inside it too
    function childLines(l: LinkLine): LinkLine[] {
        const kids = (l.links ?? []).filter((c) => matchesFilters(c, columns, '', columnFilters));
        const column = sort && columns.find((c) => c.key === sort!.key);
        if (!sort || !column) return kids;
        const collator = tableCollator(i18n.language);
        const factor = sort.direction === 'asc' ? 1 : -1;
        return [...kids].sort((a, b) => factor * compareCells(sortValue(a, column), sortValue(b, column), collator));
    }
    // grouped, the count is of the links the filters leave in their groups
    function groupedShowing() {
        const shown = new Set(lines.flatMap((l) => childLines(l).map((c) => linkItem(c.link!)))).size;
        return t('{shown} of {n} links', {shown, n: shownCount}, shownCount);
    }
    const endText = (r: LinkRow, side: 'sender' | 'receiver') => [endName(r[side]), r[side].device_name, ...(r[side].rooms ?? []), expert ? r[side].address : ''].filter(Boolean).join(' ');
    const letterTitle = (r: LinkRow) => t('Virtual channel {letter} of the output', {letter: r.receiver.letter ?? ''}) + ': ' + (r.receiver.letter === 'A' ? t('normal') : t('for limits and precedence - see the output'));
    function openPrograms(r: LinkRow) {
        const only = r.programs?.length === 1 ? r.programs[0] : undefined;
        if (only && onprogram) onprogram(only.key);
        else item = linkItem(r);
    }

    // a link removed: the list says so, with Undo while the page is open
    let undoing = $state(false);
    let undoText = $state('');
    function wasRemoved(s: Snapshot, title: string) {
        removed.snapshot = s;
        removed.title = title;
        undoText = '';
        item = '';
        load();
    }
    async function undo() {
        const s = removed.snapshot;
        if (!s) return;
        undoing = true;
        try {
            const res = await post<PlanResult>('api/v1/links/apply', s.undo);
            if (res.status === 'failed') {
                undoText = t('Undo failed: {error}', {error: res.steps.find((x) => x.status === 'failed')?.error ?? ''});
            } else {
                removed.snapshot = null;
                undoText = t('The link {title} is there again.', {title: removed.title});
            }
        } catch (e) {
            undoText = t('Undo failed: {error}', {error: message(e)});
        }
        undoing = false;
        await load();
    }
    const failed = $derived(list?.interfaces.filter((i) => i.error) ?? []);
    const groupLabel = (g: string) => (g === 'room' ? t('by room') : g === 'receiver' ? t('by receiver') : g === 'sender' ? t('by sender') : t('not grouped'));
    const deviceName = $derived.by(() => {
        if (!query.device || !list) return '';
        const addr = query.device.slice(query.device.indexOf('/') + 1);
        for (const r of list.links) for (const e of [r.sender, r.receiver]) if (e.device === addr && e.device_name) return e.device_name;
        return addr;
    });
</script>

{#if item === 'bridges' || item.startsWith('bridges/')}
    <BridgesView bind:item {canChange} />
{:else if item === 'journal'}
    <section class="lgc-section lgc-section-wide" data-testid="links-journal">
        <div class="lgc-section-head">
            <button class="hmm-button" onclick={() => (item = '')} data-testid="link-back">← {t('Direct links')}</button>
            <h2>{t('Changes to direct links')}</h2>
            <HelpLink topic="links-journal" />
        </div>
        <p class="lgc-muted">{t('Every change made to a direct link through Logic: who, when, and what it was before and after. Changes made elsewhere (in the CCU WebUI, in another program) are not in it; the devices keep the links themselves.')}</p>
        <LinksJournal />
    </section>
{:else if item === 'new' || item.startsWith('new?')}
    <LinkNew {item} {canChange} onback={() => { item = ''; load(); }} onitem={(i) => (item = i)} onopen={(i) => { item = i; load(); }} />
{:else if item.startsWith('outputs/')}
    {@const [path = '', query = ''] = item.split('?')}
    {@const [, iface = '', id = ''] = path.split('/')}
    <OutputView {iface} {id} tier={list?.tier ?? ''} rule={new URLSearchParams(query).get('rule') ?? ''} onback={() => (item = '')} onlink={(i) => (item = i)} {onprogram} />
{:else if item}
    {@const [iface = '', sender = '', receiver = ''] = item.split('/')}
    <LinkDetailView {iface} {sender} {receiver} {canChange} onback={() => { item = ''; load(); }} onoutput={(i, o) => (item = outputItem(i, o))} {onprogram} onremoved={wasRemoved} />
{:else}
    <section class="lgc-section lgc-section-wide lgc-tablepage" data-testid="links">
        <div class="lgc-section-head">
            <h2>{t('Direct links')}</h2>
            <HelpLink topic="links" />
            <span class="lgc-spacer"></span>
            {#if expert}<span class="lgc-pill lgc-pill-expert" title={t("The expert view shows a device's own links, the central unit's virtual keys, addresses and every value (Settings).")} data-testid="links-expert">{t('Expert view')}</span>{/if}
            <select class="hmm-select" aria-label={t('Group')} bind:value={query.group} data-testid="links-group">
                {#each GROUPINGS as g (g)}<option value={g}>{groupLabel(g)}</option>{/each}
            </select>
            <input class="hmm-input lgc-search" type="search" placeholder={t('Search device, room, profile…')} aria-label={t('Search device, room, profile…')} bind:value={query.q} data-testid="links-search" />
            <button class="hmm-button" onclick={reload} disabled={busy} title={t('Read the links from the devices\' interfaces again.')} data-testid="links-reload">{t('Reload')}</button>
            <button class="hmm-button" onclick={() => (item = 'journal')} title={t('Every change made to a direct link through Logic')} data-testid="links-journal-open">{t('Changes')}</button>
            <button class="hmm-button" onclick={() => (item = 'bridges')} title={t('A key on one interface switches and dims an actuator on another')} data-testid="links-bridges">{t('Bridges')}</button>
            {#if canChange}<button class="hmm-button lgc-primary" onclick={() => (item = 'new')} data-testid="links-new">{t('New link')}</button>{/if}
        </div>
        {#if removed.snapshot || undoText}
            <p class="lgc-notice lgc-row" role="status" data-testid="links-removed">
                {#if removed.snapshot}
                    <span>{t('The link {title} is deleted.', {title: removed.title})}</span>
                    <button class="hmm-button" onclick={undo} disabled={undoing} data-testid="links-undo">{t('Undo')}</button>
                    <button class="lgc-linklike" onclick={() => (removed.snapshot = null)} data-testid="links-undo-dismiss">{t('Close')}</button>
                {:else}
                    <span>{undoText}</span>
                    <button class="lgc-linklike" onclick={() => (undoText = '')}>{t('Close')}</button>
                {/if}
            </p>
        {/if}
        {#if query.device}
            <p class="lgc-row lgc-links-device" data-testid="links-device">
                <span>{t('Links of {device}', {device: deviceName})}</span>
                <button class="lgc-linklike" onclick={() => (query.device = '')} data-testid="links-device-clear">{t('show all')}</button>
            </p>
        {/if}
        {#if error}<p class="lgc-error" role="alert" data-testid="links-error">{error}</p>{/if}
        {#each failed as f (f.name)}
            <p class="lgc-error" role="alert" data-testid="links-iface-error">{t('{iface} could not be read: {error}', {iface: f.name, error: f.error ?? ''})}</p>
        {/each}
        {#if !list && !error}
            <p class="lgc-muted">{t('Loading…')}</p>
        {:else if list && list.links.length === 0}
            <div class="lgc-empty" data-testid="links-empty">
                <p>{t('There are no direct links yet.')}</p>
                <p class="lgc-muted">{t('A direct link connects two devices: a key and a light, a contact and a blind. It works without the system, directly between the devices.')}</p>
                {#if canChange}<button class="hmm-button lgc-primary" onclick={() => (item = 'new')} data-testid="links-empty-new">{t('New link')}</button>{/if}
            </div>
        {:else if list}
            <div class="lgc-tablebox lgc-links" bind:clientWidth={tableWidth} data-testid="links-list">
                <DataTable rows={lines} {columns} overscan={lines.length} getId={(l) => l.id} subRows={grouped ? childLines : undefined} bind:expanded bind:sort bind:columnFilters filterToggle
                    caption={t('Direct links')} countText={t('{n} links', {n: shownCount}, shownCount)} showingText={(shown, n) => (grouped ? groupedShowing() : t('{shown} of {n} links', {shown, n}, n))}
                    emptyText={t('Nothing matches.')} noMatchText={t('Nothing matches.')} locale={i18n.language} rowTestId={(l) => (l.group ? 'links-group-row' : undefined)} onrowclick={(l) => { if (l.link) item = linkItem(l.link); }} testId="links-table">
                    {#snippet cell(l, column)}
                        {#if l.group}
                            {#if column.key === (query.group === 'receiver' ? 'receiver' : 'sender')}
                                <strong class="lgc-cut" title={l.group.title} data-testid="links-group-title">{l.group.title}</strong>
                            {:else if column.key === 'summary'}
                                <span class="lgc-muted lgc-cut">{t('{n} links', {n: l.group.rows.length}, l.group.rows.length)}</span>
                            {:else if column.key === 'output' && l.group.output}
                                <button class="hmm-button lgc-small" onclick={() => (item = outputItem(l.group!.output!.iface, l.group!.output!.id))} title={t('What drives this output?')} data-testid="links-group-output">{t('Output')}</button>
                            {/if}
                        {:else if l.link}
                            {@const r = l.link}
                            {#if column.key === 'sender' || column.key === 'receiver'}
                                {@const e = column.key === 'sender' ? r.sender : r.receiver}
                                <span class="lgc-cut" title={endName(e) + (expert ? ` (${e.address})` : '')} data-testid={column.key === 'sender' ? 'link-open' : 'link-receiver-name'} data-link={column.key === 'sender' ? linkItem(r) : undefined}>{endName(e)}</span>
                            {:else if column.key === 'summary'}
                                <span class="lgc-link-summary lgc-cut" title={r.summary} data-testid="link-summary"><LinkSummary view={r} /></span>
                            {:else if column.key === 'letter'}
                                {@const letter = letterText(r.receiver, expert)}
                                {#if letter}<Badge kind="tag" label={letter} title={letterTitle(r)} testId="link-letter" />{/if}
                            {:else if column.key === 'notes'}
                                <LinkNotes row={r} onprograms={openPrograms} />
                            {:else if column.key === 'output' && r.receiver.output && !r.receiver.single}
                                <button class="hmm-button lgc-small" onclick={() => (item = outputItem(r.interface, r.receiver.output!))} title={t('What drives this output?')} data-testid="link-output">{t('Output')}</button>
                            {/if}
                        {/if}
                    {/snippet}
                    {#snippet card(l)}
                        {#if l.link}
                            {@const r = l.link}
                            {@const letter = letterText(r.receiver, expert)}
                            <span class="lgc-link-card">
                                <span class="lgc-link-card-line">
                                    <span class="lgc-cut" data-testid="link-open" data-link={linkItem(r)}><strong>{endName(r.sender)}</strong> → {endName(r.receiver)}</span>
                                    <LinkNotes row={r} onprograms={openPrograms} />
                                </span>
                                <span class="lgc-link-card-line lgc-muted">
                                    {#if letter}<Badge kind="tag" label={r.receiver.letter} title={letterTitle(r)} testId="link-letter" />{/if}
                                    <span class="lgc-cut" data-testid="link-summary">{r.summary}</span>
                                </span>
                            </span>
                        {/if}
                    {/snippet}
                </DataTable>
            </div>
            <details class="lgc-links-legend" data-testid="links-legend">
                <summary>{t('What the notes mean')}</summary>
                <dl>
                    <dt><Badge kind="tag" label="A" /> <Badge kind="tag" label="B" /> <Badge kind="tag" label="C" /></dt>
                    <dd>{t('The virtual channel of the output the link goes to: A for the normal case, B and C for limits and precedence. The output view says how they combine.')}</dd>
                    <dt><span class="lgc-linkbutton lgc-small">{t('also: {n} programs', {n: 1}, 1)}</span></dt>
                    <dd>{t('A Logic program switches the same channel; the link and the program may undo each other.')}</dd>
                    <dt><Badge kind="status" tone="attention" label={t('waiting for device')} width={PENDING_WIDTH} /> <Badge kind="status" tone="ok" label={t('transmitted')} width={PENDING_WIDTH} /></dt>
                    <dd>{t('The device has not taken its configuration yet; the tooltip says what to do. Then it says transmitted.')}</dd>
                    <dt><Badge kind="status" tone="info" label={t('Expert')} /></dt>
                    <dd>{t('The values match no profile: own setting (expert).')}</dd>
                    <dt><Badge kind="status" tone="error" label={t('not readable')} /></dt>
                    <dd>{t('The link could not be read from the device.')}</dd>
                    {#if expert}
                        <dt><Badge kind="tag" label={t('internal')} /> <Badge kind="tag" label={t('central')} /></dt>
                        <dd>{t("A link inside one device (its own keys to its output), and a virtual key of the central unit as the sender.")}</dd>
                    {/if}
                </dl>
            </details>
        {/if}
    </section>
{/if}
