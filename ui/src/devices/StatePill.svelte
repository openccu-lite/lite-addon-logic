<script lang="ts">
    // A device's state in one pill of one width for every text: the weightiest service message in
    // the WebUI's words, "Update verfügbar", "OK" - cut with an ellipsis where it is longer, every
    // message in the tooltip. Nothing around it moves when the state changes. Configuration data
    // waiting for the device is homematic-device-config's compact pill in the same box: "wartet auf
    // Gerät", with what to do (wait, press a key, ...) as its tooltip - Logic says the same.
    import {ConfigPendingNotice} from 'homematic-device-config/svelte';
    import {t} from 'occulite-ui/i18n';

    import {stateOf, stateTexts, type Device} from './model.js';
    import {pendingDevice} from './pending.js';

    let {device}: {device: Device} = $props();

    // the words, by the model's key (each a literal here, so the catalogue test sees it)
    function label(key: string): string {
        switch (key) {
            case 'Device communication disturbed':
                return t('Device communication disturbed');
            case 'Device communication has been disturbed':
                return t('Device communication has been disturbed');
            case 'Sabotage':
                return t('Sabotage');
            case 'Fault':
                return t('Fault');
            case 'Battery status low':
                return t('Battery status low');
            case 'Configuration data ready for transmission':
                return t('Configuration data ready for transmission');
            case 'Update available':
                return t('Update available');
            case 'Unknown':
                return t('Unknown');
            case 'OK':
                return t('OK');
        }
        return key;
    }

    const state = $derived(stateOf(device));
    const text = $derived(label(state.key));
    const tip = $derived(
        device.stale
            ? t('This part of the system cannot be reached at the moment.')
            : stateTexts(device, label).join(' · ') || text,
    );
</script>

{#if state.key === 'Configuration data ready for transmission'}
    <span class="dev-pill dev-pill-{state.tone} dev-pill-pending" data-testid="state" data-tone={state.tone}
        ><span class="dev-dot" aria-hidden="true"></span><ConfigPendingNotice
            compact
            devices={[pendingDevice(device)]}
        /></span
    >
{:else}
    <span class="dev-pill dev-pill-{state.tone}" title={tip} data-testid="state" data-tone={state.tone}
        ><span class="dev-dot" aria-hidden="true"></span><span class="dev-pill-text">{text}</span></span
    >
{/if}
