<script lang="ts">
    // The assistant's memory notes in Settings: what it keeps about this installation for later
    // conversations, each one editable and deletable, and "delete all". A note it wrote after
    // reading the person's data says so: such text could have come from a name or a value. The
    // rows keep their size whether a note is shown or edited.
    import {t} from 'occulite-ui/i18n';

    import ConfirmDialog from './ConfirmDialog.svelte';
    import HelpLink from './HelpLink.svelte';
    import {ApiError, del, get, put} from './api.js';
    import {errorText, type Note} from './assistant.js';

    let notes = $state<Note[]>([]);
    let max = $state(40);
    let maxLength = $state(300);
    let available = $state(false);
    let editing = $state('');
    let draft = $state('');
    let busy = $state(false);
    let error = $state('');
    let asking = $state(false);

    const message = (e: unknown) => (e instanceof ApiError ? errorText(e.code, e.message) : (e as Error).message);

    async function load() {
        try {
            const out = await get<{notes: Note[]; max: number; max_length: number}>('api/v1/assistant/notes');
            notes = out.notes;
            max = out.max;
            maxLength = out.max_length;
            available = true;
        } catch {
            // a system that keeps no notes: the list is not shown
        }
    }
    $effect(() => {
        load();
    });

    function edit(n: Note) {
        editing = n.id;
        draft = n.text;
        error = '';
    }

    async function save(e: Event) {
        e.preventDefault();
        busy = true;
        try {
            const out = await put<{note: Note}>(`api/v1/assistant/notes/${editing}`, {text: draft});
            notes = notes.map((n) => (n.id === out.note.id ? out.note : n));
            editing = '';
            error = '';
        } catch (err) {
            error = message(err);
        } finally {
            busy = false;
        }
    }

    async function remove(id: string) {
        busy = true;
        try {
            await del(`api/v1/assistant/notes/${id}`);
            notes = notes.filter((n) => n.id !== id);
            error = '';
        } catch (err) {
            error = message(err);
        } finally {
            busy = false;
        }
    }

    async function clear() {
        asking = false;
        busy = true;
        try {
            await del('api/v1/assistant/notes');
            notes = [];
            editing = '';
            error = '';
        } catch (err) {
            error = message(err);
        } finally {
            busy = false;
        }
    }
</script>

{#if available}
    <div class="lgc-assistant-notes" data-testid="assistant-notes">
        <div class="lgc-section-head">
            <h3>{t('Notes of the assistant')}</h3>
            <HelpLink topic="assistant-notes" />
            <span class="lgc-spacer"></span>
            <span class="lgc-muted lgc-small" data-testid="assistant-notes-count">{t('{n} of {max}', {n: notes.length, max})}</span>
            <button class="hmm-button hmm-button-danger" disabled={busy || notes.length === 0} onclick={() => (asking = true)} data-testid="assistant-notes-clear">{t('Delete all')}</button>
        </div>
        {#if notes.length === 0}
            <p class="lgc-muted lgc-small" data-testid="assistant-notes-empty">{t('The assistant keeps no notes yet. It writes one when something will help again, and says so in the conversation.')}</p>
        {/if}
        {#each notes as n (n.id)}
            <div class="lgc-assistant-noterow" data-testid="assistant-noterow" data-id={n.id}>
                {#if editing === n.id}
                    <form class="lgc-assistant-noteedit" onsubmit={save}>
                        <input class="hmm-input" maxlength={maxLength} bind:value={draft} aria-label={t('Note')} data-testid="assistant-note-input" />
                        <button class="hmm-button lgc-primary" type="submit" disabled={busy} data-testid="assistant-note-save">{t('Save')}</button>
                        <button class="hmm-button" type="button" onclick={() => (editing = '')} data-testid="assistant-note-cancel">{t('Cancel')}</button>
                    </form>
                {:else}
                    <span class="lgc-assistant-notetext">
                        <span class="lgc-cut" title={n.text} data-testid="assistant-note-text">{n.text}</span>
                        <span class="lgc-muted lgc-small lgc-cut" data-testid="assistant-note-by">
                            {n.by === 'person' ? t('written or changed by you') : n.after_data ? t('by the assistant, after it had read your data') : t('by the assistant')}
                        </span>
                    </span>
                    <button class="hmm-button" disabled={busy} onclick={() => edit(n)} data-testid="assistant-note-edit">{t('Edit')}</button>
                    <button class="hmm-button" disabled={busy} onclick={() => remove(n.id)} data-testid="assistant-note-delete">{t('Delete')}</button>
                {/if}
            </div>
        {/each}
        <p class="lgc-settings-message lgc-cut" role="status" data-testid="assistant-notes-message">
            {#if error}<span class="lgc-bad" title={error}>{error}</span>{:else}&nbsp;{/if}
        </p>
    </div>
{/if}
<ConfirmDialog
    open={asking}
    title={t('Delete all notes?')}
    message={t('The assistant starts again without notes about this installation.')}
    confirmLabel={t('Delete all')}
    danger
    testId="confirm-notes-clear"
    onconfirm={clear}
    onclose={() => (asking = false)}
/>
