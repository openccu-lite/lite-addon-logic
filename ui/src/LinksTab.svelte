<script lang="ts">
    // The direct links: every link of the system, one sentence each, grouped by sender, receiver
    // or room, with a search; a link opens in the editor (read-only for a session that may not
    // change links), a virtual channel's output opens its view ("what drives this output?"), "New
    // link" the editor on a new one, "Changes" the journal. The list is the daemon's read model;
    // "Reload" reads the interfaces again. A device's own links and the central unit's virtual
    // keys are shown in the expert view (Settings).
    import {i18n, t} from 'occulite-ui/i18n';

    import BridgesView from './BridgesView.svelte';
    import HelpLink from './HelpLink.svelte';
    import LinkSummary from 'homematic-device-config/svelte/LinkSummary';
    import LinkDetailView from './LinkDetail.svelte';
    import LinkNew from './LinkNew.svelte';
    import LinksJournal from './LinksJournal.svelte';
    import Marks from './Marks.svelte';
    import OutputView from './OutputView.svelte';
    import {ApiError, get, post} from './api.js';
    import type {PlanResult, Snapshot} from './link-edit.js';
    import {GROUPINGS, endName, linkGroups, linkItem, linkMarks, outputItem, type LinkList, type LinksQuery} from './links.js';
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
    const groupLabel = (g: string) => (g === 'room' ? t('by room') : g === 'receiver' ? t('by receiver') : t('by sender'));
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
    <section class="lgc-section lgc-section-wide" data-testid="links">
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
            <div class="lgc-links" data-testid="links-list">
                {#each groups as g (g.id)}
                    <div class="lgc-links-group" data-testid="links-group-row">
                        <div class="lgc-links-group-head">
                            <strong class="lgc-cut" title={g.title} data-testid="links-group-title">{g.title}</strong>
                            {#if g.output}
                                <button class="lgc-linklike lgc-small" onclick={() => (item = outputItem(g.output!.iface, g.output!.id))} data-testid="links-group-output">{t('Output')}</button>
                            {/if}
                        </div>
                        {#each g.rows as r (linkItem(r))}
                            {@const other = query.group === 'sender' ? r.receiver : r.sender}
                            <div class="lgc-link-row" data-testid="link-row" data-link={linkItem(r)}>
                                <button class="lgc-linklike lgc-link-sentence lgc-cut" onclick={() => (item = linkItem(r))} title={endName(r.sender) + ' → ' + endName(r.receiver) + ': ' + r.summary + (expert ? `\n${r.sender.address} → ${r.receiver.address}` : '')} data-testid="link-open">
                                    {#if query.group === 'sender'}→ {endName(other)}{:else if query.group === 'receiver'}{endName(other)} →{:else}{endName(r.sender)} → {endName(r.receiver)}{/if}
                                </button>
                                <span class="lgc-link-summary" data-testid="link-summary"><LinkSummary view={r} /></span>
                                <Marks marks={linkMarks(r, expert, pendingStates)} />
                                {#if r.receiver.output && !r.receiver.single}
                                    <button class="lgc-linklike lgc-small" onclick={() => (item = outputItem(r.interface, r.receiver.output!))} title={t('What drives this output?')} data-testid="link-output">{t('Output')}</button>
                                {:else}
                                    <span></span>
                                {/if}
                            </div>
                        {/each}
                    </div>
                {/each}
                {#if groups.length === 0}
                    <p class="lgc-muted" data-testid="links-nothing">{t('Nothing matches.')}</p>
                {/if}
            </div>
        {/if}
    </section>
{/if}
