<script lang="ts">
    // Geräte-Firmware (plan §9.5, mockup 4; D-8): every device's firmware in one table with its
    // state in plain words in a pill of one width, the version the system offers (or eQ-3's newer
    // one), and what the user has to do. Select many and "Ausgewählte aktualisieren": the daemon
    // runs them one after another and waits while the radio is busy, so the batch goes on with the
    // tab closed. The states follow the system's events (the device model); the system's own
    // firmware state - eQ-3's versions, the transfers - is read when the page opens, and the batch
    // while it runs.
    import {onMount} from 'svelte';
    import {t} from 'occulite-ui/i18n';

    import {del, get, message, post} from '../api.js';
    import DevicePicture from './DevicePicture.svelte';
    import {
        availableOf,
        batchRuns,
        firmwareDevices,
        FW_FILTERS,
        fwFilter,
        hasUpdate,
        hint,
        isRunning,
        itemsById,
        pill,
        startable,
        type FwDevice,
        type FwFilter,
        type Status,
    } from './firmware.js';
    import HelpLink from '../HelpLink.svelte';
    import {displayName, familyOf, type View} from './model.js';
    import {deviceHash} from './route.js';

    let {view, backHref}: {view: View; backHref: string} = $props();

    let status = $state<Status | null>(null);
    let error = $state('');
    let busy = $state(false);
    let filter = $state<FwFilter | null>(null);
    let selected = $state<Record<string, boolean>>({});

    const devices = $derived(firmwareDevices(view.devices as FwDevice[]));
    const items = $derived(itemsById(status?.batch ?? []));
    const info = (id: string) => status?.devices[id];
    const counts = $derived({
        update: devices.filter((d) => hasUpdate(d, info(d.id))).length,
        running: devices.filter((d) => isRunning(d, info(d.id), items.get(d.id))).length,
        all: devices.length,
    });
    // the first chip with devices, until the user picks one
    const active = $derived<FwFilter>(filter ?? (counts.update > 0 ? 'update' : 'all'));
    const shown = $derived(fwFilter(devices, active, status));
    const canStart = (d: FwDevice) =>
        !d.stale && startable(d, info(d.id)) && !(items.get(d.id) && batchRuns([items.get(d.id)!]));
    const chosen = $derived(devices.filter((d) => selected[d.id] && canStart(d)));
    const choosable = $derived(shown.filter(canStart));
    const allChosen = $derived(choosable.length > 0 && choosable.every((d) => selected[d.id]));
    const running = $derived(batchRuns(status?.batch ?? []));

    async function load(fresh = false) {
        try {
            status = await get<Status>(`api/v1/firmware${fresh ? '?fresh=1' : ''}`);
            error = '';
        } catch (e) {
            error = message(e);
        }
    }

    async function update(ids: string[]) {
        if (busy || ids.length === 0) return;
        busy = true;
        try {
            status = await post<Status>('api/v1/firmware/update', {ids});
            selected = {};
            error = '';
        } catch (e) {
            error = message(e);
        } finally {
            busy = false;
        }
    }

    async function cancel() {
        try {
            status = await del<Status>('api/v1/firmware/update');
        } catch (e) {
            error = message(e);
        }
    }

    // the batch is followed while it runs; the devices' own states come with the model's events
    onMount(() => {
        void load(true);
        const timer = setInterval(() => {
            if (running) void load();
        }, 2000);
        return () => clearInterval(timer);
    });

    const chipLabel = (f: FwFilter) =>
        f === 'update' ? t('Update available') : f === 'running' ? t('Running') : t('All');
</script>

