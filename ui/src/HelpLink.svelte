<script lang="ts">
    // The ?-icon after the heading it explains: the kit's HelpLink (one size, 20 px drawn, a 24 px
    // target with a mouse and 40 px under a finger), opening the guide's section about it in the
    // page's language, in a new tab. The anchors are the same in both languages
    // (docs/de/handbuch.md, docs/en/guide.md); a test holds every anchor used here to the guide.
    import {HelpLink} from 'occulite-ui';
    import {i18n, t} from 'occulite-ui/i18n';

    import {docUrl} from './help.js';

    let {topic}: {topic: string} = $props();
</script>

<HelpLink href={docUrl(i18n.language, topic)} label={t('Open the guide')} testId="help-{topic}" />
