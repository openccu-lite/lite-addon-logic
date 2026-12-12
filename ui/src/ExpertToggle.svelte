<script lang="ts">
    // The expert view's switch, on the pages it changes: the direct links (the list, a link, a new
    // link, an output) and the devices (the list, a device). One choice for the whole page, kept
    // with the user account (prefs.svelte.ts) - the button only flips it. Pressed or not, it keeps
    // its box: the mark's place is reserved.
    import {t} from 'occulite-ui/i18n';

    import {setExpert, userPrefs} from './prefs.svelte.js';

    /** What the expert view adds on this page, for the tooltip. */
    let {about = ''}: {about?: string} = $props();
    const kept = $derived(userPrefs.kept === 'account' ? t('Kept with your user account: it follows you to every browser.') : t('This session has no user account: the switch is kept in this browser.'));
</script>

<button type="button" class="hmm-button lgc-expert-toggle" aria-pressed={userPrefs.expert} onclick={() => void setExpert(!userPrefs.expert)} title={[about, kept].filter(Boolean).join(' ')} data-testid="expert-toggle" data-kept={userPrefs.kept}>
    <span class="lgc-expert-mark" aria-hidden="true">{userPrefs.expert ? '✓' : ''}</span>{t('Expert view')}
</button>
