<script lang="ts">
    // A device's picture: the WebUI's own, which the system serves and the addon hands on
    // (img/250/…, img/50/… where the system has only the small one). The system's pictures are
    // line drawings on white, some with a transparent ground and some with an opaque one: the
    // kit's LineArtImage shows both cut out, dark lines in light and light lines in dark. A
    // neutral drawing for a type the system has no picture of, or when it cannot be loaded. The
    // box is the same either way: 36 pixels in a row, 120 on a device's page.
    import {LineArtImage} from 'occulite-ui';

    import type {Device} from './model.js';

    let {device, large = false}: {device: Device; large?: boolean} = $props();
    // (the large file in a row too: the small one is 50 pixels, coarse on a dense screen)
    const src = $derived(device.picture ?? device.thumb);
</script>

<span class="dev-pic" class:dev-pic-large={large} data-testid="picture">
    <LineArtImage src={src ? 'img/' + src : undefined} size={large ? 120 : 36} label={device.type} loading={large ? 'eager' : 'lazy'}>
        {#snippet fallback()}
            <svg viewBox="0 0 24 24" aria-hidden="true" data-testid="no-picture"
                ><rect x="5" y="3" width="14" height="18" rx="2" fill="none" stroke="currentColor" stroke-width="1.5" /><circle
                    cx="12"
                    cy="15"
                    r="2"
                    fill="currentColor"
                /><path d="M9 7h6" stroke="currentColor" stroke-width="1.5" /></svg
            >
        {/snippet}
    </LineArtImage>
</span>
