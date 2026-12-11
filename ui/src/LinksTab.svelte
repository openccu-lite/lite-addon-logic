<script lang="ts">
    // The direct links: every link of the system, one sentence each, grouped by sender, receiver
    // or room, with a search; a link opens read-only, a virtual channel's output opens its view
    // ("what drives this output?"). The list is the daemon's read model; "Reload" reads the
    // interfaces again. Creating and changing links comes later.
    import {i18n, t} from 'occulite-ui/i18n';

    import HelpLink from './HelpLink.svelte';
    import LinkSummary from './LinkSentence.svelte';
    import LinkDetailView from './LinkDetail.svelte';
    import Marks from './Marks.svelte';
    import OutputView from './OutputView.svelte';
    import {ApiError, get, post} from './api.js';
    import {GROUPINGS, endName, linkGroups, linkItem, linkMarks, outputItem, type LinkList, type LinksQuery} from './links.js';

    let {
        query = $bindable(),
        item = $bindable(''),
        onprogram,
    }: {
        query: LinksQuery;
        /** `<iface>/<sender>/<receiver>` (a link) or `outputs/<iface>/<id>` (an output), '' for the list. */
        item?: string;
        onprogram: (key: string) => void;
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

    const groups = $derived(list ? linkGroups(list.links, query, i18n.language) : []);
    const failed = $derived(list?.interfaces.filter((i) => i.error) ?? []);
    const groupLabel = (g: string) => (g === 'room' ? t('by room') : g === 'receiver' ? t('by receiver') : t('by sender'));
    const deviceName = $derived.by(() => {
        if (!query.device || !list) return '';
        const addr = query.device.slice(query.device.indexOf('/') + 1);
        for (const r of list.links) for (const e of [r.sender, r.receiver]) if (e.device === addr && e.device_name) return e.device_name;
        return addr;
    });
</script>

{#if item.startsWith('outputs/')}
    {@const [, iface = '', id = ''] = item.split('/')}
    <OutputView {iface} {id} onback={() => (item = '')} onlink={(i) => (item = i)} {onprogram} />
{:else if item}
    {@const [iface = '', sender = '', receiver = ''] = item.split('/')}
    <LinkDetailView {iface} {sender} {receiver} onback={() => (item = '')} onoutput={(i, o) => (item = outputItem(i, o))} {onprogram} />
{:else}
    <section class="lgc-section lgc-section-wide" data-testid="links">
        <div class="lgc-section-head">
            <h2>{t('Direct links')}</h2>
            <HelpLink topic="links" />
            <span class="lgc-spacer"></span>
            <label class="lgc-check lgc-small" title={t("Links inside one device: its own keys to its output.")}>
                <input type="checkbox" bind:checked={query.internal} data-testid="links-internal" />
                {t('internal links')}
            </label>
            <select class="hmm-select" aria-label={t('Group')} bind:value={query.group} data-testid="links-group">
                {#each GROUPINGS as g (g)}<option value={g}>{groupLabel(g)}</option>{/each}
            </select>
            <input class="hmm-input lgc-search" type="search" placeholder={t('Search device, room, profile…')} aria-label={t('Search device, room, profile…')} bind:value={query.q} data-testid="links-search" />
            <button class="hmm-button" onclick={reload} disabled={busy} title={t('Read the links from the devices\' interfaces again.')} data-testid="links-reload">{t('Reload')}</button>
        </div>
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
                                <button class="lgc-linklike lgc-link-sentence lgc-cut" onclick={() => (item = linkItem(r))} title={endName(r.sender) + ' → ' + endName(r.receiver) + ': ' + r.summary} data-testid="link-open">
                                    {#if query.group === 'sender'}→ {endName(other)}{:else if query.group === 'receiver'}{endName(other)} →{:else}{endName(r.sender)} → {endName(r.receiver)}{/if}
                                </button>
                                <span class="lgc-link-summary" data-testid="link-summary"><LinkSummary view={r} /></span>
                                <Marks marks={linkMarks(r)} />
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
