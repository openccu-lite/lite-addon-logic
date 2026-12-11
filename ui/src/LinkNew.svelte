<script lang="ts">
    // A new direct link on one screen: the sender, one or more receivers that fit it (the same
    // interface, link roles that meet, not linked yet), what should happen (the receiver's profiles
    // from the device-configuration engine), a name, Apply - and per receiver what became of it.
    // The central unit's virtual keys are senders in the expert view only. A virtual channel is
    // offered with its letter: A for the normal case, B and C for limits and precedence (see the
    // output). Both pickers are tables (name, address, device type, channel type; each column
    // filtered and sorted) and collapse to a list under the search on a phone.
    import {DataTable} from 'occulite-ui';
    import {i18n, t} from 'occulite-ui/i18n';
    import type {DataTableColumn, SortState} from 'occulite-ui/table';
    import {MediaQuery} from 'svelte/reactivity';

    import HelpLink from './HelpLink.svelte';
    import LinkResults from './LinkResults.svelte';
    import {ApiError, get, post} from './api.js';
    import {createPlan, newLinkItem, parseNewLink, proposedName, type Edit, type PlanResult} from './link-edit.js';
    import {endName, letterText, type LinkDetail, type LinkEnd} from './links.js';
    import {userPrefs} from './prefs.svelte.js';

    interface Candidate extends LinkEnd {
        interface: string;
        profiles?: boolean;
    }

    let {
        item,
        canChange = false,
        onback,
        onitem,
        onopen,
    }: {
        /** The route's item: `new?sender=…&receiver=…&profile=…`. */
        item: string;
        canChange?: boolean;
        onback: () => void;
        /** The route follows the choice (a reload keeps it). */
        onitem: (item: string) => void;
        /** Opens a link that was made. */
        onopen: (item: string) => void;
    } = $props();

    const lang = $derived(i18n.language === 'de' ? 'de' : 'en');
    const expert = $derived(userPrefs.expert);
    const asked = $derived(parseNewLink(item));
    const message = (e: unknown) => (e instanceof ApiError || e instanceof Error ? e.message : String(e));

    let senders = $state<Candidate[] | null>(null);
    let error = $state('');
    let filter = $state('');
    $effect(() => {
        get<{senders: Candidate[]}>(`api/v1/links/senders?lang=${lang}`).then(
            (r) => (senders = r.senders),
            (e) => (error = message(e)),
        );
    });
    const senderKey = (c: Pick<Candidate, 'interface' | 'address'>) => `${c.interface}/${c.address}`;
    // the central unit's virtual keys are the expert view's
    const offeredSenders = $derived((senders ?? []).filter((c) => !c.central || expert || senderKey(c) === `${asked.iface}/${asked.sender}`));
    const shownSenders = $derived.by(() => {
        const words = filter.toLowerCase().split(/\s+/).filter(Boolean);
        return offeredSenders.filter((c) => {
            const h = [c.name, c.device_name, c.address, c.type, c.device_type, ...(c.rooms ?? [])].filter(Boolean).join('\n').toLowerCase();
            return words.every((w) => h.includes(w));
        });
    });

    // a table on a wide screen, a list under the search on a phone
    const phone = new MediaQuery('(max-width: 40rem)');
    const roomsOf = (c: Candidate) => (c.rooms ?? []).join(', ');
    // the name filters by the device's name and the rooms too
    const nameColumn = {key: 'name', label: t('Name'), width: 300, minWidth: 160, value: (c: Candidate) => endName(c), filterValue: (c: Candidate) => [endName(c), c.device_name, roomsOf(c)].filter(Boolean).join(' ')};
    const endColumns: DataTableColumn<Candidate>[] = [
        {key: 'address', label: t('Address'), width: 170, minWidth: 120, mono: true, value: (c) => c.address},
        {key: 'device_type', label: t('Device type'), width: 150, minWidth: 100, value: (c) => c.device_type ?? '', emptyLast: true},
        {key: 'type', label: t('Channel type'), width: 210, minWidth: 120, value: (c) => c.type},
    ];
    const senderColumns = $derived<DataTableColumn<Candidate>[]>([nameColumn, ...endColumns]);
    let senderSort = $state<SortState | undefined>(undefined);
    let senderFilters = $state<Record<string, string>>({});
    const tableHeight = (n: number) => Math.min(12, Math.max(n, 3)) * 34 + 72;
    const sender = $derived((senders ?? []).find((c) => c.interface === asked.iface && c.address === asked.sender));

    // the receivers that fit the sender
    let candidates = $state<Candidate[] | null>(null);
    $effect(() => {
        const s = asked.iface && asked.sender ? `${asked.iface}/${asked.sender}` : '';
        candidates = null;
        if (!s) return;
        get<{candidates: Candidate[]}>(`api/v1/links/candidates?sender=${encodeURIComponent(s)}&lang=${lang}`).then(
            (r) => (candidates = r.candidates),
            (e) => (error = message(e)),
        );
    });
    const chosen = $derived(asked.receivers.map((a) => (candidates ?? []).find((c) => c.address === a)).filter((c): c is Candidate => !!c));
    const first = $derived(chosen[0]);
    const receiverColumns = $derived<DataTableColumn<Candidate>[]>([
        {key: 'pick', label: '', width: 40, fixed: true, sortable: false, filterable: false},
        nameColumn,
        ...endColumns,
    ]);
    let receiverSort = $state<SortState | undefined>(undefined);
    let receiverFilters = $state<Record<string, string>>({});
    // a virtual channel's group first (A, then B and C), each output together
    const offered = $derived.by(() => {
        const list = [...(candidates ?? [])];
        const key = (c: Candidate) => `${c.output ?? c.address}|${c.letter ?? ''}`;
        return list.sort((a, b) => (a.output && b.output && a.output === b.output ? key(a).localeCompare(key(b)) : 0));
    });

    function pick(c: Candidate) {
        onitem(newLinkItem({iface: c.interface, sender: c.address, receivers: [], ...(asked.profile !== undefined ? {profile: asked.profile} : {})}));
    }
    function choose(c: Candidate, on: boolean) {
        const receivers = on ? [...asked.receivers.filter((r) => r !== c.address), c.address] : asked.receivers.filter((r) => r !== c.address);
        onitem(newLinkItem({...asked, receivers}));
    }
    /** Another receiver can join only one of the first one's type: the profile's values are the same. */
    const fits = (c: Candidate) => !first || first.address === c.address || (c.type === first.type && c.device_type === first.device_type);

    // the first receiver's draft: the profiles and their values for this pair
    let draft = $state<LinkDetail | null>(null);
    $effect(() => {
        const r = first?.address;
        draft = null;
        if (!r || !asked.iface || !asked.sender) return;
        const p = new URLSearchParams({iface: asked.iface, sender: asked.sender, receiver: r, lang});
        get<LinkDetail>('api/v1/links/draft?' + p.toString()).then(
            (d) => (draft = d),
            (e) => (error = message(e)),
        );
    });

    let edit = $state<Edit>({receiver: {}, sender: {}});
    let name = $state('');
    let description = $state('');
    let busy = $state(false);
    let result = $state<PlanResult | null>(null);
    let failure = $state('');
    const proposed = $derived(sender && first ? proposedName(sender, first) : '');

    async function apply() {
        if (!sender || chosen.length === 0 || !draft) return;
        busy = true;
        failure = '';
        result = null;
        try {
            const receivers = chosen.map((c) => ({address: c.address, name: name.trim() || proposedName(sender, c), description}));
            result = await post<PlanResult>('api/v1/links/apply', createPlan(asked.iface, draft.links_revision, asked.sender, receivers, edit));
        } catch (e) {
            failure = e instanceof ApiError && e.status === 409 ? t('The links changed meanwhile: check the choice and apply once more.') : message(e);
        }
        busy = false;
    }
    const names = $derived(Object.fromEntries(chosen.map((c) => [c.address, endName(c)])));
