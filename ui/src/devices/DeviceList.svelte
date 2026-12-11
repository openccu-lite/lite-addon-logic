<script lang="ts">
    // The devices (plan §5.2, mockups 1 and 1b; D-5, D-11): every device of every radio and wired
    // interface and the groups in one table, or grouped by room. One search over name, type,
    // serial number, description, room and function; the chips Alle, Posteingang,
    // Servicemeldungen, Update verfügbar with their counts; a room and a function to narrow to.
    // Everything it shows is in the address. A part of the system that is down is a notice, its
    // devices stay listed from the last reading, greyed. A row marks what Logic keeps for the
    // device: a device helper (named in the tooltip, a link to it) and the system variables
    // assigned to its channels (their number). "Teach-in devices" opens the teach-in dialog over
    // the list (`#/devices/teach-in`).
    import {onMount, tick} from 'svelte';
    import {i18n, t} from 'occulite-ui/i18n';

    import DevicePicture from './DevicePicture.svelte';
    import HelpLink from '../HelpLink.svelte';
    import InboxSection from './InboxSection.svelte';
    import NoticeBar, {type Notice} from './NoticeBar.svelte';
    import StatePill from './StatePill.svelte';
    import {
        byRoom,
        counts,
        descriptionOf,
        displayName,
        downFamilies,
        listed,
        nodeName,
        select,
        type Device,
        type Filter,
        type View,
    } from './model.js';
    import {byDevice, helperTitle, refsOf, variableHash, type Refs} from './refs.js';
    import TeachInDialog from './TeachInDialog.svelte';
    import {deviceHash, FIRMWARE_HASH, GROUPS_HASH, listHash, TAXONOMY_HASH, teachInHash, type Route} from './route.js';
    import {message, post} from '../api.js';
    import {inboxOf} from './inbox.js';
    import {isSearchKey} from './keys.js';

    let {
        view,
        route,
        navigate,
        expert = false,
        notice = $bindable(null),
        refs = null,
    }: {
        view: View;
        route: Route;
        navigate: (r: Route, push?: boolean) => void;
        expert?: boolean;
        notice?: Notice | null;
        refs?: Refs | null;
    } = $props();
    const logic = $derived(byDevice(refs));

    const lang = $derived(i18n.language === 'de' ? 'de' : 'en');
    const shown = $derived(select(view, route.query, lang, expert));
    const count = $derived(counts(listed(view.devices, expert)));
    const down = $derived(downFamilies(view, t));
    const groups = $derived(byRoom(shown, view, lang, t));
    // the Posteingang on top while the list is not narrowed by a search, a room or a function
    const inbox = $derived(inboxOf(view.devices));
    const plain = $derived(
        !route.query.q &&
            !route.query.room &&
            !route.query.func &&
            (route.query.filter === 'all' || route.query.filter === 'inbox'),
    );

    // (notice: the last write's, with its undo, or a device page's that was left by a delete)

    // the selection for the bulk assignment (plan §6 flow 11): a room and a function for many
    // devices, and with them their channels
    let selected = $state<Record<string, boolean>>({});
    const chosen = $derived(listed(view.devices, expert).filter((d) => selected[d.id]));
    const KEEP = '*';
    let room = $state(KEEP);
    let func = $state(KEEP);
    let withChannels = $state(true);
    let assigning = $state(false);
    const allShown = $derived(shown.length > 0 && shown.every((d) => selected[d.id]));
    function selectAll(on: boolean) {
        for (const d of shown) selected[d.id] = on;
    }
    async function assign() {
        if (assigning || chosen.length === 0 || (room === KEEP && func === KEEP)) return;
        assigning = true;
        try {
            const res = await post<{undo: string}>('api/v1/devices/assign', {
                devices: chosen.map((d) => d.id),
                room: room === KEEP ? null : room,
                function: func === KEEP ? null : func,
                channels: withChannels,
            });
            const n = chosen.length;
            notice = {
                text:
                    n === 1
                        ? t('The assignment of one device has been changed.')
                        : t('The assignment of {n} devices has been changed.', {n}),
                undo: res.undo,
            };
            selected = {};
            room = KEEP;
            func = KEEP;
        } catch (e) {
            notice = {text: t('The assignment could not be changed: {error}', {error: message(e)}), error: true};
        } finally {
            assigning = false;
        }
    }

    // the keyboard (plan §5.4): "/" focuses the search; Enter in it opens the one device it found,
    // or moves to the first of several (Enter on a name opens it); Esc empties it
    let search = $state<HTMLInputElement | null>(null);
    let list = $state<HTMLElement | null>(null);
    onMount(() => {
        const onKey = (e: KeyboardEvent) => {
            if (!isSearchKey(e)) return;
            e.preventDefault();
            search?.focus();
            search?.select();
        };
        window.addEventListener('keydown', onKey);
        return () => window.removeEventListener('keydown', onKey);
    });
    async function searchKey(e: KeyboardEvent) {
        if (e.key === 'Escape' && route.query.q) {
            e.preventDefault();
            set({q: ''}, false);
        } else if (e.key === 'Enter' && !e.isComposing) {
            e.preventDefault();
            const [only] = shown;
            if (shown.length === 1 && only) {
                location.hash = deviceHash(only.id, route);
                return;
            }
            await tick();
            list?.querySelector<HTMLElement>('[data-testid="device-name"]')?.focus();
        }
    }

    function set(change: Partial<Route['query']>, push = true) {
        navigate({...route, query: {...route.query, ...change}}, push);
    }

    const chips = $derived<{id: Filter; label: string}[]>([
        {id: 'all', label: t('All')},
        {id: 'inbox', label: t('Inbox')},
        {id: 'service', label: t('Service messages')},
        {id: 'update', label: t('Update available')},
    ]);

    const transmitText = (m: Device['transmit_mode']) =>
        m === 'secured' ? t('Secured') : m === 'standard' ? t('Standard') : '';
    const names = (list: string[], nodes: View['rooms']) => list.map((id) => nodeName(nodes, id, lang)).join(', ');