<section class="dev-section" data-testid="firmware" data-ready={status ? '' : undefined}>
    <nav class="dev-crumbs">
        <a href={backHref} data-testid="back">{t('Devices')}</a> <span aria-hidden="true">›</span>
        <span>{t('Device firmware')}</span>
    </nav>
    <div class="dev-bar">
        <h1 class="dev-title">{t('Device firmware')} <HelpLink topic="device-firmware" /></h1>
    </div>
    <div class="dev-filters">
        <div class="dev-chips" role="group" aria-label={t('Filter')}>
            {#each FW_FILTERS as f (f)}
                <button
                    type="button"
                    class="dev-chip"
                    class:dev-chip-on={active === f}
                    aria-pressed={active === f}
                    onclick={() => (filter = f)}
                    data-testid="fw-chip-{f}"
                >
                    <span>{chipLabel(f)}</span><span class="dev-count" data-testid="fw-count-{f}">{counts[f]}</span>
                </button>
            {/each}
        </div>
        <div class="dev-fw-actions">
            <span class="dev-fw-count dev-muted" data-testid="fw-selected"
                >{chosen.length > 0 ? t('{n} selected', {n: chosen.length}) : ''}</span
            >
            <button
                type="button"
                class="hmm-button hmm-button-primary"
                disabled={busy || chosen.length === 0}
                onclick={() => update(chosen.map((d) => d.id))}
                data-testid="fw-update-selected">{t('Update selected')}</button
            >
            {#if running}
                <button type="button" class="hmm-button" onclick={cancel} data-testid="fw-cancel"
                    >{t('Empty the queue')}</button
                >
            {/if}
        </div>
    </div>
    {#if status && !status.system_error}
        <p class="dev-notice dev-fw-source" data-testid="fw-source">
            {status.fetch
                ? t('The system downloads new device firmware itself.')
                : t('The system does not download device firmware from eQ-3.')}
            <a href="/system/updates#device-firmware" target="_top" data-testid="fw-updates-link"
                >{t('Settings on the system page "Updates"')}</a
            >
        </p>
    {/if}
    {#if status?.system_error}
        <p class="dev-banner" role="alert" data-testid="fw-system-error">
            {t('The firmware state of the system could not be read: {error}', {error: status.system_error})}
        </p>
    {/if}
    {#if status?.busy}
        <p class="dev-banner" role="status" data-testid="fw-busy">
            {t('The radio of {family} is busy: the next update starts when it is free again.', {
                family: familyOf(status.busy_interface ?? '', t),
            })}
        </p>
    {/if}
    {#if error}
        <p class="dev-banner" role="alert" data-testid="fw-error">{error}</p>
    {/if}
    {#if shown.length === 0}
        <p class="dev-muted" data-testid="fw-empty">
            {active === 'running'
                ? t('No update is running.')
                : active === 'update'
                  ? t('Every device is up to date.')
                  : t('No device has been taught in yet.')}
        </p>
    {:else}
        <table class="dev-table dev-fw-table" data-testid="fw-table">
            <thead>
                <tr>
                    <th class="dev-col-check"
                        ><input
                            type="checkbox"
                            aria-label={t('Select all shown')}
                            checked={allChosen}
                            disabled={choosable.length === 0}
                            onchange={(e) => {
                                const on = (e.currentTarget as HTMLInputElement).checked;
                                for (const d of choosable) selected[d.id] = on;
                            }}
                            data-testid="fw-select-all"
                        /></th
                    >
                    <th class="dev-col-pic"><span class="dev-sr">{t('Picture')}</span></th>
                    <th class="dev-col-name">{t('Name')}</th>
                    <th class="dev-col-type">{t('Type description')}</th>
                    <th class="dev-col-fw">{t('Firmware')}</th>
                    <th class="dev-col-fw">{t('Available')}</th>
                    <th class="dev-col-state">{t('Status')}</th>
                    <th class="dev-col-action"><span class="dev-sr">{t('Action')}</span></th>
                </tr>
            </thead>
            <tbody>
                {#each shown as d (d.id)}
                    {@const item = items.get(d.id)}
                    {@const p = pill(d, info(d.id), item, t)}
                    {@const h = hint(d, info(d.id), item, t)}
                    {@const avail = availableOf(d, info(d.id))}
                    <tr data-testid="fw-row" data-id={d.id} class:dev-stale={d.stale}>
                        <td class="dev-col-check"
                            ><input
                                type="checkbox"
                                aria-label={t('Select {name}', {name: displayName(d)})}
                                disabled={!canStart(d)}
                                checked={!!selected[d.id] && canStart(d)}
                                onchange={(e) => (selected[d.id] = (e.currentTarget as HTMLInputElement).checked)}
                                data-testid="fw-check"
                            /></td
                        >
                        <td class="dev-col-pic"><DevicePicture device={d} /></td>
                        <td class="dev-col-name">
                            <a class="dev-name" href={deviceHash(d.id)} title={displayName(d)} data-testid="fw-name"
                                >{displayName(d)}</a
                            >
                            <span class="dev-desc dev-fw-hint" title={h} data-testid="fw-hint">{h}</span>
                            <span class="dev-phone-sub"
                                >{[d.type, d.firmware, avail ? `→ ${avail}` : ''].filter(Boolean).join(' · ')}</span
                            >
                        </td>
                        <td class="dev-col-type" title={d.type}>{d.type}</td>
                        <td class="dev-col-fw" data-testid="fw-version">{d.firmware}</td>
                        <td class="dev-col-fw" data-testid="fw-available">{avail || '–'}</td>
                        <td class="dev-col-state"
                            ><span
                                class="dev-pill dev-pill-{p.tone}"
                                title={p.key}
                                data-testid="fw-state"
                                data-tone={p.tone}
                                ><span class="dev-dot" aria-hidden="true"></span><span class="dev-pill-text"
                                    >{p.key}</span
                                ></span
                            ></td
                        >
                        <td class="dev-col-action">
                            <button
                                type="button"
                                class="hmm-button dev-set"
                                disabled={busy || !canStart(d)}
                                onclick={() => update([d.id])}
                                data-testid="fw-update">{t('Update')}</button
                            >
                        </td>
                    </tr>
                {/each}
            </tbody>
        </table>
    {/if}
</section>
