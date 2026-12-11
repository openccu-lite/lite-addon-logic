<script lang="ts">
    // The addon's settings: the location, for sunrise and sunset of the astro time modules; the
    // pause between write commands, the loop guard and how often the state goes to storage. Each
    // group saves the whole settings with
    // its own part changed.
    import {i18n, t} from 'occulite-ui/i18n';

    import AssistantSection from './AssistantSection.svelte';
    import HelpLink from './HelpLink.svelte';
    import LocationMap from './LocationMap.svelte';
    import RemoteSection from './RemoteSection.svelte';
    import ReplaceSection from './ReplaceSection.svelte';
    import SecretsSection from './SecretsSection.svelte';
    import {setExpert, userPrefs} from './prefs.svelte.js';
    import {GEO_MESSAGES, TILE_HOST, askBrowser, fieldsOf, geoEnvironment, geoState, parseCoordinate, pointOf, standaloneLabel, standaloneUrl, type GeoFailure, type GeoState} from './location.js';
    import type {AssistantConfig} from './assistant.js';
    import {CHANGES_CHOICES, RUNTIME, intervalText, runtimeFormOf, runtimeOf, saveChoices, wallTime, writtenText, type Overview, type RuntimeForm, type Settings} from './model.js';

    let {overview, onsave, onchanged, onassistant}: {overview: Overview; onsave: (s: Settings) => Promise<string>; onchanged: () => void; onassistant?: (c: AssistantConfig) => void} = $props();

    const programNames = $derived(Object.fromEntries(overview.programs.map((p) => [p.program.key, p.program.name])));

    // the fields follow the stored location until somebody types
    let latitude = $state('');
    let longitude = $state('');
    let touched = $state(false);
    let error = $state('');
    let saved = $state('');
    const stored = $derived(overview.settings.location);
    $effect(() => {
        if (!touched) {
            latitude = stored ? String(stored.latitude) : '';
            longitude = stored ? String(stored.longitude) : '';
        }
    });

    // the browser's location: asked on the button, never on its own. Why it cannot be asked (a
    // page over plain HTTP, the system's page around this one, a browser without it) is said on
    // the button's line, with the way out where there is one
    let asking = $state(false);
    let geoProblem = $state<Exclude<GeoState, 'ok'> | GeoFailure | ''>('');
    let geoFramed = $state(false);
    const wayOutOf = $derived(geoProblem === 'insecure' ? 'insecure' : geoProblem === 'policy' || (geoProblem === 'denied' && geoFramed) ? 'policy' : null);
    const wayOut = $derived(wayOutOf ? {href: standaloneUrl(window.location, wayOutOf), label: standaloneLabel(wayOutOf)} : null);

    function take(lat: number, lon: number) {
        const f = fieldsOf(lat, lon);
        latitude = f.latitude;
        longitude = f.longitude;
        touched = true;
        error = '';
    }

    async function useBrowser() {
        saved = '';
        error = '';
        geoProblem = '';
        const env = geoEnvironment();
        geoFramed = env.framed;
        const state = geoState(env);
        if (state !== 'ok') {
            geoProblem = state;
            return;
        }
        asking = true;
        const answer = await askBrowser(navigator.geolocation);
        asking = false;
        if ('failure' in answer) {
            geoProblem = answer.failure;
            return;
        }
        take(answer.point.latitude, answer.point.longitude);
        saved = t("The browser's location is entered: Save keeps it.");
    }

    // the map: there only while it is open - its tiles come from a third party, so nothing of it
    // is loaded before the user asks for it
    let mapOpen = $state(false);
    let map = $state<ReturnType<typeof LocationMap> | null>(null);
    const point = $derived(pointOf(latitude, longitude));

    function picked(lat: number, lon: number) {
        take(lat, lon);
        geoProblem = '';
        saved = t('The point is entered: Save keeps it.');
    }

    async function save(e: Event) {
        e.preventDefault();
        saved = '';
        geoProblem = '';
        const lat = parseCoordinate(latitude);
        const lon = parseCoordinate(longitude);
        if (Number.isNaN(lat) || Number.isNaN(lon)) {
            error = t('Latitude and longitude are numbers, like 52.52 and 13.405.');
            return;
        }
        error = await onsave({...overview.settings, location: {latitude: lat, longitude: lon}});
        if (!error) {
            touched = false;
            saved = t('The location was saved.');
        }
    }

    async function clear() {
        saved = '';
        geoProblem = '';
        error = await onsave({...overview.settings, location: undefined});
        if (!error) {
            touched = false;
            saved = t('The location was removed.');
            map?.home();
        }
    }

    // the pause between write commands and the loop guard: the fields follow what is stored
    // until somebody types
    let runtime = $state<RuntimeForm>({pacing: '', runs: '', window: '', pause: '', save: '', changes: ''});
    let runtimeTouched = $state(false);
    let runtimeError = $state('');
    let runtimeSaved = $state('');
    const standard = runtimeFormOf({});
    $effect(() => {
        if (!runtimeTouched) runtime = runtimeFormOf(overview.settings);
    });
    const isStandard = $derived(JSON.stringify(runtimeFormOf(overview.settings)) === JSON.stringify(standard) && !runtimeTouched);

    async function storeRuntime(form: RuntimeForm) {
        runtimeSaved = '';
        const parsed = runtimeOf(form);
        if (parsed.error) {
            runtimeError = parsed.error;
            return;
        }
        runtimeError = await onsave({location: overview.settings.location, pacing_ms: parsed.pacing_ms, loop_guard: parsed.loop_guard, save_minutes: parsed.save_minutes, changes_minutes: parsed.changes_minutes});
        if (!runtimeError) {
            runtimeTouched = false;
            runtimeSaved = t('The settings were saved.');
        }
    }
