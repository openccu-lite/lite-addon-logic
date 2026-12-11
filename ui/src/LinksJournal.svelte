<script lang="ts">
    // The link journal: who changed which link when, and what it was before and after - every
    // change made through Logic. The links themselves are what the devices' interfaces hold.
    import {i18n, t} from 'occulite-ui/i18n';

    import {get} from './api.js';
    import {journalAction, journalChange, journalNote, journalSubject, journalTime, type JournalEntry} from './link-edit.js';

    let {
        iface = '',
        sender = '',
        receiver = '',
        limit = 100,
        tick = 0,
        compact = false,
    }: {iface?: string; sender?: string; receiver?: string; limit?: number; tick?: number; compact?: boolean} = $props();

    let entries = $state<JournalEntry[] | null>(null);
    let error = $state('');
    $effect(() => {
        void tick;
        const p = new URLSearchParams();
        if (iface) p.set('iface', iface);
        if (sender) p.set('sender', sender);
        if (receiver) p.set('receiver', receiver);
        p.set('limit', String(limit));
        get<{entries: JournalEntry[]}>('api/v1/links/journal?' + p.toString()).then(
            (r) => {
                entries = r.entries;
                error = '';
            },
            (e: Error) => (error = e.message),
        );
    });
</script>

{#if error}
    <p class="lgc-error" role="alert">{error}</p>
{:else if !entries}
    <p class="lgc-muted">{t('Loading…')}</p>
{:else if entries.length === 0}
    <p class="lgc-muted" data-testid="journal-empty">{compact ? t('No changes made through Logic yet.') : t('No link has been changed through Logic yet.')}</p>
{:else}
    <ul class="lgc-journal" data-testid="journal">
        {#each entries as e, i (e.at + i)}
            <li class="lgc-journal-entry" data-testid="journal-entry" data-action={e.action} data-status={e.status ?? ''}>
                <span class="lgc-muted lgc-small lgc-journal-time">{journalTime(e.at, i18n.language)}</span>
                <span class="lgc-journal-what">
                    {#if !compact}<strong class="lgc-cut" title={journalSubject(e)}>{journalSubject(e)}</strong>{/if}
                    <span class={e.status === 'failed' ? 'lgc-bad' : ''}>{journalAction(e)}</span>
                    {#if e.user}<span class="lgc-muted">· {e.user}</span>{/if}
                </span>
                {#if journalChange(e, i18n.language) || journalNote(e)}
                    <span class="lgc-small lgc-journal-change" data-testid="journal-change">{journalChange(e, i18n.language)}{#if journalNote(e)}{journalChange(e, i18n.language) ? ' · ' : ''}<span class="lgc-muted" data-testid="journal-note">{journalNote(e)}</span>{/if}</span>
                {/if}
            </li>
        {/each}
    </ul>
{/if}
