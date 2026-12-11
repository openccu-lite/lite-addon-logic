<script lang="ts">
    // A device's direct links on its page, read-only: the links area edits them, so each one
    // leads into its editor (`#/links/<interface>/<sender>/<receiver>`) and the heading into the
    // link list filtered to the device (`#/links?device=…`). Read from the links' own model
    // (GET api/v1/links?device=), with the names and the profile's words it has; the device's own
    // internal links only the expert mode shows.
    import {t} from 'occulite-ui/i18n';

    import {get, message} from '../api.js';
    import HelpLink from '../HelpLink.svelte';
    import type {LinkList, LinkRow} from '../links.js';
    import {routeHash} from '../route.js';
    import type {Device} from './model.js';

    let {device, expert = false}: {device: Device; expert?: boolean} = $props();

    let links = $state<LinkRow[] | null>(null);
    let error = $state('');
    const key = $derived(`${device.interface}/${device.address}`);
    $effect(() => {
        const k = key;
        links = null;
        error = '';
        get<LinkList>(`api/v1/links?device=${encodeURIComponent(k)}`).then(
            (r) => (links = r.links),
            (e: unknown) => (error = message(e)),
        );
    });
    const shown = $derived((links ?? []).filter((l) => expert || !l.internal));
    const listHash = $derived(`#/links?${new URLSearchParams({device: key}).toString()}`);
    const linkHash = (l: LinkRow) => routeHash({tab: 'links', item: [l.interface, l.sender.address, l.receiver.address].join('/')});
    const endName = (e: LinkRow['sender']) => e.name || e.address;
    const text = (l: LinkRow) => {
        const plain = `${endName(l.sender)} → ${endName(l.receiver)}`;
        return l.name ? `${l.name} (${plain})` : plain;
    };
</script>

<section class="dev-links" data-testid="device-links" data-loaded={links !== null || error ? '' : undefined}>
    <div class="dev-links-head">
        <h2 class="dev-set-section">{t('Direct device connections')} <HelpLink topic="links" /></h2>
        <span class="dev-links-action">
            <a class="hmm-button" href={listHash} data-testid="device-links-logic">{t('Show in the links')}</a>
        </span>
    </div>
    {#if error}
        <p class="dev-banner" data-testid="device-links-error">
            {t('The direct device connections could not be read: {error}', {error})}
        </p>
    {:else if links === null}
        <p class="dev-muted">{t('Loading…')}</p>
    {:else if shown.length === 0}
        <p class="dev-muted" data-testid="device-links-none">{t('The device has no direct device connections.')}</p>
    {:else}
        <ul class="dev-links-list">
            {#each shown as l (l.sender.address + '>' + l.receiver.address)}
                <li data-testid="device-link">
                    <a href={linkHash(l)}>{text(l)}</a>
                    {#if l.summary}<span class="dev-muted"> · {l.summary}</span>{/if}
                    {#if l.internal}<span class="dev-expert-badge">{t('Expert')}</span>{/if}
                </li>
            {/each}
        </ul>
    {/if}
</section>
