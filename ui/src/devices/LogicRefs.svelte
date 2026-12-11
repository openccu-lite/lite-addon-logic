<script lang="ts">
    // Logic's own references to a device on its page: the device helpers that count its channels'
    // readings, and the system variables assigned to its channels (the CCU's "Kanalzuordnung"),
    // each under its channel with its current value and a link to the variable. Nothing is shown
    // for a device Logic has neither for.
    import {t} from 'occulite-ui/i18n';

    import HelpLink from '../HelpLink.svelte';
    import {kindNoun} from '../helpers.js';
    import {valueText} from '../model.js';
    import type {Device} from './model.js';
    import {byDevice, refsOf, variableHash, variablesByChannel, type Refs} from './refs.js';

    let {device, refs}: {device: Device; refs: Refs | null} = $props();

    const mine = $derived(refsOf(byDevice(refs), device.id));
    const channelLabel = (channel: string) => {
        const address = channel.slice(device.interface.length + 1);
        const ch = device.channel_list.find((c) => c.address === address);
        if (!address.includes(':')) return t('Device');
        const n = address.split(':')[1] ?? '';
        return ch?.name ? `${t('Channel {n}', {n})} · ${ch.name}` : t('Channel {n}', {n});
    };
</script>

{#if mine.helpers.length > 0 || mine.variables.length > 0}
    <section class="dev-refs" data-testid="device-refs">
        {#if mine.helpers.length > 0}
            <h2 class="dev-set-section">{t('Device helpers')} <HelpLink topic="helpers" /></h2>
            <ul class="dev-refs-list">
                {#each mine.helpers as h (h.kind + h.channel)}
                    <li data-testid="device-helper">
                        <a href={variableHash(h.variable)}>{h.name}</a>
                        <span class="dev-muted">· {kindNoun(h.kind)} · {channelLabel(h.channel)}</span>
                        {#if h.off}<span class="dev-muted">· {t('off')}</span>{/if}
                    </li>
                {/each}
            </ul>
        {/if}
        {#if mine.variables.length > 0}
            <h2 class="dev-set-section">{t('System variables of the channels')} <HelpLink topic="variables" /></h2>
            {#each variablesByChannel(mine.variables) as [channel, vars] (channel)}
                <h3 class="dev-refs-channel" data-testid="device-var-channel">{channelLabel(channel)}</h3>
                <ul class="dev-refs-list">
                    {#each vars as v (v.def.key)}
                        <li data-testid="device-variable">
                            <a href={variableHash(v.def.key)}>{v.def.name}</a>
                            <span class="dev-refs-value" data-testid="device-variable-value">{valueText(v.def, v.value)}</span>
                        </li>
                    {/each}
                </ul>
            {/each}
        {/if}
    </section>
{/if}
