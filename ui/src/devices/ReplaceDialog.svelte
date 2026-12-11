<script lang="ts">
    // "Tauschen" (plan §9.4): the device takes the place of another of its type that can no longer
    // be reached - its settings and direct device connections go over, the old device is deleted,
    // and the system moves its names and rooms. The WebUI offers it on the new device, for
    // Homematic only (Homematic IP has no exchange); so does this dialog. The candidates are what
    // the system answers (listReplaceableDevices); nothing of it can be undone.
    import Dialog from 'occulite-ui/components/Dialog';
    import {t} from 'occulite-ui/i18n';

    import {get, message, post} from '../api.js';
    import DevicePicture from './DevicePicture.svelte';
    import HelpLink from '../HelpLink.svelte';
    import {displayName, type Device, type View} from './model.js';
    import {candidates, devicePath} from './removal.js';

    let {
        view,
        device,
        expert,
        open = $bindable(false),
        ondone,
    }: {view: View; device: Device; expert: boolean; open?: boolean; ondone: (old: string) => void} = $props();

    let ids = $state<string[] | null>(null);
    let loadError = $state('');
    let chosen = $state('');
    let busy = $state(false);
    let error = $state('');

    const list = $derived(ids ? candidates(view, ids) : []);
    const old = $derived(list.find((d) => d.id === chosen));
    const name = $derived(displayName(device));

    async function load() {
        ids = null;
        chosen = '';
        error = '';
        loadError = '';
        try {
            ids = (await get<{devices: string[]}>(devicePath(device, 'replace'))).devices;
        } catch (e) {
            loadError = message(e);
        }
    }
    $effect(() => {
        if (open) void load();
    });

    async function replace() {
        if (busy || !old) return;
        busy = true;
        error = '';
        try {
            await post(devicePath(device, 'replace'), {old: old.id});
            const was = displayName(old);
            open = false;
            ondone(was);
        } catch (e) {
            error = t('The devices could not be exchanged: {error}', {error: message(e)});
        } finally {
            busy = false;
        }
    }
</script>

<Dialog
    bind:open
    title={t('Device exchange')}
    width="560px"
    height="min(560px, calc(100vh - 32px))"
    closeLabel={t('Close')}
    testId="replace-dialog"
>
    <div class="dev-rm" data-testid="replace-body" data-loaded={ids || loadError ? '' : undefined}>
        <p>
            {t(
                '"{name}" takes the place of a device of the same type that can no longer be reached: its settings, direct device connections, names and rooms go over, and the old device is deleted from the system. This cannot be undone.',
                {name},
            )}
            <HelpLink topic="device-exchange" />
        </p>
        {#if loadError}
            <p class="dev-banner" role="alert" data-testid="replace-load-error">
                {t('The devices could not be read: {error}', {error: loadError})}
            </p>
        {:else if !ids}
            <p class="dev-muted">{t('Loading…')}</p>
        {:else if list.length === 0}
            <p class="dev-muted" data-testid="replace-none">{t('There are no appropriate devices available.')}</p>
        {:else}
            <fieldset class="dev-rm-options" disabled={busy}>
                <legend>{t('Select device')}</legend>
                {#each list as d (d.id)}
                    <label class="dev-rm-option dev-rm-candidate" data-testid="replace-candidate" data-id={d.id}>
                        <input type="radio" name="dev-rm-old" value={d.id} bind:group={chosen} />
                        <DevicePicture device={d} />
                        <span
                            ><strong>{displayName(d)}</strong><small class="dev-muted"
                                >{d.type}{#if expert}
                                    · {d.address} <span class="dev-expert-badge">{t('Expert')}</span>{/if}</small
                            ></span
                        >
                    </label>
                {/each}
            </fieldset>
        {/if}
        <p
            class="dev-muted dev-rm-confirm"
            data-testid="replace-summary"
            title={old ? t('"{new}" replaces "{old}".', {new: name, old: displayName(old)}) : undefined}
        >
            {old ? t('"{new}" replaces "{old}".', {new: name, old: displayName(old)}) : ''}
        </p>
        {#if error}<p class="dev-banner" role="alert" data-testid="replace-error">{error}</p>{/if}
    </div>
    {#snippet buttons()}
        <button type="button" class="hmm-button" onclick={() => (open = false)} data-testid="replace-cancel"
            >{t('Cancel')}</button
        >
        <button
            type="button"
            class="hmm-button hmm-button-primary"
            disabled={busy || !old}
            onclick={replace}
            data-testid="replace-confirm">{t('Exchange')}</button
        >
    {/snippet}
</Dialog>
