<script lang="ts">
    // "Geräte anlernen" (D-16, plan §9.1, mockup 3): one dialog with a section per radio type, as
    // the WebUI has them - Homematic IP, Homematic, Homematic Wired - each with its own install
    // mode, started on its own. HmIP takes codes (SGTIN and KEY from the sticker; the whole QR text
    // pasted into either field works): the install mode then admits exactly those devices. A
    // BidCos device that holds another security key asks for it in the WebUI's words; an HmIP
    // pairing that failed is said with the system's sentence why. The devices found appear in the
    // dialog with the Posteingang's fields. Closing the dialog ends the install modes it started.
    // The codes are best scanned (plan §9.8): occulite-ui's QrScanner, a photo over plain HTTP, the
    // live viewfinder over HTTPS, one sticker after another; typing stays for the rest.
    import {onMount} from 'svelte';
    import Dialog from 'occulite-ui/components/Dialog';
    import QrScanner from 'occulite-ui/components/QrScanner';
    import {parseHmipCode} from 'homematic-device-config/engine';
    import {i18n, t} from 'occulite-ui/i18n';

    import HelpLink from '../HelpLink.svelte';
    import InboxSection from './InboxSection.svelte';
    import {ApiError, del, get, message, post} from '../api.js';
    import {displayName, type View} from './model.js';
    import {
        codeText,
        foundDevices,
        groupSgtin,
        httpsAddress,
        modeText,
        sectionTitle,
        startLabel,
        textOf,
        tick,
        topHref,
        type Section,
        type Status,
    } from './teachin.js';

    let {view, expert = false, onclose}: {view: View; expert?: boolean; onclose: () => void} = $props();

    const lang = $derived(i18n.language === 'de' ? 'de' : 'en');
    let open = $state(true);
    let status = $state<Status | null>(null);
    let loadError = $state('');
    // an error per section, and the one of the code form
    let errors = $state<Record<string, string>>({});
    let busy = $state<Record<string, boolean>>({});
    let sgtin = $state('');
    let key = $state('');
    let codeError = $state('');
    let tempKey = $state('');
    let serial = $state('');
    let notice = $state('');
    let scanNote = $state('');
    let scanFailed = $state(false);
    // over plain HTTP the live viewfinder is not there: the link to the same page over HTTPS
    const https = typeof window === 'undefined' || window.isSecureContext ? undefined : httpsAddress(topHref(window));

    const found = $derived(foundDevices(status, view.devices));

    async function read() {
        try {
            status = await get<Status>('api/v1/teach-in');
            loadError = '';
        } catch (e) {
            loadError = message(e);
        }
    }

    // the state is read every two seconds; between two reads the countdown runs on its own
    onMount(() => {
        void read();
        const poll = setInterval(() => void read(), 2000);
        const clock = setInterval(() => {
            if (status) status = tick(status, 1);
        }, 1000);
        return () => {
            clearInterval(poll);
            clearInterval(clock);
        };
    });

    async function act(id: string, fn: () => Promise<unknown>, fail: (error: string) => string) {
        if (busy[id]) return;
        busy[id] = true;
        errors[id] = '';
        try {
            await fn();
            await read();
        } catch (e) {
            errors[id] = fail(message(e));
        } finally {
            busy[id] = false;
        }
    }

    const start = (s: Section) =>
        act(
            s.id,
            () => post(`api/v1/teach-in/${s.id}/start`),
            (error) => t('The teach-in mode could not be activated: {error}', {error}),
        );
    const stop = (s: Section) =>
        act(
            s.id,
            () => post(`api/v1/teach-in/${s.id}/stop`),
            (error) => t('The teach-in mode could not be ended: {error}', {error}),
        );
    const search = () =>
        act(
            'wired',
            () => post('api/v1/teach-in/search'),
            (error) => t('Searching the devices failed: {error}', {error}),
        );
    const setKey = () =>
        act(
            'bidcos',
            async () => {
                await post('api/v1/teach-in/temp-key', {key: tempKey});
                tempKey = '';
            },
            (error) => t('The temporary security key could not be set: {error}', {error}),
        );
    const bySerial = () =>
        act(
            'serial',
            async () => {
                await post('api/v1/teach-in/serial', {serial});
                serial = '';
            },
            (error) => t('Teaching in with the serial number failed. Check the serial number. ({error})', {error}),
        );
    const remove = (code: string) =>
        act(
            'hmip',
            () => del(`api/v1/teach-in/codes/${encodeURIComponent(code)}`),
            (error) => t('The code could not be removed: {error}', {error}),
        );

    async function addCode(e: SubmitEvent) {
        e.preventDefault();
        if (busy['code']) return;
        busy['code'] = true;
        codeError = '';
        try {
            await post('api/v1/teach-in/codes', {sgtin, key});
            sgtin = '';
            key = '';
            await read();
        } catch (err) {
            const code = err instanceof ApiError ? err.code : '';
            codeError =
                code === 'sgtin'
                    ? t('That is no SGTIN: it has 24 characters, the digits 0-9 and the letters A-F.')
                    : code === 'key'
                      ? t('That is no KEY: it has 26 characters as printed on the sticker, or 32 as in the QR code.')
                      : t('The code could not be added: {error}', {error: message(err)});
        } finally {
            busy['code'] = false;
        }
    }

    // a scanned code joins the list at once; a QR code of something else is said and not taken,
    // so the viewfinder stays on it no longer than the scanner's repeat time
    async function scanned(text: string): Promise<boolean> {
        const code = parseHmipCode(text);
        if (!code) {
            scanFailed = true;
            scanNote = t('That is no Homematic IP code.');
            return false;
        }
        try {
            await post('api/v1/teach-in/codes', {sgtin: code.sgtin, key: code.key});
            scanFailed = false;
            scanNote = t('Code {sgtin} added.', {sgtin: groupSgtin(code.sgtin)});
            navigator.vibrate?.(80);
            await read();
            return true;
        } catch (err) {
            scanFailed = true;
            scanNote = t('The code could not be added: {error}', {error: message(err)});
            return false;
        }
    }

    // closing ends the install modes the dialog started; the page leaves the dialog at once, not
    // after the answer (a step elsewhere in between would be undone by a late one)
    let closed = false;
    function close() {
        if (closed) return;
        closed = true;
        open = false;
        del('api/v1/teach-in').catch(() => {
            /* the modes end by themselves after their time */
        });
        onclose();
    }
