<script lang="ts">
    // An actuator's week program on the settings page: the output view of the links area edits it
    // (`#/outputs/<interface>/<address>`), so the settings say how many switching times it has
    // and lead there. Thermostat week profiles keep their editor in the settings.
    import {isSlotUnused, type SwitchProfileSpec} from 'homematic-device-config/engine';
    import {t} from 'occulite-ui/i18n';

    import {routeHash} from '../route.js';

    let {
        spec,
        values,
        iface,
        address,
    }: {spec: SwitchProfileSpec; values: Record<string, unknown>; iface: string; address: string} = $props();

    const used = $derived(
        spec.slots.filter((s) => !isSlotUnused(values as Parameters<typeof isSlotUnused>[0], s)).length,
    );
    const href = $derived(routeHash({tab: 'links', item: `outputs/${iface}/${address}`}));
</script>

<div class="dev-weekprog" data-testid="week-program">
    <span class="dev-weekprog-title">{t('Week program')}</span>
    <span class="dev-weekprog-count" data-testid="week-program-count"
        >{used === 0 ? t('No switching times') : t('{count} switching times', {}, used)}</span
    >
    <span class="dev-weekprog-action">
        <a class="hmm-button" {href} data-testid="week-program-logic">{t('Edit the week program')}</a>
    </span>
</div>
