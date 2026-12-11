<script lang="ts">
    // "Gerät löschen und zurücksetzen" (D-129, ported from lite-addon-devices): before the click the
    // dialog says what goes with the device - its direct device connections, and what of Logic names
    // it: the programs and system variables (GET api/v1/devices/using, the same answer the program
    // list narrowed to a device has), its device helpers and the variables assigned to its channels
    // (the area's refs) - and offers the WebUI's two ways, in its words. A device that cannot be reached
    // gets the WebUI's two ways out at once ("Später automatisch löschen", "Aus Homematic Zentrale
    // löschen"), not only after a failed attempt; a delete the system refuses all the same offers
    // them then, with "Wiederholen". Nothing of it can be undone, and the dialog says so. The call
    // and its flags are expert mode's.
    import Dialog from 'occulite-ui/components/Dialog';
    import {t} from 'occulite-ui/i18n';

    import {ApiError, get, message, post} from '../api.js';
    import DevicePicture from './DevicePicture.svelte';
    import HelpLink from '../HelpLink.svelte';
    import {routeHash} from '../route.js';
    import {displayName, type Device, type View} from './model.js';
    import {refsOf, byDevice, variableHash, type Refs} from './refs.js';
    import {
        callText,
        devicePath,
        flagsOf,
        linkText,
        logicUses,
        shownLinks,
        unreachable,
        type Impact,
        type Using,
        type Mode,
        type Way,
    } from './removal.js';

    let {
        view,
        device,
        expert,
        refs = null,
        open = $bindable(false),
        ondone,
    }: {
        view: View;
        device: Device;
        expert: boolean;
        refs?: Refs | null;
        open?: boolean;
        ondone: (deferred: boolean) => void;
    } = $props();

    let impact = $state<Impact | null>(null);
    let using = $state<Using | null>(null);
    let usingError = $state('');
    let loadError = $state('');
    let mode = $state<Mode>('reset');
    let way = $state<Way>('');
    // the system refused the delete: the WebUI's second window, in this one
    let refused = $state('');
    let busy = $state(false);
    let error = $state('');

    const name = $derived(displayName(device));
    const away = $derived(unreachable(device));
    const ways = $derived(away || refused !== '');
    const flags = $derived(flagsOf(mode, way));
    const links = $derived(impact ? shownLinks(impact.links, expert) : []);
    // Logic's device helpers and the variables assigned to the device's channels
    const uses = $derived(logicUses(using, refsOf(byDevice(refs), device.id)));

    async function load() {
        impact = null;
        loadError = '';
        refused = '';
        error = '';
        mode = 'reset';
        way = away ? 'defer' : '';
        using = null;
        usingError = '';
        void get<Using>(`api/v1/devices/using?device=${encodeURIComponent(device.id)}`).then(
            (u) => (using = u),
            (e) => (usingError = message(e)),
        );
        try {
            impact = await get<Impact>(devicePath(device, 'delete'));
            if (!impact.options.reset) mode = 'remove';
        } catch (e) {
            loadError = message(e);
        }
    }
    $effect(() => {
        if (open) void load();
    });

    async function remove() {
        if (busy || !impact) return;
        busy = true;
        error = '';
        try {
            const res = await post<{deferred: boolean}>(devicePath(device, 'delete'), {flags});
            open = false;
            ondone(res.deferred);
        } catch (e) {
            if (e instanceof ApiError && e.code === 'refused') {
                refused = e.message;
                way = '';
            } else {
                error = t('The device could not be deleted: {error}', {error: message(e)});
            }
        } finally {
            busy = false;
        }
    }
</script>

<Dialog
    bind:open
    title={t('Delete and reset device')}
    width="560px"
    height="min(620px, calc(100vh - 32px))"
    closeLabel={t('Close')}
    testId="delete-dialog"
