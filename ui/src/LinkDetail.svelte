<script lang="ts">
    // One direct link: sender → receiver, what it does in one sentence, its profile and values as
    // the device-configuration engine shows them, and - for a session that may change links - the
    // editor: another profile or other values, name and description, Apply; the receiver tried out
    // as on a key press of the sender; Delete (the list offers Undo). The changes of this link made
    // through Logic are listed below.
    import {Badge} from 'occulite-ui';
    import {i18n, t} from 'occulite-ui/i18n';
    import {MediaQuery} from 'svelte/reactivity';

    import ConfirmDialog from './ConfirmDialog.svelte';
    import HelpLink from './HelpLink.svelte';
    import LinkResults from './LinkResults.svelte';
    import PendingNotice from './PendingNotice.svelte';
    import LinkSummary from 'homematic-device-config/svelte/LinkSummary';
    import LinksJournal from './LinksJournal.svelte';
    import LinkNotes from './LinkNotes.svelte';
    import {ApiError, del, get, post} from './api.js';
    import {changePlan, type Edit, type PlanResult, type Snapshot} from './link-edit.js';
    import {endDevices, endName, feederText, formula, letterText, levelText, type LinkDetail, type Output} from './links.js';
    import {userPrefs} from './prefs.svelte.js';

    let {
        iface,
        sender,
        receiver,
        canChange = false,
        onback,
        onoutput,
        onprogram,
        onremoved,
    }: {
        iface: string;
        sender: string;
        receiver: string;
        canChange?: boolean;
        onback: () => void;
        onoutput: (iface: string, id: string) => void;
        onprogram?: (key: string) => void;
        onremoved?: (s: Snapshot, title: string) => void;
    } = $props();

    let detail = $state<LinkDetail | null>(null);
    let error = $state('');
    let loads = $state(0);
    const message = (e: unknown) => (e instanceof ApiError || e instanceof Error ? e.message : String(e));
    $effect(() => {
        void loads;
        const url = `api/v1/links/${encodeURIComponent(iface)}/${encodeURIComponent(sender)}/${encodeURIComponent(receiver)}?lang=${i18n.language === 'de' ? 'de' : 'en'}`;
        get<LinkDetail>(url).then(
            (d) => {
                detail = d;
                name = d.name ?? '';
                description = d.description ?? '';
                error = '';
                // the form starts from what was read
                formKey++;
            },
            (e: unknown) => (error = e instanceof ApiError && e.status === 404 ? t('This link is not there (any more).') : message(e)),
        );
    });

    const expert = $derived(userPrefs.expert);

    // what else acts on the receiver's output (a virtual channel's): its channels and their feeders, beside the form
    let output = $state<Output | null>(null);
    const outputKey = $derived(detail?.receiver.output && !detail.receiver.single ? `${detail.interface}/${detail.receiver.output}` : '');
    $effect(() => {
        void loads;
        const key = outputKey;
        output = null;
        if (!key) return;
        const [i, o] = [key.slice(0, key.indexOf('/')), key.slice(key.indexOf('/') + 1)];
        get<Output>(`api/v1/outputs/${encodeURIComponent(i)}/${encodeURIComponent(o)}?lang=${i18n.language === 'de' ? 'de' : 'en'}`).then(
            (r) => {
                if (key === outputKey) output = r;
            },
            () => {},
        );
    });
    const outputTitle = $derived(output ? output.transmitter_name || output.device_name || output.id : '');
    // the changes are open beside the form on a wide page, folded under it on a narrow one
    const wide = new MediaQuery('(min-width: 80rem)');
    let journalOpen = $state(false);
    $effect(() => {
        journalOpen = wide.current;
    });
    const values = $derived(detail ? Object.entries(detail.receiver_paramset.values).sort(([a], [b]) => a.localeCompare(b)) : []);
    const show = (v: unknown) => (typeof v === 'number' ? String(Math.round(v * 1000) / 1000) : String(v));

    // the edit: what the form writes, the name and the description
    let edit = $state<Edit>({receiver: {}, sender: {}});
    let name = $state('');
    let description = $state('');
    let busy = $state(false);
    let result = $state<PlanResult | null>(null);
    let failure = $state('');
    let formKey = $state(0);
    const infoChanged = $derived(!!detail && (name !== (detail.name ?? '') || description !== (detail.description ?? '')));
    const dirty = $derived(Object.keys(edit.receiver).length > 0 || Object.keys(edit.sender).length > 0 || infoChanged);

    async function apply() {
        if (!detail) return;
        busy = true;
        failure = '';
        result = null;
        try {
            result = await post<PlanResult>('api/v1/links/apply', changePlan(iface, detail.links_revision, sender, receiver, edit, infoChanged ? {name, description} : undefined));
            edit = {receiver: {}, sender: {}};
            loads++;
        } catch (e) {
            failure = e instanceof ApiError && e.status === 409 ? t('The links changed meanwhile: the link is read again, check it and apply once more.') : message(e);
            if (e instanceof ApiError && e.status === 409) loads++;
        }
        busy = false;
    }

    function discard() {
        edit = {receiver: {}, sender: {}};
        name = detail?.name ?? '';
        description = detail?.description ?? '';
        formKey++;
        result = null;
        failure = '';
    }

    let testing = $state('');
    async function test(long: boolean) {
        testing = '';
        try {
            await post(`api/v1/links/${encodeURIComponent(iface)}/${encodeURIComponent(sender)}/${encodeURIComponent(receiver)}/test`, {long});
            testing = long ? t('The receiver acted as on a long press.') : t('The receiver acted as on a short press.');
        } catch (e) {
            testing = t('The test failed: {error}', {error: message(e)});
        }
    }

    let asking = $state(false);
    async function remove() {
        asking = false;
        if (!detail) return;
        busy = true;
        failure = '';
        try {
            const snap = await del<Snapshot>(`api/v1/links/${encodeURIComponent(iface)}/${encodeURIComponent(sender)}/${encodeURIComponent(receiver)}`);
            onremoved?.(snap, `${endName(detail.sender)} → ${endName(detail.receiver)}`);
        } catch (e) {
            failure = message(e);
        }
        busy = false;
    }
