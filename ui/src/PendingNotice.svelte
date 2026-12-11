<script lang="ts">
    // Config pending where Logic writes (task 98): homematic-device-config's shared notice, fed with
    // each device's live CONFIG_PENDING (pending-watch). It shows once a device is seen pending -
    // or at once for the devices the page already knows to be - and names every such device with
    // what to do; a device that took its data says "transmitted" in the same box until the page
    // is left.
    import ConfigPendingNotice from 'homematic-device-config/svelte/ConfigPendingNotice';
    import type {ConfigPendingDevice} from 'homematic-device-config/svelte';

    import HelpLink from './HelpLink.svelte';
    import {deviceKey, guidanceOf, pendingStates, watchPending} from './pending-watch.svelte.js';

    let {
        iface,
        devices,
        known = [],
        names = {},
        testId = 'pending-notice',
    }: {
        /** The interface of the devices. */
        iface: string;
        /** The devices (or channels) involved: sender and receiver, an output and its senders. */
        devices: readonly string[];
        /** Devices already known to be pending (the list's read): shown before the first answer. */
        known?: readonly string[];
        /** Names by device address where the page has better ones than the system's. */
        names?: Record<string, string>;
        testId?: string;
    } = $props();

    const keys = $derived([...new Set(devices.filter(Boolean).map((d) => deviceKey(iface, d)))]);
    $effect(() => watchPending(keys));

    // the devices seen pending while this is shown, in the order they are given
    let seen = $state<Record<string, boolean>>({});
    $effect(() => {
        for (const k of known) seen[deviceKey(iface, k)] = true;
    });
    $effect(() => {
        for (const k of keys) if (pendingStates[k]?.pending && !seen[k]) seen[k] = true;
    });

    const rows = $derived(
        keys
            .filter((k) => seen[k])
            .map((k): ConfigPendingDevice => {
                const s = pendingStates[k];
                const address = k.slice(iface.length + 1);
                const name = names[address] || s?.name || address;
                if (!s) return {address, name, pending: true};
                return {address, name, pending: s.pending, guidance: guidanceOf(s)};
            }),
    );
    const phase = $derived(rows.some((r) => r.pending) ? 'pending' : 'done');
</script>

{#if rows.length > 0}
    <div class="lgc-pending-notice" data-testid={testId} data-state={phase}>
        <div class="lgc-pending-box"><ConfigPendingNotice devices={rows} names={true} /></div>
        <HelpLink topic="links-pending" />
    </div>
{/if}

<style>
    .lgc-pending-notice {
        display: flex;
        align-items: flex-start;
        gap: 0.5rem;
        margin: 0.5rem 0;
    }
    .lgc-pending-box {
        flex: 1;
        min-width: 0;
    }
</style>
