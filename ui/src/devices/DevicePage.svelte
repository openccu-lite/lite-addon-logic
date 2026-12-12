<script lang="ts">
    // A device's own page (#/devices/<interface>/<address>): its picture, name, type and
    // description, rooms, functions and state, and its settings ("Gerät einstellen"). When
    // configuration data waits for the device, the top of the page says so and what to do
    // (Logic's PendingNotice: homematic-device-config's shared notice on the device's live state);
    // once the device has taken the data the notice says so in the same box until the page is
    // left. The name ("✎"), the room and the function are changed here, the channels taking them
    // over; the notice that confirms a change undoes it. Below the facts: Logic's device helpers of
    // the device and the system variables assigned to its channels (LogicRefs), the programs that
    // use it (DevicePrograms), then the settings and the device's direct links. The "⋯" menu beside
    // the name holds the actions on the device: "Tauschen" (Homematic) and "Löschen"; a delete that
    // waits until the device is reachable again is said at the top, with the way to cancel it.
    import {tick} from 'svelte';
    import {i18n, t} from 'occulite-ui/i18n';

    import {del, get, message, post} from '../api.js';
    import MenuButton, {type MenuEntry} from '../MenuButton.svelte';
    import DeleteDialog from './DeleteDialog.svelte';
    import ReplaceDialog from './ReplaceDialog.svelte';
    import PendingNotice from '../PendingNotice.svelte';
    import DevicePicture from './DevicePicture.svelte';
    import DeviceLinks from './DeviceLinks.svelte';
    import DeviceSettings from './DeviceSettings.svelte';
    import ExpertToggle from '../ExpertToggle.svelte';
    import HelpLink from '../HelpLink.svelte';
    import NoticeBar, {type Notice} from './NoticeBar.svelte';
    import LogicRefs from './LogicRefs.svelte';
    import DevicePrograms from './DevicePrograms.svelte';
    import StatePill from './StatePill.svelte';
    import {descriptionOf, displayName, nodeName, type View} from './model.js';
    import {configPending} from './pending.js';
    import type {Radio, Refs} from './refs.js';
    import {devicePath, replaceable} from './removal.js';
    import {GROUPS_HASH} from './route.js';

    let {
        view,
        id,
        backHref,
        expert = false,
        refs = null,
        onleave = () => {},
    }: {
        view: View;
        id: string;
        backHref: string;
        expert?: boolean;
        refs?: Refs | null;
        onleave?: (notice: Notice) => void;
    } = $props();

    const lang = $derived(i18n.language === 'de' ? 'de' : 'en');
    const device = $derived(view.devices.find((d) => d.id === id));
    const pending = $derived(device ? configPending(device) : false);

    let notice = $state<Notice | null>(null);

    // the reception, which expert mode shows: read when the page shows it
    let radio = $state<Radio | null | 'error'>(null);
    // (by the device's key: the model's every new reading is a new object)
    const radioOf = $derived(expert && device && !device.group && !device.foreign ? device : null);
    const radioKey = $derived(
        radioOf
            ? `api/v1/devices/${encodeURIComponent(radioOf.interface)}/${encodeURIComponent(radioOf.address)}/radio`
            : '',
    );
    $effect(() => {
        const path = radioKey;
        if (!path) return;
        radio = null;
        get<Radio>(path).then(
            (r) => (radio = r),
            () => (radio = 'error'),
        );
    });
    function rssiText(r: Radio | null | 'error'): string {
        if (r === null) return '…';
        if (r === 'error') return t('not readable');
        const dbm = (v: number | null) => (v === null ? '–' : `${v} dBm`);
        return t('device {device} · system {peer}', {device: dbm(r.rssi_device), peer: dbm(r.rssi_peer)});
    }
    let deleting = $state(false);
    let replacing = $state(false);
    let aborting = $state(false);
    // groups and a foreign interface's devices are not renamed, assigned, deleted or exchanged
    // here (the groups page deletes a group)
    const actions = $derived(device && !device.group && !device.foreign);
    const items = $derived<MenuEntry[]>([
        ...(device && replaceable(device) ? [{id: 'replace', label: t('Exchange'), testId: 'device-action-replace'}] : []),
        {
            id: 'delete',
            label: t('Delete'),
            danger: true,
            separator: !!device && replaceable(device),
            testId: 'device-action-delete',
        },
    ]);

    // the name, the room and the function: written like the Posteingang's and the list's, the
    // channels following, each undoable from its notice
    let naming = $state(false);
    let draft = $state('');
    let writing = $state(false);
    let nameInput = $state<HTMLInputElement | null>(null);
    async function startNaming() {
        if (!device) return;
        draft = displayName(device);
        naming = true;
        await tick();
        nameInput?.select();
    }
    async function rename() {
        if (!device || writing) return;
        const name = draft.trim();
        const old = displayName(device);
        if (!name || name === old) {
            naming = false;
            return;
        }
        writing = true;
        try {
            const res = await post<{undo: string}>('api/v1/devices/inbox', {
                devices: [{id: device.id, name, room: null, function: null, inherit: true, channels: {}}],
            });
            notice = {text: t('"{old}" is now called "{name}".', {old, name}), undo: res.undo};
            naming = false;
        } catch (e) {
            notice = {text: t('The name could not be written: {error}', {error: message(e)}), error: true};
        } finally {
            writing = false;
        }
    }
    function nameKey(e: KeyboardEvent) {
        if (e.key === 'Enter' && !e.isComposing) {
            e.preventDefault();
            void rename();
        } else if (e.key === 'Escape') {
            e.preventDefault();
            naming = false;
        }
    }
    const SEVERAL = '*';
    const one = (list: string[]) => (list.length === 0 ? '' : list.length === 1 ? (list[0] ?? '') : SEVERAL);
    async function assign(kind: 'room' | 'function', el: HTMLSelectElement) {
        if (!device || writing) return;
        const was = one(kind === 'room' ? device.rooms : device.functions);
        const value = el.value;
        if (value === SEVERAL || value === was) return;
        writing = true;
        const name = displayName(device);
        try {
            const res = await post<{undo: string}>('api/v1/devices/assign', {
                devices: [device.id],
                room: kind === 'room' ? value : null,
                function: kind === 'function' ? value : null,
                channels: true,
            });
            notice = {
                text:
                    kind === 'room'
                        ? t('The room of "{name}" has been changed.', {name})
                        : t('The function of "{name}" has been changed.', {name}),
                undo: res.undo,
            };
        } catch (e) {
            el.value = was;
            notice = {text: t('The assignment could not be changed: {error}', {error: message(e)}), error: true};
        } finally {
            writing = false;
        }
    }

    function choose(what: string) {
        if (what === 'delete') deleting = true;
        if (what === 'replace') replacing = true;
    }

    function deleted(deferred: boolean) {
        if (!device) return;
        const name = displayName(device);
        if (deferred) {
            notice = {text: t('"{name}" is deleted as soon as it can be reached again.', {name})};
            return;
        }
        onleave({text: t('"{name}" has been deleted.', {name})});
        location.hash = backHref;
    }

    async function abort() {
        if (!device || aborting) return;
        aborting = true;
        try {
            await del(devicePath(device, 'delete'));
            notice = {text: t('Deleting "{name}" has been cancelled.', {name: displayName(device)})};
        } catch (e) {
            notice = {text: t('Deleting could not be cancelled: {error}', {error: message(e)}), error: true};
        } finally {
            aborting = false;
        }
    }
