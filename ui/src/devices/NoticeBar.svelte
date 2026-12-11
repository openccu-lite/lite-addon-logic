<script lang="ts" module>
    /** A notice of the page's last write: its text and, when it can be undone, the undo's id. */
    export interface Notice {
        text: string;
        undo?: string;
        error?: boolean;
    }
</script>

<script lang="ts">
    // The notice that confirms a write, with "Rückgängig" while the write can be undone (plan §6
    // flow 12): the daemon keeps the undo under the id its answer gave.
    import {t} from 'occulite-ui/i18n';

    import {message, post} from '../api.js';

    let {notice = $bindable()}: {notice: Notice | null} = $props();

    async function undo(id: string) {
        try {
            await post(`api/v1/devices/undo/${encodeURIComponent(id)}`);
            notice = {text: t('dev.Undone.')};
        } catch (e) {
            notice = {text: t('It could not be undone: {error}', {error: message(e)}), error: true};
        }
    }
</script>

{#if notice}
    <p class="dev-notice dev-notice-row" class:dev-notice-error={notice.error} role="status" data-testid="notice">
        <span>{notice.text}</span>
        {#if notice.undo}{@const id = notice.undo}<button
                type="button"
                class="hmm-button"
                onclick={() => undo(id)}
                data-testid="notice-undo">{t('Undo')}</button
            >{/if}
        <button
            type="button"
            class="dev-close"
            aria-label={t('Close')}
            onclick={() => (notice = null)}
            data-testid="notice-close">×</button
        >
    </p>
{/if}