</script>

<section class="lgc-section lgc-section-wide" data-testid="link-detail">
    <div class="lgc-section-head">
        <button class="hmm-button" onclick={onback} data-testid="link-back">← {t('Direct links')}</button>
        <HelpLink topic={canChange ? 'links-editor' : 'links'} />
    </div>
    {#if error}
        <p class="lgc-error" role="alert" data-testid="link-error">{error}</p>
    {:else if !detail}
        <p class="lgc-muted">{t('Loading…')}</p>
    {:else}
        <h2 class="lgc-link-title" data-testid="link-title">
            <span title={detail.sender.address}>{endName(detail.sender)}</span> → <span title={detail.receiver.address}>{endName(detail.receiver)}</span>
        </h2>
        <div class="lgc-row lgc-link-head">
            <span class="lgc-link-summary" data-testid="link-detail-summary"><LinkSummary view={detail} /></span>
            <LinkNotes row={detail} />
        </div>
        <!-- the two ends side by side; below them the form, and beside it on a wide page what else
             acts on this output, the values and the changes (task 106) -->
        <div class="lgc-link-ends">
            <div class="lgc-link-end" data-testid="link-sender">
                <span class="lgc-muted lgc-small">{t('Sender')}</span>
                <strong class="lgc-cut" title={endName(detail.sender)}>{endName(detail.sender)}</strong>
                {#if expert}<span class="lgc-muted lgc-small lgc-mono lgc-cut" data-testid="link-sender-address">{detail.sender.address} · {detail.sender.device_type ?? ''} · {detail.sender.type}</span>{/if}
                {#if detail.sender.rooms?.length}<span class="lgc-muted lgc-small lgc-cut">{detail.sender.rooms.join(', ')}</span>{/if}
            </div>
            <div class="lgc-link-end" data-testid="link-receiver">
                <span class="lgc-muted lgc-small">{t('Receiver')}</span>
                <span class="lgc-row lgc-link-end-name">
                    <strong class="lgc-cut" title={endName(detail.receiver)}>{endName(detail.receiver)}</strong>
                    {#if detail.receiver.output && !detail.receiver.single}<Badge kind="tag" label={letterText(detail.receiver, expert)} title={t('Virtual channel {letter} of the output', {letter: detail.receiver.letter ?? ''})} testId="link-letter" />{/if}
                </span>
                {#if expert}<span class="lgc-muted lgc-small lgc-mono lgc-cut">{detail.receiver.address} · {detail.receiver.device_type ?? ''} · {detail.receiver.type}</span>{/if}
                {#if detail.receiver.rooms?.length}<span class="lgc-muted lgc-small lgc-cut">{detail.receiver.rooms.join(', ')}</span>{/if}
                {#if detail.receiver.output && !detail.receiver.single}
                    <button class="lgc-linkbutton lgc-small" onclick={() => onoutput(detail!.interface, detail!.receiver.output!)} data-testid="link-detail-output">{t('What drives this output?')}</button>
                {/if}
            </div>
        </div>
        {#key detail.interface + '/' + detail.sender.address + '/' + detail.receiver.address}
            <PendingNotice iface={detail.interface} devices={[detail.sender.device, detail.receiver.device]} known={detail.pending_devices} names={endDevices(detail)} testId="link-pending" />
        {/key}
        <div class="lgc-link-layout">
            <div class="lgc-link-main">
                {#if canChange}
                    <div class="lgc-link-info">
                        <label class="lgc-field"><span>{t('Name')}</span><input class="hmm-input" bind:value={name} maxlength="64" disabled={busy} data-testid="link-name-input" /></label>
                        <label class="lgc-field"><span>{t('Description')}</span><input class="hmm-input" bind:value={description} maxlength="128" disabled={busy} data-testid="link-description-input" /></label>
                    </div>
                {:else if detail.name || detail.description}
                    <p class="lgc-muted" data-testid="link-name">{[detail.name, detail.description].filter(Boolean).join(' · ')}</p>
                {/if}
                <h3>{t('What should happen?')} <HelpLink topic="links-editor" /></h3>
                {#await import('./LinkForm.svelte')}
                    <p class="lgc-muted">{t('Loading…')}</p>
                {:then m}
                    {#key formKey}
                        <m.default {detail} {expert} disabled={!canChange || busy} onedit={(e) => (edit = e)} />
                    {/key}
                {/await}
                {#if canChange}
                    <div class="lgc-actions lgc-link-actions">
                        <button class="hmm-button lgc-primary" onclick={apply} disabled={!dirty || busy} data-testid="link-apply">{t('Apply')}</button>
                        <button class="hmm-button" onclick={discard} disabled={!dirty || busy} data-testid="link-discard">{t('Discard')}</button>
                        <span class="lgc-spacer"></span>
                        <button class="hmm-button" onclick={() => test(false)} disabled={busy} title={t('The receiver acts as on a short press of the sender, with the stored values.')} data-testid="link-test-short">{t('Test: short')}</button>
                        <button class="hmm-button" onclick={() => test(true)} disabled={busy} title={t('The receiver acts as on a long press of the sender, with the stored values.')} data-testid="link-test-long">{t('Test: long')}</button>
                        <button class="hmm-button hmm-button-danger lgc-link-delete" onclick={() => (asking = true)} disabled={busy} data-testid="link-delete">{t('Delete')}</button>
                    </div>
                    <p class="lgc-settings-message" role="status" data-testid="link-message">
                        {#if failure}<span class="lgc-bad">{failure}</span>{:else if testing}{testing}{:else if dirty}{t('Not applied yet: the devices keep their values until Apply.')}{:else}&nbsp;{/if}
                    </p>
                    {#if result}<LinkResults {result} names={{[receiver]: endName(detail.receiver)}} />{/if}
                {:else}
                    <p class="lgc-muted lgc-small" data-testid="link-readonly">{t('Changing direct links needs a session at the level "configure" or above.')}</p>
                {/if}
            </div>
            <aside class="lgc-link-side">
                {#if detail.programs?.length}
                    <p class="lgc-notice" data-testid="link-programs">
                        {t('Logic programs switch the same channel:')}
                        {#each detail.programs as p, i (p.key)}{i ? ', ' : ' '}{#if onprogram}<button class="lgc-linkbutton" onclick={() => onprogram?.(p.key)}>{p.name}</button>{:else}{p.name}{/if}{/each}
                    </p>
                {/if}
                {#if output}
                    <div class="lgc-link-panel" data-testid="link-output-card">
                        <h3 class="lgc-cut" title={outputTitle}>{t('This output: {name}', {name: outputTitle})}</h3>
                        <ul class="lgc-link-feeds">
                            {#each output.channels.filter((c) => c.letter) as c (c.address)}
                                <li data-testid="link-output-channel" data-letter={c.letter}>
                                    <Badge kind="tag" label={c.letter} title={c.rule_text ?? ''} />
                                    <span class="lgc-link-feeders">
                                        {#each c.feeders as f, i (i)}
                                            {@const self = f.kind === 'link' && f.sender === detail.sender.address && c.address === detail.receiver.address}
                                            <span class="lgc-cut" class:lgc-link-self={self}>← {feederText(f, output.family)}{self ? ' ' + t('(this link)') : ''}</span>
                                        {:else}
                                            <span class="lgc-muted">{t('no feeder')}</span>
                                        {/each}
                                    </span>
                                </li>
                            {/each}
                        </ul>
                        <p class="lgc-muted lgc-small" data-testid="link-output-result">{t('Output')}: {levelText(output.result?.value, output.family)} · {formula(output.channels)}</p>
                        <button class="hmm-button" onclick={() => onoutput(detail!.interface, detail!.receiver.output!)} data-testid="link-output-open">{t('Open the output view')}</button>
                    </div>
                {/if}
                <details class="lgc-link-values" data-testid="link-values">
                    <summary>{t('All values of the receiver')}</summary>
                    <table class="lgc-kv">
                        <tbody>
                            {#each values as [k, v] (k)}
                                <tr><th class="lgc-mono">{k}</th><td>{show(v)}</td></tr>
                            {/each}
                        </tbody>
                    </table>
                </details>
                <details class="lgc-link-values" data-testid="link-journal" bind:open={journalOpen}>
                    <summary>{t('Changes made through Logic')}</summary>
                    <LinksJournal {iface} {sender} {receiver} limit={20} tick={loads} compact />
                </details>
            </aside>
        </div>
    {/if}
</section>

<ConfirmDialog open={asking} title={t('Delete the link?')} message={detail ? t('{sender} no longer acts on {receiver}. Undo makes it again while this page is open.', {sender: endName(detail.sender), receiver: endName(detail.receiver)}) : ''}
    confirmLabel={t('Delete')} danger testId="confirm-link-delete" onconfirm={remove} onclose={() => (asking = false)} />
