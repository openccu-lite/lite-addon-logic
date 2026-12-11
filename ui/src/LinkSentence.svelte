<script lang="ts">
    // What a link does in one line, "Treppenhauslicht, 3 min": the profile, then its main values,
    // cut with the whole sentence as tooltip. The same markup as homematic-device-config's
    // LinkSummary, kept here because importing that package's component index puts all of its
    // forms into the page's bundle; the forms come with the link view, loaded on demand.
    import type {SummaryParts} from './links.js';

    let {view}: {view: {summary: string; summaryParts: SummaryParts; custom: boolean}} = $props();
</script>

<span class="hdc-summary" class:hdc-summary-custom={view.custom} title={view.summary}>
    <span class="hdc-summary-profile">{view.summaryParts.profile}</span>{#each view.summaryParts.values as value, index (index)}<span class="hdc-summary-value">, {value}</span>{/each}
</span>

<style>
    .hdc-summary {
        display: inline-block;
        max-width: 100%;
        overflow: hidden;
        text-overflow: ellipsis;
        white-space: nowrap;
        vertical-align: bottom;
        color: var(--hmm-fg);
    }
    .hdc-summary-custom .hdc-summary-profile {
        font-style: italic;
    }
    .hdc-summary-value {
        color: var(--hmm-fg-muted);
    }
</style>
