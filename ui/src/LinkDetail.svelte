<script lang="ts">
    // One direct link, read-only: sender → receiver, what it does in one sentence, its profile
    // with the values as the device-configuration engine shows them, and every value of the
    // receiver's side. Changing a link comes with the link editor.
    import {i18n, t} from 'occulite-ui/i18n';

    import HelpLink from './HelpLink.svelte';
    import LinkSummary from './LinkSentence.svelte';
    import Marks from './Marks.svelte';
    import {ApiError, get} from './api.js';
    import {endName, letterText, linkMarks, type LinkDetail} from './links.js';

    let {
        iface,
        sender,
        receiver,
        onback,
        onoutput,
        onprogram,
    }: {iface: string; sender: string; receiver: string; onback: () => void; onoutput: (iface: string, id: string) => void; onprogram: (key: string) => void} = $props();

    let detail = $state<LinkDetail | null>(null);
    let error = $state('');
    $effect(() => {
        const url = `api/v1/links/${encodeURIComponent(iface)}/${encodeURIComponent(sender)}/${encodeURIComponent(receiver)}?lang=${i18n.language === 'de' ? 'de' : 'en'}`;
        detail = null;
        get<LinkDetail>(url).then(
            (d) => {
                detail = d;
                error = '';
            },
            (e: unknown) => (error = e instanceof ApiError && e.status === 404 ? t('This link is not there (any more).') : e instanceof Error ? e.message : String(e)),
        );
    });

    const values = $derived(detail ? Object.entries(detail.receiver_paramset.values).sort(([a], [b]) => a.localeCompare(b)) : []);
    const show = (v: unknown) => (typeof v === 'number' ? String(Math.round(v * 1000) / 1000) : String(v));
</script>

<section class="lgc-section lgc-section-wide" data-testid="link-detail">
    <div class="lgc-section-head">
        <button class="hmm-button" onclick={onback} data-testid="link-back">← {t('Direct links')}</button>
        <HelpLink topic="links" />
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
            <Marks marks={linkMarks(detail)} />
        </div>
        {#if detail.name || detail.description}
            <p class="lgc-muted" data-testid="link-name">{[detail.name, detail.description].filter(Boolean).join(' · ')}</p>
        {/if}
        <dl class="lgc-link-ends">
            <dt>{t('Sender')}</dt>
            <dd data-testid="link-sender">{endName(detail.sender)} <span class="lgc-muted lgc-small lgc-mono">{detail.sender.device_type ?? ''} · {detail.sender.type}</span></dd>
            <dt>{t('Receiver')}</dt>
            <dd data-testid="link-receiver">
                {endName(detail.receiver)} <span class="lgc-muted lgc-small lgc-mono">{detail.receiver.device_type ?? ''} · {detail.receiver.type}</span>
                {#if detail.receiver.output && !detail.receiver.single}
                    · {letterText(detail.receiver)}
                    <button class="lgc-linklike" onclick={() => onoutput(detail!.interface, detail!.receiver.output!)} data-testid="link-detail-output">{t('What drives this output?')}</button>
                {/if}
            </dd>
        </dl>
        {#if detail.pending}
            <p class="lgc-notice" data-testid="link-pending">{t('The device has not taken its configuration yet.')}</p>
        {/if}
        {#if detail.programs?.length}
            <p class="lgc-notice" data-testid="link-programs">
                ⚠ {t('Logic programs switch the same channel:')}
                {#each detail.programs as p, i (p.key)}{i ? ', ' : ' '}<button class="lgc-linklike" onclick={() => onprogram(p.key)}>{p.name}</button>{/each}
            </p>
        {/if}
        <h3>{t('Profile')}</h3>
        {#await import('./LinkForm.svelte')}
            <p class="lgc-muted">{t('Loading…')}</p>
        {:then m}
            <m.default {detail} />
        {/await}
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
        <p class="lgc-muted lgc-small">{t('This page shows direct links; changing them here comes with a later version.')}</p>
    {/if}
</section>