>
    <div class="dev-rm" data-testid="delete-body" data-loaded={impact || loadError ? '' : undefined}>
        <div class="dev-rm-device">
            <DevicePicture {device} />
            <div>
                <strong data-testid="delete-name">{name}</strong>
                <div class="dev-muted">{device.type}</div>
            </div>
        </div>
        <p>
            <strong>{t('Do you really want to delete the device "{name}"?', {name})}</strong>
            {t('Deleting cannot be undone.')}
            <HelpLink topic="device-delete" />
        </p>
        {#if loadError}
            <p class="dev-banner" role="alert" data-testid="delete-load-error">
                {t('Programs and direct device connections could not be checked: {error}', {error: loadError})}
            </p>
        {:else if !impact}
            <p class="dev-muted" data-testid="delete-checking">
                {t('Programs and direct device connections are being checked…')}
            </p>
        {:else}
            {#if links.length > 0}
                <div class="dev-notice" data-testid="delete-links">
                    <p>
                        {links.length === 1
                            ? t('The device is used in one direct device connection:')
                            : t('The device is used in {n} direct device connections:', {n: links.length})}
                    </p>
                    <ul class="dev-rm-list">
                        {#each links as l (l.sender + '>' + l.receiver)}
                            <li data-testid="delete-link">
                                {linkText(view, device.interface, l)}
                                {#if l.internal}<span class="dev-expert-badge">{t('Expert')}</span>{/if}
                            </li>
                        {/each}
                    </ul>
                </div>
            {/if}
            {#if impact.links_error}<p class="dev-banner" data-testid="delete-links-error">
                    {t('The direct device connections could not be read: {error}', {error: impact.links_error})}
                </p>{/if}
            {#if uses.programs.length > 0}
                <div class="dev-notice" data-testid="delete-programs">
                    <p>
                        {uses.programs.length === 1
                            ? t('One program uses the device and has to be adapted afterwards:')
                            : t('{n} programs use the device and have to be adapted afterwards:', {
                                  n: uses.programs.length,
                              })}
                    </p>
                    <ul class="dev-rm-list">
                        {#each uses.programs as p (p.key)}<li data-testid="delete-program">
                                <a href={routeHash({tab: 'programs', item: p.key})}>{p.name}</a>
                            </li>{/each}
                    </ul>
                </div>
            {/if}
            {#if uses.variables.length > 0}
                <div class="dev-notice" data-testid="delete-variables">
                    <p>{t('These system variables name the device or are assigned to one of its channels:')}</p>
                    <ul class="dev-rm-list">
                        {#each uses.variables as v (v.key)}<li data-testid="delete-variable">
                                <a href={variableHash(v.key)}>{v.name}</a>
                            </li>{/each}
                    </ul>
                </div>
            {/if}
            {#if uses.helpers.length > 0}
                <div class="dev-notice" data-testid="delete-helpers">
                    <p>{t('These device helpers of Logic use the device:')}</p>
                    <ul class="dev-rm-list">
                        {#each uses.helpers as h (h.key)}<li data-testid="delete-helper">
                                <a href={variableHash(h.key)}>{h.name}</a>
                            </li>{/each}
                    </ul>
                </div>
            {/if}
            {#if usingError}<p class="dev-banner" data-testid="delete-programs-error">
                    {t('The programs could not be checked: {error}', {error: usingError})}
                </p>{/if}

            <fieldset class="dev-rm-options" disabled={busy}>
                <legend>{t('Delete options')}</legend>
                {#if impact.options.reset}
                    <label class="dev-rm-option" data-testid="delete-reset">
                        <input type="radio" name="dev-rm-mode" value="reset" bind:group={mode} />
                        <span
                            ><strong>{t('Restore the factory settings of the device')}</strong><small class="dev-muted"
                                >{t(
                                    'The device is deleted from the system and its factory settings are restored.',
                                )}</small
                            ></span
                        >
                    </label>
                {/if}
                {#if impact.options.remove}
                    <label class="dev-rm-option" data-testid="delete-remove">
                        <input type="radio" name="dev-rm-mode" value="remove" bind:group={mode} />
                        <span
                            ><strong>{t('Teach-out device')}</strong><small class="dev-muted"
                                >{t(
                                    'The device is deleted from the system. Direct device connections are kept, though.',
                                )}</small
                            ></span
                        >
                    </label>
                {/if}
            </fieldset>

            {#if ways}
                <p class="dev-banner" role="alert" data-testid={refused ? 'delete-refused' : 'delete-unreachable'}>
                    {#if refused}
                        <strong>{t('The device "{name}" could not be deleted.', {name})}</strong>
                        {t(
                            'Make sure the device is within range and press its teach-in button if necessary. Then delete it again.',
                        )}
                    {:else}
                        <strong>{t('The device "{name}" cannot be reached.', {name})}</strong>
                    {/if}
                </p>
                <fieldset class="dev-rm-options" disabled={busy}>
                    <legend>{t('Delete options')}</legend>
                    {#if refused}
                        <label class="dev-rm-option" data-testid="delete-retry">
                            <input type="radio" name="dev-rm-way" value="" bind:group={way} />
                            <span
                                ><strong>{t('Repeat')}</strong><small class="dev-muted"
                                    >{t('Tries again to delete the device.')}</small
                                ></span
                            >
                        </label>
                    {/if}
                    <label class="dev-rm-option" data-testid="delete-defer">
                        <input type="radio" name="dev-rm-way" value="defer" bind:group={way} />
                        <span
                            ><strong>{t('Delete automatically later')}</strong><small class="dev-muted"
                                >{t('Deletes the device as soon as it can be reached again.')}</small
                            ></span
                        >
                    </label>
                    <label class="dev-rm-option" data-testid="delete-force">
                        <input type="radio" name="dev-rm-way" value="force" bind:group={way} />
                        <span
                            ><strong>{t('Delete from Homematic CCU')}</strong><small class="dev-muted"
                                >{t(
                                    'Deletes the device from the system even if it cannot be reached. The device itself is not reset.',
                                )}</small
                            ></span
                        >
                    </label>
                </fieldset>
            {/if}
            {#if expert}
                <p class="dev-muted dev-rm-call" data-testid="delete-call">
                    <code>{callText(device.address, flags)}</code> · {device.interface}
                    <span class="dev-expert-badge">{t('Expert')}</span>
                </p>
            {/if}
        {/if}
        {#if error}<p class="dev-banner" role="alert" data-testid="delete-error">{error}</p>{/if}
    </div>
    {#snippet buttons()}
        <button type="button" class="hmm-button" onclick={() => (open = false)} data-testid="delete-cancel"
            >{t('Cancel')}</button
        >
        <button
            type="button"
            class="hmm-button hmm-button-danger dev-rm-go"
            disabled={busy || !impact}
            onclick={remove}
            data-testid="delete-confirm">{refused ? t('Delete again') : t('Delete')}</button
        >
    {/snippet}
</Dialog>
