<script lang="ts">
    // What became of a plan, per receiver: set up, waits for the device, failed. One block that is
    // always there while something was applied, so the editor does not jump.
    import {t} from 'occulite-ui/i18n';

    import {resultLines, resultText, type PlanResult} from './link-edit.js';

    let {result, names = {}}: {result: PlanResult; names?: Record<string, string>} = $props();
    const lines = $derived(resultLines(result));
</script>

<div class={'lgc-link-results ' + (result.status === 'failed' ? 'lgc-warning' : 'lgc-notice')} role="status" data-testid="link-results" data-status={result.status}>
    <p>{resultText(result)}</p>
    {#if lines.length > 1 || result.status !== 'done'}
        <ul>
            {#each lines as l (l.receiver)}
                <li data-testid="link-result" data-status={l.status}><strong>{names[l.receiver] ?? l.receiver}</strong>: {l.text}</li>
            {/each}
        </ul>
    {/if}
    {#if result.status === 'pending'}<p class="lgc-muted lgc-small">{t('The rest is sent when the device has taken the link; the list marks it until then.')}</p>{/if}
</div>
