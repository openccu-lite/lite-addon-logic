<script lang="ts">
    // The versions of a program or a variable: every history entry that changed its file, what
    // an entry changed or how it differs from now, line by line - and the way back to it.
    import {Dialog} from 'occulite-ui';
    import {t} from 'occulite-ui/i18n';

    import HelpLink from './HelpLink.svelte';
    import VersionCompare from './VersionCompare.svelte';
    import {post} from './api.js';

    let {kind, key, name, onclose, onrestored}: {kind: 'programs' | 'variables'; key: string; name: string; onclose: () => void; onrestored: () => void} = $props();

    async function restore(hash: string) {
        await post(`api/v1/${kind}/${key}/versions/${hash}/restore`);
        onrestored();
    }
</script>

<Dialog open title={t('Versions: {name}', {name})} width="64rem" height="38rem" {onclose} testId="versions-dialog">
    <p class="lgc-muted lgc-small">{t('Every save is a version. A version can be compared and brought back; bringing one back is a new version, nothing is lost.')} <HelpLink topic="versions" /></p>
    <VersionCompare {kind} {key} nowLabel={t('from this version to now')} actionLabel={t('Restore this version')} sameTitle={t('This version is what is there now.')} onaction={restore}
        confirm={{title: t('Restore this version?'), message: t('{name} becomes what it was in this version. What is there now stays in the history.', {name}), label: t('Restore'), testId: 'confirm-restore'}} />
    {#snippet buttons()}
        <button class="hmm-button" onclick={onclose} data-testid="versions-close">{t('Close')}</button>
    {/snippet}
</Dialog>