</script>

<section class="lgc-section" data-testid="settings">
    <div class="lgc-section-head lgc-head-tight">
        <h2>{t('Location')}</h2>
        <HelpLink topic="time-location" />
    </div>
    <p class="lgc-muted">{t("Where the system stands: sunrise and sunset of the astro time modules and the sun's position (the system values sun azimuth and sun elevation) are computed for it.")}</p>
    <form class="lgc-settings-form" onsubmit={save}>
        <label class="lgc-field">
            <span>{t('Latitude')}</span>
            <input class="hmm-input" type="text" inputmode="decimal" bind:value={latitude} oninput={() => (touched = true)} placeholder="52.52" data-testid="latitude" />
            <span class="lgc-muted lgc-small">{t('degrees, north positive')}</span>
        </label>
        <label class="lgc-field">
            <span>{t('Longitude')}</span>
            <input class="hmm-input" type="text" inputmode="decimal" bind:value={longitude} oninput={() => (touched = true)} placeholder="13.405" data-testid="longitude" />
            <span class="lgc-muted lgc-small">{t('degrees, east positive')}</span>
        </label>
        <!-- the two other ways to the numbers; the buttons keep their words whatever happens -->
        <div class="lgc-actions lgc-location-tools">
            <button class="hmm-button" type="button" onclick={useBrowser} disabled={asking} data-testid="browser-location">{t("Use the browser's location")}</button>
            <button class="hmm-button" type="button" onclick={() => (mapOpen = !mapOpen)} aria-expanded={mapOpen} aria-controls="lgc-location-map" data-testid="toggle-map"><span class="lgc-map-chevron" aria-hidden="true">{mapOpen ? '▾' : '▸'}</span> {t('Set on a map')}</button>
            <HelpLink topic="time-location-map" />
        </div>
        <p class="lgc-muted lgc-small lgc-location-note" data-testid="map-note">{t('The map comes from {host}: the browser fetches its tiles there once the map is opened, and not before.', {host: TILE_HOST})}</p>
        {#if mapOpen}
            <div class="lgc-location-map" id="lgc-location-map">
                <LocationMap bind:this={map} {point} onpick={picked} />
                <p class="lgc-muted lgc-small">{t('A click on the map sets the point, the marker can be dragged. Save keeps it.')}</p>
            </div>
        {/if}
        <div class="lgc-actions">
            <button class="hmm-button lgc-primary" type="submit" data-testid="save-location">{t('Save')}</button>
            <button class="hmm-button" type="button" onclick={clear} disabled={!stored} data-testid="clear-location">{t('Remove the location')}</button>
        </div>
        <!-- one line that is always there: the page does not jump when a message comes -->
        <p class="lgc-settings-message lgc-location-message" role="status" data-testid="settings-message">
            {#if error}<span class="lgc-bad">{error}</span>{:else if asking}{t('The browser is asked for its location…')}{:else if geoProblem}<span class="lgc-bad" data-testid="geo-problem" data-reason={geoProblem}>{t(GEO_MESSAGES[geoProblem])}</span>{#if wayOut?.href}{' '}<a href={wayOut.href} target="_blank" rel="noopener" data-testid="geo-way-out">{t(wayOut.label)}</a>{/if}{:else if saved}{saved}{:else if !stored}{t("No location is set: the astro time modules do not trigger, and the sun's position has no value.")}{:else}&nbsp;{/if}
        </p>
    </form>
    <div class="lgc-kv lgc-kv-compact">
        <span>{t('System time')} <HelpLink topic="time-clock" /></span>
        <span data-testid="system-time">{wallTime(overview.now, i18n.language)}</span>
    </div>
</section>

<section class="lgc-section" data-testid="settings-runtime">
    <form class="lgc-settings-form" onsubmit={(e) => { e.preventDefault(); storeRuntime(runtime); }}>
        <div class="lgc-section-head lgc-head-tight lgc-settings-group">
            <h2>{t('Write commands')}</h2>
            <HelpLink topic="pacing" />
        </div>
        <p class="lgc-muted lgc-settings-group">{t('Programs send their write commands to radio devices one after the other, with this pause between two: a program that switches much must not flood the air.')}</p>
        <label class="lgc-field">
            <span>{t('Pause between write commands')}</span>
            <input class="hmm-input lgc-num-input" type="text" inputmode="numeric" bind:value={runtime.pacing} oninput={() => (runtimeTouched = true)} placeholder={standard.pacing} data-testid="pacing" />
            <span class="lgc-muted lgc-small">{t('milliseconds')} ({RUNTIME.pacing.min}–{RUNTIME.pacing.max})</span>
        </label>
        <div class="lgc-section-head lgc-head-tight lgc-settings-group">
            <h2>{t('Loop guard')}</h2>
            <HelpLink topic="loop-guard" />
        </div>
        <p class="lgc-muted lgc-settings-group">{t('A program that runs more often than this is paused and marked: usually it writes what it triggers on.')}</p>
        <label class="lgc-field">
            <span>{t('Runs')}</span>
            <input class="hmm-input lgc-num-input" type="text" inputmode="numeric" bind:value={runtime.runs} oninput={() => (runtimeTouched = true)} placeholder={standard.runs} data-testid="loop-runs" />
            <span class="lgc-muted lgc-small">{t('times')} ({RUNTIME.runs.min}–{RUNTIME.runs.max})</span>
        </label>
        <label class="lgc-field">
            <span>{t('Within')}</span>
            <input class="hmm-input lgc-num-input" type="text" inputmode="numeric" bind:value={runtime.window} oninput={() => (runtimeTouched = true)} placeholder={standard.window} data-testid="loop-window" />
            <span class="lgc-muted lgc-small">{t('seconds')} ({RUNTIME.window.min}–{RUNTIME.window.max})</span>
        </label>
        <label class="lgc-field">
            <span>{t('Pause')}</span>
            <input class="hmm-input lgc-num-input" type="text" inputmode="numeric" bind:value={runtime.pause} oninput={() => (runtimeTouched = true)} placeholder={standard.pause} data-testid="loop-pause" />
            <span class="lgc-muted lgc-small">{t('seconds')} ({RUNTIME.pause.min}–{RUNTIME.pause.max})</span>
        </label>
        <div class="lgc-section-head lgc-head-tight lgc-settings-group">
            <h2>{t('Writing to storage')}</h2>
            <HelpLink topic="storage" />
        </div>
        <p class="lgc-muted lgc-settings-group">{t('What must not be lost - a delay, an alarm, what you enter - is written within seconds, and so is a value a program changed; when programs change values all the time, they are written at the pace set here. Everything else comes back by itself after a power cut (the counting of device helpers, computed values) and is written at the interval and when the addon stops: every write wears a memory card.')}</p>
        <label class="lgc-field">
            <span>{t('Changed values at the latest after')}</span>
            <select class="hmm-input lgc-save-select" bind:value={runtime.changes} onchange={() => (runtimeTouched = true)} data-testid="changes-every">
                {#each saveChoices(runtime.changes, CHANGES_CHOICES) as minutes (minutes)}
                    <option value={String(minutes)}>{intervalText(minutes)}{minutes === RUNTIME.changes.standard ? ` (${t('default')})` : ''}</option>
                {/each}
            </select>
            <span class="lgc-muted lgc-small">{t('when programs change values all the time; never longer than the interval below')}</span>
        </label>
        <label class="lgc-field">
            <span>{t('Write everything else every')}</span>
            <select class="hmm-input lgc-save-select" bind:value={runtime.save} onchange={() => (runtimeTouched = true)} data-testid="save-every">
                {#each saveChoices(runtime.save) as minutes (minutes)}
                    <option value={String(minutes)}>{intervalText(minutes)}{minutes === RUNTIME.save.standard ? ` (${t('default')})` : ''}</option>
                {/each}
            </select>
            <span class="lgc-muted lgc-small">{t('one minute to one day')}</span>
        </label>
        <!-- one line that is always there, whatever its figures are -->
        <p class="lgc-muted lgc-small lgc-settings-group lgc-written" data-testid="written">{writtenText(overview.written, i18n.language) || '\u00a0'}</p>
        <div class="lgc-actions">
            <button class="hmm-button lgc-primary" type="submit" data-testid="save-runtime">{t('Save')}</button>
            <button class="hmm-button" type="button" onclick={() => storeRuntime(standard)} disabled={isStandard} data-testid="reset-runtime">{t('Back to the defaults')}</button>
        </div>
        <p class="lgc-settings-message" role="status" data-testid="runtime-message">
            {#if runtimeError}<span class="lgc-bad">{runtimeError}</span>{:else if runtimeSaved}{runtimeSaved}{:else}&nbsp;{/if}
        </p>
    </form>
</section>

<section class="lgc-section" data-testid="settings-links">
    <div class="lgc-section-head lgc-head-tight">
        <h2>{t('Direct links')}</h2>
        <HelpLink topic="links-expert" />
    </div>
    <label class="lgc-check">
        <input type="checkbox" checked={userPrefs.expert} onchange={(e) => setExpert(e.currentTarget.checked)} data-testid="links-expert-switch" />
        {t('Expert view for direct links')}
    </label>
    <p class="lgc-muted lgc-small">{t("Shows a device's own links, the central unit's virtual keys as senders, addresses and channel types, the channel numbers of A, B and C, and every value of a link. It changes what is shown, never what is checked.")}</p>
    <p class="lgc-muted lgc-small" data-testid="links-expert-kept">{userPrefs.kept === 'account' ? t('Kept with your user account: it follows you to every browser.') : t('This session has no user account: the switch is kept in this browser.')}</p>
</section>

<SecretsSection programs={programNames} />
<ReplaceSection tick={overview.now} {onchanged} />
<RemoteSection tick={overview.now} {onchanged} />
<AssistantSection onchanged={onassistant} />
