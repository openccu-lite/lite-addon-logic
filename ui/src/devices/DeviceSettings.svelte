<script lang="ts">
    // The settings of a device (plan §9.6, mockup 2): the device and all its channels on one page,
    // one "Übernehmen" for all of them, a save bar that names the changes before they are sent
    // and is always there (disabled while there is nothing to send), "Verwerfen", "Wie Kanal 1
    // einstellen" between channels whose descriptions are identical. Only the changed parameters
    // are written, checked here by the shared package and again by the daemon; the answer of the
    // write stands where the changes stood. Ctrl+S is "Übernehmen".
    import {
        NO_PARAMETERS_KEY,
        type Paramset,
        type TranslationLookup,
        type Writes,
    } from 'homematic-device-config/engine';
    import {onMount} from 'svelte';
    import {t} from 'occulite-ui/i18n';

    import {ApiError, get, message, sendStream} from '../api.js';
    import {takeMeasured} from './calibration.js';
    import {languageOf, simpleView} from './hdc.js';
    import type {Device} from './model.js';
    import HelpLink from '../HelpLink.svelte';
    import {isSaveKey} from './keys.js';
    import SettingsBlock from './SettingsBlock.svelte';
    import {
        applyWrites,
        changeCount,
        changes,
        copyFrom,
        formatValue,
        keepFailed,
        payload,
        progressShare,
        progressText,
        resultText,
        sections,
        twins,
        type DeviceSettings,
        type Edits,
        type Entry,
        type SaveProgress,
        type SaveResult,
    } from './settings.js';

    let {device, expert, lang}: {device: Device; expert: boolean; lang: string} = $props();

    const path = $derived(
        `api/v1/devices/${encodeURIComponent(device.interface)}/${encodeURIComponent(device.address)}/settings`,
    );

    let settings = $state<DeviceSettings | null>(null);
    let loadError = $state('');
    let edits = $state<Edits>({});
    let saving = $state(false);
    // how far the save is: the daemon sends the paramsets one after another, paced for the radio
    let progress = $state<SaveProgress | null>(null);
    let result = $state<{ok: boolean; text: string} | null>(null);
    let lookup = $state<TranslationLookup | null>(null);
    let blockState = $state<Record<string, {empty: boolean; problems: number}>>({});

    async function load() {
        try {
            settings = await get<DeviceSettings>(path);
            loadError = '';
        } catch (e) {
            loadError = message(e);
        }
    }

    $effect(() => {
        void path;
        settings = null;
        edits = {};
        result = null;
        blockState = {};
        void load();
    });

    $effect(() => {
        void simpleView()
            .lookup(languageOf(lang))
            .then((l) => (lookup = l));
    });

    const parts = $derived(settings ? sections(settings, expert) : {device: [], channels: []});
    const pairs = $derived(settings ? twins(parts.channels) : new Map<string, Entry>());
    const count = $derived(changeCount(edits));
    const blocked = $derived(Object.values(blockState).reduce((n, s) => n + s.problems, 0) > 0);
    const nothing = $derived(
        settings !== null &&
            !expert &&
            [...parts.device, ...parts.channels].every((e) => blockState[e.address]?.empty === true),
    );
    const channelName = (address: string) => device.channel_list.find((c) => c.address === address)?.name ?? '';

    const label = (param: string, channelType: string) =>
        expert || !lookup ? param : lookup.parameter(param, channelType);
    const summary = $derived.by(() => {
        if (!settings) return '';
        const s = settings;
        return changes(s, edits)
            .map((c) => {
                const entry = s.paramsets.find((e) => e.address === c.address)!;
                const type = entry.index < 0 ? s.type : entry.type;
                const parameter = entry.description?.[c.param];
                const place = entry.index >= 1 ? `${t('Channel {n}', {n: entry.index})}: ` : '';
                const v = (x: typeof c.before) =>
                    formatValue(x, parameter, c.param, type, lookup ?? undefined, t, lang);
                return `${place}${label(c.param, type)} ${v(c.before)} → ${v(c.after)}`;
            })
            .join(' · ');
    });

    function onwrites(entry: Entry, writes: Writes) {
        edits = applyWrites(edits, entry, writes);
        result = null;
    }

    function oncopy(from: Entry, to: Entry) {
        edits = copyFrom(edits, from, to);
        result = null;
    }

    function onstate(address: string, empty: boolean, problems: number) {
        const was = blockState[address];
        if (was?.empty === empty && was.problems === problems) return;
        blockState = {...blockState, [address]: {empty, problems}};
    }

    function onmeasured(entry: Entry, values: Paramset) {
        if (!settings) return;
        ({settings, edits} = takeMeasured(settings, edits, entry.address, values));
    }

    function discard() {
        edits = {};
        result = null;
    }

    async function save() {
        if (!settings || count === 0 || saving || blocked) return;
        const s = settings;
        const p = payload(s, edits);
        if (p.problems.length > 0) {
            result = {ok: false, text: p.problems.map((x) => `${label(x.param, '')}: ${x.message}`).join(' · ')};
            return;
        }
        saving = true;
        try {
            const r = await sendStream<SaveResult, SaveProgress>('PUT', path, {paramsets: p.paramsets}, (x) => {
                progress = x;
            });
            const kept = keepFailed(edits, r);
            await load();
            edits = kept;
            result = resultText(s, r, t);
        } catch (e) {
            const problems =
                e instanceof ApiError
                    ? ((e.body as {problems?: {param: string; message: string}[]})?.problems ?? [])
                    : [];
            result = {
                ok: false,
                text:
                    problems.length > 0
                        ? problems.map((x) => `${x.param}: ${x.message}`).join(' · ')
                        : t('Not written: {error}', {error: message(e)}),
            };
        } finally {
            saving = false;
            progress = null;
        }
    }

    onMount(() => {
        const onKey = (e: KeyboardEvent) => {
            if (isSaveKey(e)) {
                e.preventDefault();
                void save();
            }
        };
        window.addEventListener('keydown', onKey);
        return () => window.removeEventListener('keydown', onKey);
    });
