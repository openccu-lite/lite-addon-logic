<script lang="ts">
    // A proposal of the assistant: what it is about, the lines it changes against the saved file,
    // what the dry run says, what needs a second look (an address, a command, a secret), and
    // what the person does with it - apply it, open it in the editor, discard it, or undo it once
    // applied. The action row keeps its size whatever the state.
    import {t} from 'occulite-ui/i18n';

    import HelpLink from './HelpLink.svelte';
    import {flagText, proposalState, proposalTitle, type Proposal} from './assistant.js';
    import {collapse, diffStats, lineDiff} from './versions.js';

    let {
        proposal,
        busy = false,
        readOnly = false,
        onapply,
        ondiscard,
        onundo,
        onopen,
    }: {
        proposal: Proposal;
        busy?: boolean;
        /** A copy from the browser: shown, not acted on. */
        readOnly?: boolean;
        onapply: () => void;
        ondiscard: () => void;
        onundo: () => void;
        /** Opens it in the program editor (programs only). */
        onopen: () => void;
    } = $props();

    const diff = $derived(lineDiff(proposal.base ?? '', proposal.text));
    const stats = $derived(diffStats(diff));
    const shown = $derived(collapse(diff));
    const flagged = $derived((proposal.flags ?? []).length > 0);
</script>

<div class="lgc-proposal" class:lgc-proposal-done={proposal.state !== 'proposed'} data-testid="proposal" data-state={proposal.state}>
    <div class="lgc-proposal-head">
        <strong class="lgc-cut" title={proposalTitle(proposal)} data-testid="proposal-title">{proposalTitle(proposal)}</strong>
        <span class="lgc-muted lgc-small lgc-proposal-stats" data-testid="proposal-stats">+{stats.added} −{stats.removed}</span>
        <HelpLink topic="assistant-changes" />
    </div>
    <p class="lgc-proposal-summary" data-testid="proposal-summary">{proposal.summary}</p>
    {#if proposal.active !== undefined}
        <p class="lgc-small" data-testid="proposal-active">{proposal.active ? t('Active once applied: it runs when its conditions are met.') : t('Inactive once applied: it does not run until it is switched on.')}</p>
    {/if}
    {#each proposal.flags ?? [] as f (f.kind + f.target)}
        <p class="lgc-proposal-flag lgc-small" data-testid="proposal-flag">⚠ {flagText(f)}</p>
    {/each}
    {#if flagged && proposal.state === 'proposed'}
        <p class="lgc-muted lgc-small" data-testid="proposal-flag-note">{t('Never applied without asking: check the target before you apply it.')}</p>
    {/if}
    <!-- open from the start, whatever the state: a card does not change its size when it is applied -->
    <details class="lgc-proposal-diff" open>
        <summary class="lgc-small">{t('Changes')}</summary>
        <div class="lgc-ver-diff lgc-mono" data-testid="proposal-diff">
            {#each shown as l, i (i)}
                {#if l.kind === '…'}
                    <div class="lgc-diff-gap lgc-muted">{t('{n} unchanged lines', {n: l.n ?? 0})}</div>
                {:else}
                    <div class="lgc-diff-line" class:lgc-diff-add={l.kind === '+'} class:lgc-diff-del={l.kind === '-'}><span class="lgc-diff-mark" aria-hidden="true">{l.kind}</span><span class="lgc-diff-text">{l.text}</span></div>
                {/if}
            {/each}
        </div>
    </details>
    {#if proposal.dry_run}
        <details class="lgc-proposal-dry">
            <summary class="lgc-small">{t('Dry run now')}</summary>
            <pre class="lgc-mono lgc-small" data-testid="proposal-dry">{proposal.dry_run}</pre>
        </details>
    {/if}
    <!-- the state line and the action row keep their place: nothing moves when the state changes -->
    <p class="lgc-proposal-state lgc-small lgc-cut" class:lgc-bad={!!proposal.error} title={proposal.error || proposalState(proposal)} data-testid="proposal-state">{proposal.error || proposalState(proposal)}</p>
    <div class="lgc-proposal-actions">
        {#if proposal.state === 'applied'}
            <button class="hmm-button lgc-proposal-main" type="button" disabled={busy || readOnly} onclick={onundo} data-testid="proposal-undo">{t('Undo')}</button>
        {:else}
            <button class="hmm-button lgc-primary lgc-proposal-main" type="button" disabled={busy || readOnly || proposal.state !== 'proposed'} onclick={onapply} data-testid="proposal-apply">{t('Apply')}</button>
        {/if}
        {#if proposal.kind === 'program'}
            <button class="hmm-button" type="button" disabled={busy || readOnly || proposal.state !== 'proposed'} onclick={onopen} data-testid="proposal-open">{t('Open in the editor')}</button>
        {/if}
        <button class="hmm-button" type="button" disabled={busy || readOnly || proposal.state !== 'proposed'} onclick={ondiscard} data-testid="proposal-discard">{t('Discard')}</button>
    </div>
</div>
