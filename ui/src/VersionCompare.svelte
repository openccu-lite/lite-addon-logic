<script lang="ts">
    // The versions of a program's or a variable's file, and a comparison line by line: the list
    // of the history's entries that changed the file at the left, at the right what the chosen
    // one changed or how it differs from "now" - the file as it is, or a text the caller names
    // (the source editor's). What is done with the chosen version (bring it back, take it into
    // the editor) is the caller's: one button, asked about first when the caller says so.
    import {i18n, t} from 'occulite-ui/i18n';

    import ConfirmDialog from './ConfirmDialog.svelte';
    import {ApiError, get} from './api.js';
    import {dateTime} from './model.js';
    import {collapse, diffStats, lineDiff, messageText, shortHash, type VersionList} from './versions.js';

    let {
        kind,
        key,
        against,
        mode = $bindable('change'),
        nowLabel,
        actionLabel,
        sameTitle,
        confirm,
        onaction,
        actionTestId = 'version-restore',
    }: {
        kind: 'programs' | 'variables';
        key: string;
        /** The text "now" is: left out, the file as it is. */
        against?: string;
        /** 'change': what the chosen version changed (against the one before it); 'now': how it differs from now */
        mode?: 'change' | 'now';
        /** What the comparison with now is called. */
        nowLabel: string;
        actionLabel: string;
        /** Why there is nothing to do with a version that is what is there now. */
        sameTitle: string;
        /** The question before the action; null: it is done at once. */
        confirm: {title: string; message: string; label: string; testId: string} | null;
        /** Does it with the chosen version and its text; the versions are asked again after it. */
        onaction: (hash: string, text: string) => Promise<void> | void;
        actionTestId?: string;
    } = $props();

    let list = $state<VersionList | null>(null);
    let chosen = $state('');
    // the versions' texts, by hash ('' for a version that does not hold the file)
    let texts = $state<Record<string, string>>({});
    let error = $state('');
    let asking = $state(false);
    let busy = $state(false);

    const message = (e: unknown) => (e instanceof ApiError || e instanceof Error ? e.message : String(e));

    async function text(hash: string): Promise<void> {
        if (hash in texts) return;
        try {
            texts[hash] = (await get<{text: string}>(`api/v1/${kind}/${key}/versions/${hash}`)).text;
        } catch {
            texts[hash] = '';
        }
    }

    async function load() {
        try {
            list = await get<VersionList>(`api/v1/${kind}/${key}/versions`);
            error = '';
            if (!list.versions.some((v) => v.hash === chosen)) chosen = list.versions[0]?.hash ?? '';
        } catch (e) {
            error = message(e);
        }
    }
    $effect(() => {
        void kind;
        void key;
        void load();
    });

    const now = $derived(against ?? list?.current ?? '');
    const index = $derived(list?.versions.findIndex((v) => v.hash === chosen) ?? -1);
    const before = $derived(index >= 0 ? (list?.versions[index + 1]?.hash ?? '') : '');
    // the texts the comparison needs
    $effect(() => {
        if (chosen) void text(chosen);
        if (before) void text(before);
    });
    const ready = $derived(chosen !== '' && chosen in texts && (mode === 'now' || before === '' || before in texts));
    const diff = $derived(!ready ? [] : mode === 'now' ? lineDiff(texts[chosen]!, now) : lineDiff(before ? texts[before]! : '', texts[chosen]!));
    const stats = $derived(diffStats(diff));
    const shown = $derived(collapse(diff));
    // the version is what is there now: nothing to go back to
    const same = $derived(ready && texts[chosen] === now);

    async function act() {
        asking = false;
        busy = true;
        try {
            await onaction(chosen, texts[chosen]!);
            chosen = '';
            await load();
        } catch (e) {
            error = message(e);
        }
        busy = false;
    }
</script>

<div class="lgc-ver">
    <div class="lgc-ver-list" data-testid="version-list">
        {#each list?.versions ?? [] as v, i (v.hash)}
            <button class="lgc-ver-row" class:lgc-ver-chosen={v.hash === chosen} onclick={() => (chosen = v.hash)} aria-pressed={v.hash === chosen} data-testid="version">
                <span class="lgc-cut" title={dateTime(v.time, i18n.language)} data-testid="version-time">{dateTime(v.time, i18n.language)}{i === 0 ? ' · ' + t('now') : ''}</span>
                <span class="lgc-cut lgc-small" title={messageText(v.message) + ' · ' + v.author} data-testid="version-message">{messageText(v.message)}</span>
                <span class="lgc-cut lgc-small lgc-muted" title={v.author + ' · ' + shortHash(v.hash)}>{v.author} · <span class="lgc-mono">{shortHash(v.hash)}</span></span>
            </button>
        {/each}
        {#if list && list.versions.length === 0}<p class="lgc-muted" data-testid="version-none">{t('The history has no entry for this yet.')}</p>{/if}
    </div>
    <div class="lgc-ver-side">
        <div class="lgc-ver-bar">
            <select class="hmm-select" aria-label={t('Compare')} bind:value={mode} data-testid="version-mode">
                <option value="change">{t('what this version changed')}</option>
                <option value="now">{nowLabel}</option>
            </select>
            <span class="lgc-ver-stats lgc-small lgc-muted lgc-cut" data-testid="version-stats">{ready ? t('+{added} −{removed} lines', stats) : ''}</span>
            <button class="hmm-button" onclick={() => (confirm ? (asking = true) : void act())} disabled={busy || !ready || same || texts[chosen] === ''} title={same ? sameTitle : ''} data-testid={actionTestId}>{actionLabel}</button>
        </div>
        <div class="lgc-error-inline lgc-reserve" role="alert" data-testid="version-error">{error}</div>
        <div class="lgc-ver-diff lgc-mono" data-testid="version-diff">
            {#each shown as l, i (i)}
                {#if l.kind === '…'}
                    <div class="lgc-diff-gap lgc-muted">{t('{n} unchanged lines', {n: l.n ?? 0})}</div>
                {:else}
                    <div class="lgc-diff-line" class:lgc-diff-add={l.kind === '+'} class:lgc-diff-del={l.kind === '-'} data-testid="diff-line"><span class="lgc-diff-mark" aria-hidden="true">{l.kind}</span><span class="lgc-diff-text">{l.text}</span></div>
                {/if}
            {/each}
            {#if ready && diff.length > 0 && stats.added + stats.removed === 0}<p class="lgc-muted" data-testid="version-same">{t('No difference.')}</p>{/if}
        </div>
    </div>
</div>
{#if confirm}
    <ConfirmDialog open={asking} title={confirm.title} message={confirm.message} confirmLabel={confirm.label} testId={confirm.testId} onconfirm={act} onclose={() => (asking = false)} />
{/if}
