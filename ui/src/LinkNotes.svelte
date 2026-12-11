<script lang="ts" module>
    /** The box of the "waiting for device" badge: it keeps it when it turns into "transmitted". */
    export const PENDING_WIDTH = '9rem';
</script>

<script lang="ts">
    // A link's notes as the kit's badges (task 106): a state in colour (not readable, waiting for
    // device / transmitted, expert), a label in grey (internal, central); "also: n programs" is a
    // link to the program (or to the link's page, which names them all). Every badge says what it
    // means as its tooltip; the list's legend says it once more for a phone.
    import {Badge} from 'occulite-ui';

    import {linkMarks, type LinkRow} from './links.js';
    import {marksTitle, type Mark} from './model.js';
    import {pendingStates} from './pending-watch.svelte.js';

    let {row, onprograms}: {row: LinkRow; onprograms?: (row: LinkRow) => void} = $props();

    const marks = $derived(linkMarks(row, pendingStates));
    const tone = (m: Mark) => (m.kind === 'bad' ? 'error' : m.kind === 'warn' ? 'attention' : m.kind === 'ok' ? 'ok' : m.kind === 'lgc-pill-expert' ? 'info' : undefined);
</script>

<span class="lgc-link-notes" title={marksTitle(marks)} data-testid="marks">
    {#each marks as m (m.id)}
        {#if m.id === 'program' && onprograms}
            <button class="lgc-linkbutton lgc-small lgc-cut" onclick={(e) => { e.stopPropagation(); onprograms(row); }} title={m.title} data-testid="flag-program">{m.label}</button>
        {:else}
            {@const tn = tone(m)}
            <Badge kind={tn ? 'status' : 'tag'} tone={tn} label={m.label} title={m.title} width={m.id === 'pending' ? PENDING_WIDTH : undefined} testId={'flag-' + m.id} />
        {/if}
    {/each}
</span>