</script>

{#snippet table(list: Device[], testId: string)}
    <table class="dev-table" data-testid={testId}>
        <thead>
            <tr>
                <th class="dev-col-check"
                    ><input
                        type="checkbox"
                        aria-label={t('Select all shown')}
                        checked={allShown}
                        onchange={(e) => selectAll((e.currentTarget as HTMLInputElement).checked)}
                        data-testid="select-all"
                    /></th
                >
                <th class="dev-col-pic"><span class="dev-sr">{t('Picture')}</span></th>
                <th class="dev-col-name">{t('Name')}</th>
                <th class="dev-col-type">{t('Type description')}</th>
                {#if expert}
                    <th class="dev-col-expert" data-testid="col-serial"
                        >{t('Serial number')} <span class="dev-expert-badge">{t('Expert')}</span></th
                    >
                    <th class="dev-col-expert" data-testid="col-interface"
                        >{t('dev.Interface')} <span class="dev-expert-badge">{t('Expert')}</span></th
                    >
                    <th class="dev-col-expert" data-testid="col-transmit"
                        >{t('Transmission mode')} <span class="dev-expert-badge">{t('Expert')}</span></th
                    >
                {/if}
                <th class="dev-col-room">{t('Room')}</th>
                <th class="dev-col-func">{t('dev.Function')}</th>
                <th class="dev-col-state">{t('Status')}</th>
                <th class="dev-col-action"><span class="dev-sr">{t('Action')}</span></th>
            </tr>
        </thead>
        <tbody>
            {#each list as d (d.id)}
                {@const desc = descriptionOf(d, lang)}
                {@const own = refsOf(logic, d.id)}
                <tr
                    data-testid="device-row"
                    data-id={d.id}
                    class:dev-stale={d.stale}
                    aria-disabled={d.stale ? 'true' : undefined}
                >
                    <td class="dev-col-check"
                        ><input
                            type="checkbox"
                            aria-label={t('Select {name}', {name: displayName(d)})}
                            checked={!!selected[d.id]}
                            onchange={(e) => (selected[d.id] = (e.currentTarget as HTMLInputElement).checked)}
                            data-testid="device-check"
                        /></td
                    >
                    <td class="dev-col-pic"><DevicePicture device={d} /></td>
                    <td class="dev-col-name">
                        <a
                            class="dev-name"
                            href={deviceHash(d.id, route)}
                            title={displayName(d)}
                            data-testid="device-name">{displayName(d)}</a
                        >
                        <span class="dev-desc" title={desc}>{desc}</span>
                        {#if own.helpers.length > 0 || own.variables.length > 0}
                            <span class="dev-marks">
                                {#if own.helpers.length > 0}
                                    <a
                                        class="dev-mark"
                                        href={variableHash(own.helpers[0]!.variable)}
                                        title={t('Device helper: {names}', {names: helperTitle(own.helpers)})}
                                        data-testid="helper-mark">{t('Helper')}</a
                                    >
                                {/if}
                                {#if own.variables.length > 0}
                                    <a
                                        class="dev-mark"
                                        href={deviceHash(d.id, route)}
                                        title={own.variables.map((v) => v.def.name).join('\n')}
                                        data-testid="variables-mark"
                                        >{t('{n} system variables assigned', {n: own.variables.length}, own.variables.length)}</a
                                    >
                                {/if}
                            </span>
                        {/if}
                        <span class="dev-phone-sub" data-testid="phone-sub"
                            >{[names(d.rooms, view.rooms), d.type].filter(Boolean).join(' · ')}</span
                        >
                    </td>
                    <td class="dev-col-type" title={d.type}>{d.type}</td>
                    {#if expert}
                        <td class="dev-col-expert" data-testid="device-serial">{d.address}</td>
                        <td class="dev-col-expert" data-testid="device-interface">{d.interface}</td>
                        <td class="dev-col-expert" data-testid="device-transmit">{transmitText(d.transmit_mode)}</td>
                    {/if}
                    <td class="dev-col-room" title={names(d.rooms, view.rooms)} data-testid="device-rooms"
                        >{names(d.rooms, view.rooms)}</td
                    >
                    <td class="dev-col-func" title={names(d.functions, view.functions)}
                        >{names(d.functions, view.functions)}</td
                    >
                    <td class="dev-col-state"><StatePill device={d} /></td>
                    <td class="dev-col-action"
                        ><a class="hmm-button dev-set" href={deviceHash(d.id, route)} data-testid="device-set"
                            >{t('dev.Set')}</a
                        ></td
                    >
                </tr>
            {/each}
        </tbody>
    </table>
{/snippet}

<section class="dev-section" data-testid="devices" bind:this={list}>
    <div class="dev-bar">
        <h1 class="dev-title">{t('Devices')} <HelpLink topic="devices" /></h1>
        <a class="hmm-button dev-taxonomy-link" href={TAXONOMY_HASH} data-testid="taxonomy-link"
            >{t('Rooms and functions')}</a
        >
        <a class="hmm-button dev-groups-link" href={GROUPS_HASH} data-testid="groups-link">{t('Groups')}</a>
        <a class="hmm-button dev-groups-link" href={FIRMWARE_HASH} data-testid="firmware-link">{t('Device firmware')}</a>
        <a class="hmm-button hmm-button-primary dev-teach-in" href={teachInHash(route)} data-testid="teach-in-open"
            >{t('Teach-in devices')}</a
        >
        <input
            class="hmm-input dev-search"
            type="search"
            placeholder={t('Search…')}
            aria-label={t('Search devices')}
            value={route.query.q}
            bind:this={search}
            aria-keyshortcuts="/"
            oninput={(e) => set({q: (e.currentTarget as HTMLInputElement).value}, false)}
            onkeydown={searchKey}
            data-testid="device-search"
        />
    </div>
    <div class="dev-filters">
        <div class="dev-chips" role="group" aria-label={t('Filter')}>
            {#each chips as c (c.id)}
                <button
                    type="button"
                    class="dev-chip"
                    class:dev-chip-on={route.query.filter === c.id}
                    aria-pressed={route.query.filter === c.id}
                    onclick={() => set({filter: c.id})}
                    data-testid="chip-{c.id}"
                >
                    <span>{c.label}</span><span class="dev-count" data-testid="count-{c.id}">{count[c.id]}</span>
                </button>
            {/each}
            <HelpLink topic="device-states" />
        </div>
        <div class="dev-selects">
            <select
                class="hmm-input dev-select"
                aria-label={t('Room')}
                value={route.query.room}
                onchange={(e) => set({room: (e.currentTarget as HTMLSelectElement).value})}
                data-testid="room-filter"
            >
                <option value="">{t('Room: all')}</option>
                {#each view.rooms as r (r.id)}<option value={r.id}>{nodeName(view.rooms, r.id, lang)}</option>{/each}
            </select>
            <select
                class="hmm-input dev-select"
                aria-label={t('dev.Function')}
                value={route.query.func}
                onchange={(e) => set({func: (e.currentTarget as HTMLSelectElement).value})}
                data-testid="function-filter"
            >
                <option value="">{t('Function: all')}</option>
                {#each view.functions as f (f.id)}<option value={f.id}>{nodeName(view.functions, f.id, lang)}</option
                    >{/each}
            </select>
            <div class="dev-switch" role="group" aria-label={t('View')}>
                <button
                    type="button"
                    class="dev-chip"
                    class:dev-chip-on={!route.rooms}
                    aria-pressed={!route.rooms}
                    onclick={() => navigate({...route, rooms: false})}
                    data-testid="view-table">{t('List')}</button
                >
                <button
                    type="button"
                    class="dev-chip"
                    class:dev-chip-on={route.rooms}
                    aria-pressed={route.rooms}
                    onclick={() => navigate({...route, rooms: true})}
                    data-testid="view-rooms">{t('By room')}</button
                >
            </div>
        </div>
    </div>
    {#if view.system_error}
        <p class="dev-banner" role="alert" data-testid="system-down">
            {t('The system cannot be reached at the moment. The devices are those of the last reading.')}
        </p>
    {/if}
    {#each down as family (family)}
        <p class="dev-banner" role="alert" data-testid="missing-family">
            {t('{family} cannot be reached at the moment. Its devices are those of the last reading.', {family})}
        </p>
    {/each}
    {#if view.names_error}
        <p class="dev-banner" role="alert" data-testid="missing-names">
            {t('The names of the devices could not be read.')}
        </p>
    {/if}
    <NoticeBar bind:notice />
    {#if chosen.length > 0}
        <div class="dev-assign" role="group" aria-label={t('Assign')} data-testid="assign-bar">
            <span class="dev-assign-count" data-testid="assign-count">{t('{n} selected', {n: chosen.length})}</span>
            <select class="hmm-input dev-select" aria-label={t('Room')} bind:value={room} data-testid="assign-room">
                <option value={KEEP}>{t('Room: unchanged')}</option>
                <option value="">{t('dev.No room')}</option>
                {#each view.rooms as r (r.id)}<option value={r.id}>{nodeName(view.rooms, r.id, lang)}</option>{/each}
            </select>
            <select
                class="hmm-input dev-select"
                aria-label={t('dev.Function')}
                bind:value={func}
                data-testid="assign-function"
            >
                <option value={KEEP}>{t('Function: unchanged')}</option>
                <option value="">{t('No function')}</option>
                {#each view.functions as f (f.id)}<option value={f.id}>{nodeName(view.functions, f.id, lang)}</option
                    >{/each}
            </select>
            <label class="dev-assign-channels"
                ><input type="checkbox" bind:checked={withChannels} data-testid="assign-channels" />
                <span>{t('Also the channels')}</span></label
            >
            <button
                type="button"
                class="hmm-button"
                disabled={assigning || (room === KEEP && func === KEEP)}
                onclick={assign}
                data-testid="assign-apply">{t('Assign')}</button
            >
            <button type="button" class="hmm-button" onclick={() => (selected = {})} data-testid="assign-clear"
                >{t('Clear selection')}</button
            >
        </div>
    {/if}
    {#if plain && inbox.length > 0}
        <InboxSection {view} devices={inbox} ondone={(text, id) => (notice = {text, undo: id})} />
    {/if}
    {#if plain && route.query.filter === 'inbox'}
        {#if inbox.length === 0}<p class="dev-muted" data-testid="inbox-empty">{t('The inbox is empty.')}</p>{/if}
    {:else if count.all === 0}
        <p class="dev-muted" data-testid="no-devices">{t('No device has been taught in yet.')}</p>
    {:else if shown.length === 0}
        <p class="dev-muted" data-testid="no-match">{t('No device matches the search.')}</p>
    {:else if route.rooms}
        {#each groups as g (g.id)}
            <section class="dev-group" data-testid="room-group" data-room={g.id}>
                <h2 class="dev-group-title"><span>{g.name}</span> <span class="dev-muted">{g.devices.length}</span></h2>
                {@render table(g.devices, 'room-table')}
            </section>
        {/each}
    {:else}
        {@render table(shown, 'device-table')}
    {/if}
</section>
{#if route.teachIn}
    <TeachInDialog {view} {expert} onclose={() => (location.hash = listHash(route))} />
{/if}
