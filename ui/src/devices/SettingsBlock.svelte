<script lang="ts">
    // One MASTER paramset on the settings page: the simple view of homematic-device-config - the
    // CCU's form for this channel, else the parameters the WebUI has words for - drawn by its
    // components, with its special editors (a thermostat's week programme, durations, a calibration
    // with its automatic run) above - an actuator's week program only as a summary with the way
    // into Logic (D-21); in expert mode every parameter with its id, range and default. The
    // block holds no values: the page does, and gets every change through onwrites.
    import {
        coveredParameters,
        detectDeviceEditors,
        editorContext,
        weekProgramTargets,
        type DeviceEditorSpec,
        type SwitchProfileSpec,
        type Paramset,
        type SimpleParamsetView,
        type TranslationLookup,
        type Writes,
    } from 'homematic-device-config/engine';
    import {DeviceEditors, ParameterForm, type AutoCalibrationProps} from 'homematic-device-config/svelte';
    import {t} from 'occulite-ui/i18n';

    import ActuatorWeekProgram from './ActuatorWeekProgram.svelte';
    import {calibrationCalls, calibrationPath, offersRun, readMeasured, unsavedFlag} from './calibration.js';
    import {languageOf, simpleView} from './hdc.js';
    import {merged, type DeviceSettings, type Edits, type Entry} from './settings.js';

    let {
        settings,
        entry,
        edits,
        expert,
        lang,
        heading = '',
        name = '',
        twin,
        disabled = false,
        onwrites,
        oncopy,
        onstate,
        settingsPath = '',
        onmeasured,
    }: {
        settings: DeviceSettings;
        entry: Entry;
        edits: Edits;
        expert: boolean;
        lang: string;
        heading?: string;
        name?: string;
        twin?: Entry | undefined;
        disabled?: boolean;
        onwrites: (entry: Entry, writes: Writes) => void;
        oncopy?: (from: Entry, to: Entry) => void;
        /** Whether the block shows nothing, and how many of the CCU's cross-checks fail at its values. */
        onstate?: (address: string, empty: boolean, problems: number) => void;
        /** The settings' route: read again after a calibration run until the measured times are there. */
        settingsPath?: string;
        /** A reading after a calibration run: the channel's values as the device has them now. */
        onmeasured?: (entry: Entry, values: Paramset) => void;
    } = $props();

    const values = $derived(merged(entry, edits));
    const description = $derived(entry.description ?? {});
    const channelType = $derived(entry.index < 0 ? settings.type : entry.type);
    const idPrefix = $derived(`set-${entry.address.replace(/[^A-Za-z0-9]/g, '-')}`);

    let view = $state<SimpleParamsetView | null>(null);
    let lookup = $state<TranslationLookup | null>(null);
    let seq = 0;

    // the simple view at the current values: a form may show a field only for some values
    $effect(() => {
        const request = {
            description,
            values,
            channelType,
            language: languageOf(lang),
            ...(entry.paramset_id ? {paramsetId: entry.paramset_id} : {}),
            channel: {deviceType: settings.type, channel: Math.max(entry.index, 0)},
        };
        if (entry.error) return;
        const mine = ++seq;
        void Promise.all([simpleView().paramset(request), simpleView().lookup(languageOf(lang))]).then(([v, l]) => {
            if (mine !== seq) return;
            view = v;
            lookup = l;
        });
    });

    const context = $derived(lookup ? editorContext(lookup, entry.type) : undefined);
    const found = $derived<DeviceEditorSpec[]>(
        entry.error
            ? []
            : detectDeviceEditors(
                  {
                      interfaceName: settings.interface,
                      address: entry.address,
                      channelType: entry.type,
                      paramset: 'MASTER',
                      description,
                      deviceType: settings.type,
                  },
                  context,
              ),
    );
    // what the WebUI's form of the simple view already shows
    const inForm = $derived(new Set((view?.groups ?? []).flatMap((g) => g.fields.flatMap((f) => f.params))));
    // the special editors: the expert sees them all, with the ids; the simple view the WebUI's own
    // dialogs (week and switching programmes, the blind calibration) and the others only for
    // parameters its form does not show - the form's duration and option fields are the WebUI's
    const DIALOGS = new Set<DeviceEditorSpec['kind']>(['week-profile', 'switch-week-profile', 'blind-calibration']);
    const specs = $derived(
        expert
            ? found
            : found.filter(
                  (spec) => DIALOGS.has(spec.kind) || ![...coveredParameters([spec])].some((p) => inForm.has(p)),
              ),
    );
    // the automatic calibration run under the blind calibration, where the channel offers it; the
    // run belongs to the channel (hdc's `channel`), so the props may be renewed with every event of
    // the system and every reading of the measured times without the editor letting go of a run
    let mounted = true;
    $effect(() => () => {
        mounted = false;
    });
    function measured() {
        const address = entry.address;
        return readMeasured(
            settingsPath,
            entry,
            (v) => onmeasured?.(entry, v),
            () => mounted && entry.address === address,
        );
    }
    const calibration = $derived.by<AutoCalibrationProps | undefined>(() => {
        if (!entry.calibration || !offersRun(entry, values)) return undefined;
        return {
            rpc: calibrationCalls(calibrationPath(settings.interface, settings.address, entry.index)),
            channel: entry.address,
            channelName: [name || heading, expert ? `(${entry.address})` : ''].filter(Boolean).join(' '),
            unsaved: unsavedFlag(entry, values),
            onsuccess: measured,
        };
    });
    const covered = $derived(coveredParameters(specs));
    // an actuator's week program is Logic's (D-21): a summary with the way there, never its editor
    const weekPrograms = $derived(
        specs.filter((spec): spec is SwitchProfileSpec => spec.kind === 'switch-week-profile'),
    );
    const editors = $derived(specs.filter((spec) => spec.kind !== 'switch-week-profile'));
    const targets = $derived(
        weekProgramTargets(
            settings.type,
            settings.descriptions.filter((d) => d.PARENT),
        ),
    );
    // the simple view without what a special editor draws
    const groups = $derived(
        (view?.groups ?? [])
            .map((g) => ({...g, fields: g.fields.filter((f) => !f.params.some((p) => covered.has(p)))}))
            .filter((g) => g.fields.length > 0),
    );
    const empty = $derived(
        !entry.error &&
            view !== null &&
            specs.length === 0 &&
            (expert ? Object.keys(description).length === 0 : groups.length === 0),
    );
    const problems = $derived((view?.problems ?? []).map((p) => (lookup ? lookup.uiLabel(p.errorKey) : p.errorKey)));

    $effect(() => {
        onstate?.(entry.address, empty, problems.length);
    });

    const change = (writes: Writes) => onwrites(entry, writes);