</script>

<section class="lgc-section lgc-section-wide" data-testid="link-new">
    <div class="lgc-section-head">
        <button class="hmm-button" onclick={onback} data-testid="link-back">← {t('Direct links')}</button>
        <h2>{t('New direct link')}</h2>
        <HelpLink topic="links-editor" />
    </div>
    {#if !canChange}
        <p class="lgc-notice" data-testid="link-readonly">{t('Changing direct links needs a session at the level "configure" or above.')}</p>
    {:else if result && result.status !== 'failed'}
        <LinkResults {result} {names} />
        <div class="lgc-actions">
            {#if chosen.length === 1}
                <button class="hmm-button lgc-primary" onclick={() => onopen(`${asked.iface}/${asked.sender}/${chosen[0]!.address}`)} data-testid="link-new-open">{t('Show the link')}</button>
            {/if}
            <button class="hmm-button" onclick={onback} data-testid="link-new-done">{t('To the list')}</button>
        </div>
    {:else}
        {#if error}<p class="lgc-error" role="alert" data-testid="link-new-error">{error}</p>{/if}
        <div class="lgc-link-new">
            <h3>1. {t('Sender')}</h3>
            {#if sender}
                <p class="lgc-row" data-testid="link-new-sender">
                    <strong>{endName(sender)}</strong>
                    {#if expert}<span class="lgc-muted lgc-small lgc-mono">{sender.address} · {sender.device_type ?? ''} · {sender.type}</span>{/if}
                    <button class="lgc-linklike" onclick={() => onitem('new')} disabled={busy} data-testid="link-new-sender-change">{t('another sender')}</button>
                </p>
            {:else}
                <input class="hmm-input lgc-search" type="search" placeholder={t('Search device, room, type…')} aria-label={t('Search device, room, type…')} bind:value={filter} data-testid="link-new-sender-search" />
                {#if !senders}
                    <p class="lgc-muted">{t('Loading…')}</p>
                {:else if !phone.current}
                    <div class="lgc-picktable" style:height="{tableHeight(offeredSenders.length)}px" data-testid="link-new-senders">
                        <DataTable rows={offeredSenders} columns={senderColumns} overscan={offeredSenders.length} getId={senderKey} {filter} bind:sort={senderSort} bind:columnFilters={senderFilters}
                            caption={t('Sender')} countText={t('{n} channels', {n: offeredSenders.length}, offeredSenders.length)} showingText={(shown, n) => t('{shown} of {n} channels', {shown, n}, n)}
                            emptyText={t('Nothing matches.')} noMatchText={t('Nothing matches.')} locale={i18n.language} testId="link-new-sender-table">
                            {#snippet cell(c, column)}
                                {#if column.key === 'name'}
                                    <span class="lgc-pick-name">
                                        <button class="lgc-linklike lgc-cut" onclick={() => pick(c)} title={[endName(c), roomsOf(c)].filter(Boolean).join(' - ')} data-testid="link-new-sender-option" data-address={senderKey(c)}>{endName(c)}</button>
                                        {#if c.central}<span class="lgc-pill lgc-pill-expert">{t('central')}</span>{/if}
                                    </span>
                                {:else}
                                    <span class="lgc-cut" class:lgc-mono={column.key === 'address'} title={String(column.value?.(c) ?? '')}>{column.value?.(c) ?? ''}</span>
                                {/if}
                            {/snippet}
                        </DataTable>
                    </div>
                {:else}
                    <ul class="lgc-pick-list" data-testid="link-new-senders">
                        {#each shownSenders as c (senderKey(c))}
                            <li>
                                <button class="lgc-linklike lgc-cut" onclick={() => pick(c)} title={c.address} data-testid="link-new-sender-option" data-address={senderKey(c)}>
                                    {endName(c)}
                                </button>
                                <span class="lgc-muted lgc-small lgc-cut">{(c.rooms ?? []).join(', ')}{expert ? ` · ${c.address} · ${c.type}` : ''}</span>
                                {#if c.central}<span class="lgc-pill lgc-pill-expert">{t('central')}</span>{/if}
                            </li>
                        {/each}
                        {#if shownSenders.length === 0}<li class="lgc-muted">{t('Nothing matches.')}</li>{/if}
                    </ul>
                {/if}
            {/if}

            {#if sender}
                <h3>2. {t('Receivers')}</h3>
                {#if !candidates}
                    <p class="lgc-muted">{t('Loading…')}</p>
                {:else if candidates.length === 0}
                    <p class="lgc-muted" data-testid="link-new-no-receivers">{t('No channel fits this sender that is not linked with it yet.')}</p>
                {:else if !phone.current}
                    <div class="lgc-picktable" style:height="{tableHeight(offered.length)}px" data-testid="link-new-receivers">
                        <DataTable rows={offered} columns={receiverColumns} overscan={offered.length} getId={(c) => c.address} bind:sort={receiverSort} bind:columnFilters={receiverFilters}
                            caption={t('Receivers')} countText={t('{n} channels', {n: offered.length}, offered.length)} showingText={(shown, n) => t('{shown} of {n} channels', {shown, n}, n)}
                            emptyText={t('Nothing matches.')} noMatchText={t('Nothing matches.')} locale={i18n.language} rowClass={(c) => (asked.receivers.includes(c.address) ? 'lgc-picked' : undefined)}
                            testId="link-new-receiver-table">
                            {#snippet cell(c, column)}
                                {@const on = asked.receivers.includes(c.address)}
                                {#if column.key === 'pick'}
                                    <input type="checkbox" checked={on} disabled={busy || (!on && !fits(c))} onchange={(e) => choose(c, e.currentTarget.checked)} aria-label={endName(c)}
                                        title={fits(c) ? c.address : t('Of another type than the first receiver: make it a link of its own.')} data-testid="link-new-receiver" data-address={c.address} />
                                {:else if column.key === 'name'}
                                    <span class="lgc-pick-name" title={[endName(c), roomsOf(c)].filter(Boolean).join(' - ')}>
                                        <span class="lgc-cut">{endName(c)}</span>
                                        {#if c.letter && !c.single}<span class="lgc-pill" title={c.letter === 'A' ? t('normal') : t('for limits and precedence - see the output')}>{letterText(c, expert)}</span>{/if}
                                        {#if !c.profiles}<span class="lgc-pill lgc-pill-expert" title={t('No profile for this pair: its values are set in the expert view.')}>{t('Expert')}</span>{/if}
                                    </span>
                                {:else}
                                    <span class="lgc-cut" class:lgc-mono={column.key === 'address'} title={String(column.value?.(c) ?? '')}>{column.value?.(c) ?? ''}</span>
                                {/if}
                            {/snippet}
                        </DataTable>
                    </div>
                {:else}
                    <ul class="lgc-pick-list" data-testid="link-new-receivers">
                        {#each offered as c (c.address)}
                            {@const on = asked.receivers.includes(c.address)}
                            <li>
                                <label class="lgc-check" title={fits(c) ? c.address : t('Of another type than the first receiver: make it a link of its own.')}>
                                    <input type="checkbox" checked={on} disabled={busy || (!on && !fits(c))} onchange={(e) => choose(c, e.currentTarget.checked)} data-testid="link-new-receiver" data-address={c.address} />
                                    <span class="lgc-cut">{endName(c)}</span>
                                </label>
                                <span class="lgc-muted lgc-small lgc-cut">
                                    {#if c.letter && !c.single}{letterText(c, expert)} · {c.letter === 'A' ? t('normal') : t('for limits and precedence - see the output')}{/if}
                                    {(c.rooms ?? []).join(', ')}{expert ? ` · ${c.address} · ${c.type}` : ''}
                                </span>
                                {#if !c.profiles}<span class="lgc-pill lgc-pill-expert" title={t('No profile for this pair: its values are set in the expert view.')}>{t('Expert')}</span>{/if}
                            </li>
                        {/each}
                    </ul>
                {/if}
            {/if}

            {#if sender && first}
                <h3>3. {t('What should happen?')}</h3>
                {#if !draft}
                    <p class="lgc-muted">{t('Loading…')}</p>
                {:else}
                    {#await import('./LinkForm.svelte')}
                        <p class="lgc-muted">{t('Loading…')}</p>
                    {:then m}
                        {#key `${draft.sender_end.address}/${draft.receiver_end.address}`}
                            <m.default detail={draft} {expert} disabled={busy} profile={asked.profile} onedit={(e) => (edit = e)} />
                        {/key}
                    {/await}
                {/if}
                <div class="lgc-link-info">
                    <label class="lgc-field"><span>{t('Name')}</span><input class="hmm-input" bind:value={name} placeholder={chosen.length > 1 ? t('<sender> with <receiver>, for each') : proposed} maxlength="64" disabled={busy} data-testid="link-new-name" /></label>
                    <label class="lgc-field"><span>{t('Description')}</span><input class="hmm-input" bind:value={description} maxlength="128" disabled={busy} data-testid="link-new-description" /></label>
                </div>
                <div class="lgc-actions">
                    <button class="hmm-button lgc-primary" onclick={apply} disabled={busy || !draft || chosen.length === 0} data-testid="link-new-apply">
                        {chosen.length > 1 ? t('Apply ({n} links)', {n: chosen.length}) : t('Apply')}
                    </button>
                </div>
                <p class="lgc-settings-message" role="status" data-testid="link-new-message">
                    {#if failure}<span class="lgc-bad">{failure}</span>{:else if busy}{t('The links are made, one after the other…')}{:else}&nbsp;{/if}
                </p>
                {#if result}<LinkResults {result} {names} />{/if}
            {/if}
        </div>
    {/if}
</section>
