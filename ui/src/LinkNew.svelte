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

    import ExpertToggle from './ExpertToggle.svelte';
    import HelpLink from './HelpLink.svelte';
    import LinkResults from './LinkResults.svelte';
    import PendingNotice from './PendingNotice.svelte';
    import {ApiError, del, get, post} from './api.js';
    import {createPlan, newLinkItem, parseNewLink, proposedName, type Edit, type Plan, type PlanResult, type Snapshot} from './link-edit.js';
    import {applyPairs, common, fitsChosen, madePairs, pairKey, pairStatus, pairText, pairsOf, pairsSummary, removePairs, undoRemoved, type PairResult} from './link-multi.js';
    import {endName, endsDevices, letterText, outputItem, ruleWord, type LinkDetail, type LinkEnd, type Output} from './links.js';
    import {userPrefs} from './prefs.svelte.js';

    interface Candidate extends LinkEnd {
        interface: string;
        profiles?: boolean;
        /** The LINK description identity: several on one side must share it. */
        identity?: string;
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
    const askedSenders = $derived(asked.senders ?? (asked.sender ? [asked.sender] : []));
    const offeredSenders = $derived((senders ?? []).filter((c) => !c.central || expert || (c.interface === asked.iface && askedSenders.includes(c.address))));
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
    const senderColumns = $derived<DataTableColumn<Candidate>[]>([{key: 'pick', label: '', width: 40, fixed: true, sortable: false, filterable: false}, nameColumn, ...endColumns]);
    let senderSort = $state<SortState | undefined>(undefined);
    let senderFilters = $state<Record<string, string>>({});
    const tableHeight = (n: number) => Math.min(12, Math.max(n, 3)) * 34 + 72;
    // the senders chosen (several of one LINK description identity, task 97); the first leads
    const chosenSenders = $derived(askedSenders.map((a) => (senders ?? []).find((c) => c.interface === asked.iface && c.address === a)).filter((c): c is Candidate => !!c));
    const sender = $derived(chosenSenders[0]);
    const fitsSender = (c: Candidate) => fitsChosen(chosenSenders, c);
    const senderOn = (c: Candidate) => c.interface === asked.iface && askedSenders.includes(c.address);
    // with one sender chosen the table folds away; "add senders" opens it again
    let sendersOpen = $state(false);

    // the receivers that fit every sender (and are linked with none of them)
    let candidates = $state<Candidate[] | null>(null);
    const sendersKey = $derived(asked.iface && askedSenders.length ? askedSenders.map((a) => `${asked.iface}/${a}`).join('|') : '');
    $effect(() => {
        const keys = sendersKey ? sendersKey.split('|') : [];
        candidates = null;
        if (!keys.length) return;
        Promise.all(keys.map((s) => get<{candidates: Candidate[]}>(`api/v1/links/candidates?sender=${encodeURIComponent(s)}&lang=${lang}`).then((r) => r.candidates))).then(
            (lists) => {
                if (keys.join('|') === sendersKey) candidates = common(lists);
            },
            (e) => (error = message(e)),
        );
    });
    const chosen = $derived(asked.receivers.map((a) => (candidates ?? []).find((c) => c.address === a)).filter((c): c is Candidate => !!c));

    // a link to B or C asks whether that channel's rule fits what the link is for (links-plan
    // §3.3): the rule in words, and the output view's rule editor one click away
    const limits = $derived(chosen.filter((c) => c.letter && c.letter !== 'A' && !c.single && c.output));
    let outputsRead = $state<Record<string, Output>>({});
    $effect(() => {
        for (const c of limits) {
            const key = `${c.interface}/${c.output}`;
            if (outputsRead[key]) continue;
            get<Output>(`api/v1/outputs/${encodeURIComponent(c.interface)}/${encodeURIComponent(c.output!)}?lang=${i18n.language === 'de' ? 'de' : 'en'}`).then(
                (o) => (outputsRead = {...outputsRead, [key]: o}),
                () => {},
            );
        }
    });
    const limitRule = (c: Candidate) => outputsRead[`${c.interface}/${c.output}`]?.channels.find((x) => x.address === c.address);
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

    // a click on a name chooses that sender alone; its box adds it to (or takes it from) the others
    function pick(c: Candidate) {
        sendersOpen = false;
        onitem(newLinkItem({iface: c.interface, sender: c.address, receivers: [], ...(asked.profile !== undefined ? {profile: asked.profile} : {})}));
    }
    function chooseSender(c: Candidate, on: boolean) {
        sendersOpen = true;
        const list = on ? [...askedSenders.filter((a) => a !== c.address), c.address] : askedSenders.filter((a) => a !== c.address);
        onitem(newLinkItem({iface: list.length ? c.interface : '', sender: list[0] ?? '', senders: list, receivers: list.length ? asked.receivers : [], ...(asked.profile !== undefined ? {profile: asked.profile} : {})}));
    }
    function choose(c: Candidate, on: boolean) {
        const receivers = on ? [...asked.receivers.filter((r) => r !== c.address), c.address] : asked.receivers.filter((r) => r !== c.address);
        onitem(newLinkItem({...asked, receivers}));
    }
    /** Another receiver can join only one of the first one's LINK description identity: the profile's values are the same. */
    const fits = (c: Candidate) => fitsChosen(chosen, c);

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

    // every sender with every receiver; one pair is one plan (one rollback), several are made
    // one after the other, each its own plan (task 97, as homematic-manager makes them)
    const pairs = $derived(pairsOf(chosenSenders, chosen));
    let results = $state<PairResult[] | null>(null);
    async function apply() {
        if (!sender || chosen.length === 0 || !draft) return;
        busy = true;
        failure = '';
        result = null;
        results = null;
        removedSet = null;
        present = null;
        setText = '';
        try {
            if (pairs.length === 1) {
                const receivers = chosen.map((c) => ({address: c.address, name: name.trim() || proposedName(sender, c), description}));
                result = await post<PlanResult>('api/v1/links/apply', createPlan(asked.iface, draft.links_revision, sender.address, receivers, edit));
            } else {
                const list = pairs.map(([s, r]) => ({sender: s.address, receiver: r.address, name: name.trim() || proposedName(s, r), description}));
                results = await applyPairs((plan: Plan) => post<PlanResult>('api/v1/links/apply', plan), asked.iface, draft.links_revision, list, edit, (done) => (results = done));
            }
        } catch (e) {
            failure = e instanceof ApiError && e.status === 409 ? t('The links changed meanwhile: check the choice and apply once more.') : message(e);
        }
        busy = false;
    }
    const names = $derived(Object.fromEntries(chosen.map((c) => [c.address, endName(c)])));
    const senderNames = $derived(Object.fromEntries(chosenSenders.map((c) => [c.address, endName(c)])));
    const summary = $derived(results ? pairsSummary(results) : null);
    // the devices a result's config-pending notice watches: every sender's and receiver's (task 98)
    const involved = $derived(endsDevices([...chosenSenders, ...chosen]));

    // the whole set removed again, and that removal undone - as often as wanted: after an undo the
    // pairs made again can be removed once more
    let removedSet = $state<Snapshot[] | null>(null);
    let present = $state<{sender: string; receiver: string}[] | null>(null);
    let setText = $state('');
    const standing = $derived(present ?? (results ? madePairs(results) : []));
    async function removeSet() {
        if (!results) return;
        busy = true;
        const out = await removePairs((p) => del<Snapshot>(`api/v1/links/${encodeURIComponent(asked.iface)}/${encodeURIComponent(p.sender)}/${encodeURIComponent(p.receiver)}`), standing);
        removedSet = out.removed;
        present = standing.filter((p) => !out.removed.some((r) => r.sender === p.sender && r.receiver === p.receiver));
        setText = out.errors.length ? t('Not every link could be removed: {errors}', {errors: out.errors.join('; ')}) : t('{n} links removed.', {n: out.removed.length}, out.removed.length);
        busy = false;
    }
    async function undoSet() {
        if (!removedSet) return;
        busy = true;
        const out = await undoRemoved((plan: Plan) => post<PlanResult>('api/v1/links/apply', plan), removedSet);
        setText = out.errors.length ? t('Undo failed: {error}', {error: out.errors.join('; ')}) : t('{n} links are there again.', {n: out.done}, out.done);
        present = [...(present ?? []), ...out.remade];
        removedSet = null;
        busy = false;
    }
</script>

<section class="lgc-section lgc-section-wide" data-testid="link-new">
    <div class="lgc-section-head">
        <button class="hmm-button" onclick={onback} data-testid="link-back">← {t('Direct links')}</button>
        <h2>{t('New direct link')}</h2>
        <HelpLink topic="links-editor" />
        <span class="lgc-spacer"></span>
        <ExpertToggle about={t("Offers the central unit's virtual keys as senders, shows addresses and channel types, and every value of the link beside the profile.")} />
    </div>
    {#if !canChange}
        <p class="lgc-notice" data-testid="link-readonly">{t('Changing direct links needs a session at the level "configure" or above.')}</p>
    {:else if results && !busy}
        <div class={'lgc-link-results ' + (summary?.status === 'failed' ? 'lgc-warning' : 'lgc-notice')} role="status" data-testid="link-results" data-status={summary?.status}>
            <p>{summary?.text}</p>
            <ul>
                {#each results as r (pairKey(r))}
                    <li data-testid="link-result" data-status={pairStatus(r)} data-pair={pairKey(r)}><strong>{senderNames[r.sender] ?? r.sender} → {names[r.receiver] ?? r.receiver}</strong>: {pairText(r)}</li>
                {/each}
            </ul>
            {#if summary?.status === 'pending'}<p class="lgc-muted lgc-small">{t('The rest is sent when the device has taken the link; the list marks it until then.')}</p>{/if}
        </div>
        {#if setText}<p class="lgc-notice" role="status" data-testid="link-new-set-message">{setText}</p>{/if}
        <PendingNotice iface={asked.iface} devices={involved.devices} names={involved.names} testId="link-new-pending" />
        <div class="lgc-actions">
            {#if removedSet}
                <button class="hmm-button" onclick={undoSet} disabled={busy} data-testid="link-new-undo-set">{t('Undo')}</button>
            {:else if standing.length > 0}
                <button class="hmm-button" onclick={removeSet} disabled={busy} title={t('Removes the links just made again; Undo makes them again.')} data-testid="link-new-remove-set">{t('Remove these links again')}</button>
            {/if}
            <button class="hmm-button lgc-primary" onclick={onback} data-testid="link-new-done">{t('To the list')}</button>
        </div>
    {:else if result && result.status !== 'failed'}
        <LinkResults {result} {names} />
        <PendingNotice iface={asked.iface} devices={involved.devices} names={involved.names} testId="link-new-pending" />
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
                    <strong class="lgc-cut" title={chosenSenders.map(endName).join(', ')}>{chosenSenders.map(endName).join(', ')}</strong>
                    {#if expert && chosenSenders.length === 1}<span class="lgc-muted lgc-small lgc-mono">{sender.address} · {sender.device_type ?? ''} · {sender.type}</span>{/if}
                    <button class="lgc-linklike" onclick={() => onitem('new')} disabled={busy} data-testid="link-new-sender-change">{chosenSenders.length > 1 ? t('other senders') : t('another sender')}</button>
                    {#if chosenSenders.length === 1 && !sendersOpen}<button class="lgc-linklike" onclick={() => (sendersOpen = true)} disabled={busy} title={t('More senders of the same kind: every sender is linked with every receiver.')} data-testid="link-new-sender-more">{t('add senders')}</button>{/if}
                </p>
            {/if}
            <!-- several senders of one kind can be ticked; a name chooses that one alone -->
            {#if !sender || chosenSenders.length > 1 || sendersOpen}
                <input class="hmm-input lgc-search" type="search" placeholder={t('Search device, room, type…')} aria-label={t('Search device, room, type…')} bind:value={filter} data-testid="link-new-sender-search" />
                {#if !senders}
                    <p class="lgc-muted">{t('Loading…')}</p>
                {:else if !phone.current}
                    <div class="lgc-picktable" style:height="{tableHeight(offeredSenders.length)}px" data-testid="link-new-senders">
                        <DataTable rows={offeredSenders} columns={senderColumns} overscan={offeredSenders.length} getId={senderKey} {filter} bind:sort={senderSort} bind:columnFilters={senderFilters}
                            caption={t('Sender')} countText={t('{n} channels', {n: offeredSenders.length}, offeredSenders.length)} showingText={(shown, n) => t('{shown} of {n} channels', {shown, n}, n)}
                            emptyText={t('Nothing matches.')} noMatchText={t('Nothing matches.')} locale={i18n.language} rowClass={(c) => (senderOn(c) ? 'lgc-picked' : undefined)} testId="link-new-sender-table">
                            {#snippet cell(c, column)}
                                {#if column.key === 'pick'}
                                    <input type="checkbox" checked={senderOn(c)} disabled={busy || (!senderOn(c) && !fitsSender(c))} onchange={(e) => chooseSender(c, e.currentTarget.checked)} aria-label={endName(c)}
                                        title={fitsSender(c) ? c.address : t('Of another kind than the first sender: make it a link of its own.')} data-testid="link-new-sender-check" data-address={senderKey(c)} />
                                {:else if column.key === 'name'}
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
                            <li class:lgc-picked={senderOn(c)}>
                                <span class="lgc-pick-name">
                                    <input type="checkbox" checked={senderOn(c)} disabled={busy || (!senderOn(c) && !fitsSender(c))} onchange={(e) => chooseSender(c, e.currentTarget.checked)} aria-label={endName(c)} data-testid="link-new-sender-check" data-address={senderKey(c)} />
                                    <button class="lgc-linklike lgc-cut" onclick={() => pick(c)} title={c.address} data-testid="link-new-sender-option" data-address={senderKey(c)}>{endName(c)}</button>
                                </span>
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
                {#each limits as c (c.address)}
                    {@const r = limitRule(c)}
                    {#if r?.rule}
                        <p class="lgc-notice" data-testid="link-new-limit" data-letter={c.letter}>
                            {t('{letter} of {output} joins by {rule}: {words} Is that what this link is for?', {letter: c.letter ?? '', output: outputsRead[`${c.interface}/${c.output}`]?.transmitter_name || endName(c), rule: ruleWord(r.rule), words: r.rule_text ? r.rule_text + '.' : ''})}
                            <button class="lgc-linklike" onclick={() => onopen(`${outputItem(c.interface, c.output!)}?rule=${encodeURIComponent(c.address)}`)} data-testid="link-new-limit-rule">{t('Check the rule')}</button>
                        </p>
                    {/if}
                {/each}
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
                    <label class="lgc-field"><span>{t('Name')}</span><input class="hmm-input" bind:value={name} placeholder={pairs.length > 1 ? t('<sender> with <receiver>, for each') : proposed} maxlength="64" disabled={busy} data-testid="link-new-name" /></label>
                    <label class="lgc-field"><span>{t('Description')}</span><input class="hmm-input" bind:value={description} maxlength="128" disabled={busy} data-testid="link-new-description" /></label>
                </div>
                <div class="lgc-actions">
                    <button class="hmm-button lgc-primary" onclick={apply} disabled={busy || !draft || chosen.length === 0} data-testid="link-new-apply">
                        {pairs.length > 1 ? t('Apply ({n} links)', {n: pairs.length}) : t('Apply')}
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