</script>

{#snippet mode(s: Section)}
    <div class="dev-ti-mode">
        <span class="dev-ti-count" class:dev-ti-active={s.remaining > 0} data-testid="ti-remaining"
            >{modeText(s.remaining, t)}</span
        >
        <button
            type="button"
            class="hmm-button dev-ti-start"
            disabled={!s.up || busy[s.id]}
            onclick={() => start(s)}
            title={s.remaining > 0 ? t('Extend') : startLabel(s.id, t)}
            data-testid="ti-start"
        >
            {s.remaining > 0 ? t('Extend') : startLabel(s.id, t)}
        </button>
        <button
            type="button"
            class="hmm-button dev-ti-stop"
            disabled={s.remaining === 0 || busy[s.id]}
            onclick={() => stop(s)}
            data-testid="ti-stop">{t('End')}</button
        >
    </div>
{/snippet}

<Dialog
    bind:open
    title={t('Teach-in devices')}
    width="820px"
    height="min(760px, calc(100vh - 32px))"
    onclose={close}
    closeLabel={t('Close')}
    testId="teach-in"
>
    <div class="dev-ti" data-testid="teach-in-body" data-loaded={status ? '' : undefined}>
        {#if loadError}<p class="dev-banner" role="alert" data-testid="ti-load-error">
                {t('The state of the teach-in could not be read: {error}', {error: loadError})}
            </p>{/if}
        {#if status && status.sections.length === 0}
            <p class="dev-muted" data-testid="ti-none">{t('The system has no radio to teach devices in with.')}</p>
        {/if}
        {#each status?.sections ?? [] as s (s.id)}
            <section
                class="dev-ti-section"
                data-testid="ti-section"
                data-section={s.id}
                aria-labelledby="dev-ti-{s.id}"
            >
                <h3 class="dev-ti-title" id="dev-ti-{s.id}">{sectionTitle(s.id)}</h3>
                {#if !s.up}
                    <p class="dev-banner" data-testid="ti-down">
                        {t('{family} cannot be reached at the moment.', {family: sectionTitle(s.id)})}
                    </p>
                {/if}
                {#if s.id === 'hmip'}
                    {@render mode(s)}
                    <p class="dev-muted dev-ti-hint">
                        {t(
                            'Start the teach-in mode, then activate the teach-in mode of the device (system button, or insert its batteries).',
                        )}
                    </p>
                    <div class="dev-ti-scan" data-testid="ti-scan">
                        <QrScanner
                            continuous
                            onresult={scanned}
                            photoLabel={t('Take a photo of the code')}
                            cameraLabel={t('Scan the code')}
                            testId="ti-qr"
                        />
                        {#if https}
                            <p class="dev-muted dev-ti-hint">
                                <a href={https} target="_top" data-testid="ti-https"
                                    >{t('Open the HTTPS address for the live scanner')}</a
                                >
                            </p>
                        {/if}
                        <p
                            class="dev-ti-scan-note"
                            class:dev-ti-failed={scanFailed}
                            role="status"
                            title={scanNote}
                            data-testid="ti-scan-note"
                        >
                            {scanNote}
                        </p>
                    </div>
                    <form class="dev-ti-code" onsubmit={addCode} aria-label={t('Teach-in with the code of the device')}>
                        <label class="dev-ti-field"
                            ><span>SGTIN</span><input
                                class="hmm-input"
                                autocomplete="off"
                                spellcheck="false"
                                bind:value={sgtin}
                                data-testid="ti-sgtin"
                            /></label
                        >
                        <label class="dev-ti-field"
                            ><span>KEY</span><input
                                class="hmm-input"
                                autocomplete="off"
                                spellcheck="false"
                                bind:value={key}
                                data-testid="ti-key"
                            /></label
                        >
                        <button
                            type="submit"
                            class="hmm-button dev-ti-add"
                            disabled={busy['code'] || !(sgtin.trim() || key.trim())}
                            data-testid="ti-add">{t('Add')}</button
                        >
                    </form>
                    <p class="dev-muted dev-ti-hint">
                        {status?.keyserver_mode === 'LOCAL'
                            ? t(
                                  'The system teaches Homematic IP devices in without the key server: give the code of a device whose key the system does not have yet.',
                              )
                            : t(
                                  'The code is only needed when the system has no internet access or the key is not found by itself. Pasting the whole QR text is enough.',
                              )}
                        <HelpLink topic="device-teach-in" />
                    </p>
                    {#if codeError}<p class="dev-banner" role="alert" data-testid="ti-code-error">{codeError}</p>{/if}
                    {#if s.codes?.length}
                        <ul class="dev-ti-codes">
                            {#each s.codes as c (c.sgtin)}
                                <li
                                    class="dev-ti-coderow"
                                    data-testid="ti-code"
                                    data-sgtin={c.sgtin}
                                    data-state={c.state}
                                >
                                    <span class="dev-ti-sgtin">{groupSgtin(c.sgtin)}</span>
                                    <span
                                        class="dev-ti-codestate dev-ti-{c.state}"
                                        title={codeText(c, lang, t)}
                                        data-testid="ti-code-state">{codeText(c, lang, t)}</span
                                    >
                                    <button
                                        type="button"
                                        class="hmm-button dev-ti-remove"
                                        disabled={busy['hmip']}
                                        onclick={() => remove(c.sgtin)}
                                        data-testid="ti-code-remove">{t('Remove')}</button
                                    >
                                </li>
                            {/each}
                        </ul>
                    {/if}
                {:else if s.id === 'bidcos'}
                    {@render mode(s)}
                    <p class="dev-muted dev-ti-hint">
                        {t('Start the teach-in mode, then activate the teach-in mode of the device.')}
                    </p>
                    {#if s.mismatch}
                        <div class="dev-ti-mismatch" role="alert" data-testid="ti-mismatch">
                            <strong>{t('Teach-in devices - confirmation prompt')}</strong>
                            <p>
                                {t(
                                    'Maybe an unknown security key is allocated to the device {serial}. Enter the security key of the device and activate the teach-in mode again.',
                                    {serial: s.mismatch},
                                )}
                            </p>
                            <form class="dev-ti-keyform" onsubmit={(e) => (e.preventDefault(), setKey())}>
                                <label class="dev-ti-field"
                                    ><span>{t('Security key:')}</span><input
                                        class="hmm-input"
                                        type="password"
                                        autocomplete="off"
                                        bind:value={tempKey}
                                        data-testid="ti-temp-key"
                                    /></label
                                >
                                <button
                                    type="submit"
                                    class="hmm-button"
                                    disabled={busy['bidcos'] || !tempKey}
                                    data-testid="ti-temp-key-set">{t('Set security key and try again')}</button
                                >
                            </form>
                        </div>
                    {/if}
                    {#if expert}
                        <div class="dev-ti-expert" data-testid="ti-serial-box">
                            <h4 class="dev-ti-subtitle">
                                {t('Teach-in device with serial number')}
                                <span class="dev-expert-badge">{t('Expert')}</span>
                            </h4>
                            <form class="dev-ti-keyform" onsubmit={(e) => (e.preventDefault(), bySerial())}>
                                <label class="dev-ti-field"
                                    ><span>{t('Serial number')}</span><input
                                        class="hmm-input"
                                        autocomplete="off"
                                        spellcheck="false"
                                        bind:value={serial}
                                        data-testid="ti-serial"
                                    /></label
                                >
                                <button
                                    type="submit"
                                    class="hmm-button"
                                    disabled={busy['serial'] || !serial.trim()}
                                    data-testid="ti-serial-add">{t('Teach-in device')}</button
                                >
                            </form>
                            {#if errors['serial']}<p class="dev-banner" role="alert" data-testid="ti-serial-error">
                                    {errors['serial']}
                                </p>{/if}
                        </div>
                    {/if}
                {:else}
                    <div class="dev-ti-mode">
                        <span class="dev-ti-count" data-testid="ti-searched"
                            >{busy['wired']
                                ? t('Devices are being searched.')
                                : s.searched === undefined
                                  ? ''
                                  : s.searched === 1
                                    ? t('One device found.')
                                    : t('{n} devices found.', {n: s.searched})}</span
                        >
                        <button
                            type="button"
                            class="hmm-button dev-ti-start"
                            disabled={!s.up || busy['wired']}
                            onclick={search}
                            data-testid="ti-search">{t('Search HM Wired devices')}</button
                        >
                    </div>
                    <p class="dev-muted dev-ti-hint">
                        {t(
                            'Many Homematic Wired devices are taught in by themselves: activate the teach-in mode at the device. The others are found by the search.',
                        )}
                    </p>
                {/if}
                {#if errors[s.id]}<p class="dev-banner" role="alert" data-testid="ti-error">{errors[s.id]}</p>{/if}
            </section>
        {/each}
        {#if status?.failures.length}
            <section class="dev-ti-section" data-testid="ti-failures">
                <h3 class="dev-ti-title">{t('Not taught in')}</h3>
                <ul class="dev-ti-codes">
                    {#each status.failures as f (f.sgtin)}
                        <li class="dev-ti-failure" data-testid="ti-failure" data-sgtin={f.sgtin}>
                            {textOf(f.message, lang) || groupSgtin(f.sgtin)}
                        </li>
                    {/each}
                </ul>
            </section>
        {/if}
        {#if notice}<p class="dev-notice" role="status" data-testid="ti-notice">{notice}</p>{/if}
        {#if found.fresh.length}
            <InboxSection {view} devices={found.fresh} title={t('Found')} ondone={(text) => (notice = text)} />
        {/if}
        {#if found.done.length}
            <p class="dev-muted" data-testid="ti-done">
                {t('Taught in: {names}', {names: found.done.map(displayName).join(', ')})}
            </p>
        {/if}
    </div>
    {#snippet buttons()}
        <span class="dev-muted dev-ti-foot">{t('Devices without a name stay in the inbox.')}</span>
        <button type="button" class="hmm-button" onclick={close} data-testid="ti-close">{t('Close')}</button>
    {/snippet}
</Dialog>