</script>

<div class="dev-settings" data-testid="settings" data-loaded={settings ? '' : undefined}>
    {#if loadError}
        <p class="dev-notice" role="alert" data-testid="settings-load-error">
            {t('The settings could not be read: {error}', {error: loadError})}
        </p>
    {:else if !settings}
        <p class="dev-muted">{t('Loading…')}</p>
    {:else}
        {#if parts.device.length > 0}
            <h2 class="dev-set-section">{t('Device')} <HelpLink topic="device-settings" /></h2>
            {#each parts.device as entry (entry.address)}
                <SettingsBlock {settings} {entry} {edits} {expert} {lang} disabled={saving} {onwrites} {onstate} />
            {/each}
        {/if}
        {#each parts.channels as entry (entry.address)}
            <SettingsBlock
                {settings}
                {entry}
                {edits}
                {expert}
                {lang}
                heading={t('Channel {n}', {n: entry.index})}
                name={channelName(entry.address)}
                twin={pairs.get(entry.address)}
                disabled={saving}
                {onwrites}
                {oncopy}
                {onstate}
                settingsPath={path}
                {onmeasured}
            />
        {/each}
        {#if nothing}
            <p class="dev-muted" data-testid="settings-none">{lookup ? lookup.uiLabel(NO_PARAMETERS_KEY) : ''}</p>
        {/if}
    {/if}
    <div
        class="dev-savebar"
        data-testid="save-bar"
        data-state={saving ? 'saving' : count > 0 ? 'changed' : result ? (result.ok ? 'done' : 'failed') : 'idle'}
    >
        <span
            class="dev-savebar-text"
            class:dev-savebar-failed={result && !result.ok}
            title={saving && progress ? progressText(progress, t) : count > 0 ? summary : (result?.text ?? '')}
            data-testid="save-summary"
        >
            {#if saving && progress}
                <span data-testid="save-progress">{progressText(progress, t)}</span>
            {:else if count > 0}
                <span class="dev-savebar-dot" aria-hidden="true">●</span> {t('{count} changes', {}, count)}: {summary}
            {:else if result}
                {result.text}
            {:else}
                {t('No changes')}
            {/if}
        </span>
        <button
            type="button"
            class="hmm-button"
            disabled={count === 0 || saving}
            onclick={discard}
            data-testid="settings-discard">{t('Discard')}</button
        >
        <button
            type="button"
            class="hmm-button hmm-button-primary"
            disabled={count === 0 || saving || blocked}
            aria-busy={saving}
            onclick={save}
            data-testid="settings-apply">{t('Apply')}</button
        >
        <span
            class="dev-savebar-meter"
            aria-hidden="true"
            data-testid="save-meter"
            style:transform="scaleX({progressShare(progress)})"
        ></span>
    </div>
</div>
