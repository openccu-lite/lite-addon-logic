<script lang="ts">
    // A device's picture: the WebUI's own, which the system serves and the addon hands on
    // (img/50/…, img/250/…); a neutral drawing for a type the system has no picture of, or when it
    // cannot be loaded. The box is the same either way.
    import type {Device} from './model.js';

    let {device, large = false}: {device: Device; large?: boolean} = $props();
    let failed = $state(false);
    const src = $derived(large ? device.picture : device.thumb);
</script>

<span class="dev-pic" class:dev-pic-large={large} data-testid="picture">
    {#if src && !failed}
        <img src={'img/' + src} alt="" loading="lazy" onerror={() => (failed = true)} />
    {:else}
        <svg viewBox="0 0 24 24" aria-hidden="true" data-testid="no-picture"
            ><rect
                x="5"
                y="3"
                width="14"
                height="18"
                rx="2"
                fill="none"
                stroke="currentColor"
                stroke-width="1.5"
            /><circle cx="12" cy="15" r="2" fill="currentColor" /><path
                d="M9 7h6"
                stroke="currentColor"
                stroke-width="1.5"
            /></svg
        >
    {/if}
</span>