</script>

<section class="dev-section" data-testid="device-page">
    <nav class="dev-crumbs">
        <a href={backHref} data-testid="back">{t('Devices')}</a> <span aria-hidden="true">›</span>
        {#if device?.group}<a href={GROUPS_HASH} data-testid="back-groups">{t('Groups')}</a>
            <span aria-hidden="true">›</span>{/if}
        <span>{device ? displayName(device) : ''}</span>
        <span class="dev-crumbs-end"><ExpertToggle about={t("Shows the serial number, the interface, the transmission mode and the reception, and every parameter of the device's settings.")} /></span>
    </nav>
    {#if !device}
        <p class="dev-notice" data-testid="no-device">{t('The system has no such device (any more).')}</p>
    {:else}
        <NoticeBar bind:notice />
        {#if device.delete_deferred}
            <p class="dev-notice dev-notice-row dev-deferred" role="status" data-testid="delete-deferred">
                <span
                    ><strong>{t('Delete automatically later')}.</strong>
                    {t('The device is deleted as soon as it can be reached again.')}</span
                >
                <button type="button" class="hmm-button" disabled={aborting} onclick={abort} data-testid="delete-abort"
                    >{t('Cancel deleting')}</button
                >
            </p>
        {/if}
        <PendingNotice
            iface={device.interface}
            devices={[device.address]}
            known={pending ? [device.address] : []}
            names={{[device.address]: displayName(device)}}
            testId="config-pending"
        />
        <div class="dev-head" class:dev-stale={device.stale}>
            <DevicePicture {device} large />
            <div class="dev-head-text">
                <div class="dev-head-row">
                    {#if naming}
                        <div class="dev-title dev-naming" role="group" aria-label={t('Rename')}>
                            <input
                                class="hmm-input dev-name-input"
                                aria-label={t('Name')}
                                bind:value={draft}
                                bind:this={nameInput}
                                onkeydown={nameKey}
                                maxlength="200"
                                data-testid="name-input"
                            />
                            <button
                                type="button"
                                class="hmm-button hmm-button-primary"
                                disabled={writing || !draft.trim()}
                                onclick={rename}
                                data-testid="name-apply">{t('Apply')}</button
                            >
                            <button
                                type="button"
                                class="hmm-button"
                                onclick={() => (naming = false)}
                                data-testid="name-cancel">{t('Cancel')}</button
                            >
                        </div>
                    {:else}
                        <h1 class="dev-title" data-testid="device-title">
                            {displayName(device)}
                            {#if actions}<button
                                    type="button"
                                    class="dev-rename"
                                    aria-label={t('Rename')}
                                    title={t('Rename')}
                                    onclick={startNaming}
                                    data-testid="rename">✎</button
                                >{/if}
                            <HelpLink topic="devices" />
                        </h1>
                    {/if}
                    {#if actions}
                        <MenuButton
                            icon="⋯"
                            entries={items}
                            label={t('Actions')}
                            onselect={choose}
                            testId="device-menu"
                            align="end"
                        />
                    {/if}
                </div>
                <p class="dev-muted" data-testid="device-type">
                    {[
                        device.type,
                        descriptionOf(device, lang),
                        device.firmware ? t('Firmware {v}', {v: device.firmware}) : '',
                    ]
                        .filter(Boolean)
                        .join(' · ')}
                </p>
                <dl class="dev-facts">
                    <dt>{t('Room')}</dt>
                    <dd data-testid="device-room">
                        {#if actions}
                            {@const cur = one(device.rooms)}
                            <select
                                class="hmm-input dev-select"
                                aria-label={t('Room')}
                                value={cur}
                                disabled={writing}
                                onchange={(e) => assign('room', e.currentTarget)}
                                data-testid="device-room-select"
                            >
                                {#if cur === SEVERAL}<option value={SEVERAL} disabled
                                        >{device.rooms.map((r) => nodeName(view.rooms, r, lang)).join(', ')}</option
                                    >{/if}
                                <option value="">{t('dev.No room')}</option>
                                {#each view.rooms as r (r.id)}<option value={r.id}
                                        >{nodeName(view.rooms, r.id, lang)}</option
                                    >{/each}
                            </select>
                        {:else}
                            {device.rooms.map((r) => nodeName(view.rooms, r, lang)).join(', ') || '–'}
                        {/if}
                    </dd>
                    <dt>{t('dev.Function')}</dt>
                    <dd data-testid="device-function">
                        {#if actions}
                            {@const cur = one(device.functions)}
                            <select
                                class="hmm-input dev-select"
                                aria-label={t('dev.Function')}
                                value={cur}
                                disabled={writing}
                                onchange={(e) => assign('function', e.currentTarget)}
                                data-testid="device-function-select"
                            >
                                {#if cur === SEVERAL}<option value={SEVERAL} disabled
                                        >{device.functions
                                            .map((f) => nodeName(view.functions, f, lang))
                                            .join(', ')}</option
                                    >{/if}
                                <option value="">{t('No function')}</option>
                                {#each view.functions as f (f.id)}<option value={f.id}
                                        >{nodeName(view.functions, f.id, lang)}</option
                                    >{/each}
                            </select>
                        {:else}
                            {device.functions.map((f) => nodeName(view.functions, f, lang)).join(', ') || '–'}
                        {/if}
                    </dd>
                    <dt>{t('Status')}</dt>
                    <dd><StatePill {device} /></dd>
                    {#if expert}
                        <dt>{t('Serial number')} <span class="dev-expert-badge">{t('Expert')}</span></dt>
                        <dd data-testid="device-serial">{device.address}</dd>
                        <dt>{t('dev.Interface')} <span class="dev-expert-badge">{t('Expert')}</span></dt>
                        <dd data-testid="device-interface">{device.interface}</dd>
                        {#if device.transmit_mode}
                            <dt>{t('Transmission mode')} <span class="dev-expert-badge">{t('Expert')}</span></dt>
                            <dd data-testid="device-transmit">
                                {device.transmit_mode === 'secured' ? t('Secured') : t('Standard')}
                            </dd>
                        {/if}
                        {#if !device.group && !device.foreign}
                            <dt>RSSI <span class="dev-expert-badge">{t('Expert')}</span></dt>
                            <dd data-testid="device-rssi">{rssiText(radio)}</dd>
                        {/if}
                    {/if}
                </dl>
            </div>
        </div>
        <LogicRefs {device} {refs} />
        <DevicePrograms {device} />
        {#key device.id}
            <DeviceSettings {device} {expert} {lang} />
            {#if actions}<DeviceLinks {device} {expert} />{/if}
        {/key}
        {#if actions}
            {#if deleting}<DeleteDialog {view} {device} {expert} {refs} bind:open={deleting} ondone={deleted} />{/if}
            {#if replacing && replaceable(device)}
                <ReplaceDialog
                    {view}
                    {device}
                    {expert}
                    bind:open={replacing}
                    ondone={(old) =>
                        (notice = {
                            text: t('The devices have been exchanged: "{new}" replaces "{old}".', {
                                new: displayName(device),
                                old,
                            }),
                        })}
                />
            {/if}
        {/if}
    {/if}
</section>