</script>

{#if expert || !empty || entry.error}
    <section class="dev-set-block" data-testid="settings-block" data-address={entry.address}>
        {#if heading || expert || twin}
            <header class="dev-set-head">
                {#if heading}<h3 class="dev-set-title">
                        {heading}{#if name}<span class="dev-set-name"> {name}</span>{/if}
                    </h3>{/if}
                {#if expert}
                    <span class="dev-expert-badge" data-testid="expert-badge">{t('Expert')}</span>
                    <code class="dev-set-tech" data-testid="settings-tech"
                        >{[entry.address, channelType, entry.paramset_id].filter(Boolean).join(' · ')}</code
                    >
                {/if}
                {#if twin && !entry.error}
                    <button
                        type="button"
                        class="hmm-button dev-set-copy"
                        {disabled}
                        onclick={() => oncopy?.(twin, entry)}
                        data-testid="settings-copy">{t('Set like channel {n}', {n: twin.index})}</button
                    >
                {/if}
            </header>
        {/if}
        {#if entry.error}
            <p class="dev-notice" data-testid="settings-error">
                {t('These settings could not be read: {error}', {error: entry.error})}
            </p>
        {:else if !view}
            <p class="dev-muted">{t('Loading…')}</p>
        {:else}
            {#each weekPrograms as spec (spec.id)}
                <ActuatorWeekProgram {spec} {values} iface={settings.interface} address={settings.address} />
            {/each}
            {#if editors.length > 0}
                <DeviceEditors
                    specs={editors}
                    {values}
                    editorContext={context}
                    {disabled}
                    {expert}
                    {targets}
                    {calibration}
                    onchange={change}
                    {idPrefix}
                />
            {/if}
            {#if expert}
                <ParameterForm
                    mode="all"
                    title={entry.index < 1 ? t('Device parameters') : t('Channel parameters')}
                    {description}
                    {values}
                    exclude={covered}
                    {disabled}
                    onchange={change}
                    {idPrefix}
                />
            {:else if groups.length > 0}
                <ParameterForm {groups} {description} {values} {disabled} onchange={change} {idPrefix} />
            {/if}
            {#each problems as p (p)}
                <p class="dev-notice dev-set-problem" role="alert" data-testid="settings-problem">{p}</p>
            {/each}
        {/if}
    </section>
{/if}
