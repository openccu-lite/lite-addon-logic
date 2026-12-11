<script lang="ts">
    // The Posteingang (D-14, plan §6 flow 2, mockup 1): the new devices - those without a name -
    // as a section on top of the list: picture, type, name, room, function, the optional
    // Funktionstest and "Fertig"; "Alle fertig" for all of them. The channels take the device's
    // name, room and function over unless the user unticks it or gives a channel its own. A
    // device leaves the Posteingang when "Fertig" has written it; the notice that confirms it
    // undoes it.
    import {i18n, t} from 'occulite-ui/i18n';

    import DevicePicture from './DevicePicture.svelte';
    import HelpLink from '../HelpLink.svelte';
    import {message, post} from '../api.js';
    import {channelPlaceholder, itemOf, LIKE_DEVICE, shownPath, type Draft} from './inbox.js';
    import {descriptionOf, displayName, nodeName, type Device, type View} from './model.js';

    // title: the section's heading - "Posteingang" on the list, "Gefunden" in the teach-in dialog
    let {
        view,
        devices,
        ondone,
        title = '',
    }: {view: View; devices: Device[]; ondone: (text: string, undo: string) => void; title?: string} = $props();

    const lang = $derived(i18n.language === 'de' ? 'de' : 'en');

    // what the user typed, by device; kept while the model reloads
    let drafts = $state<Record<string, Draft>>({});
    let open = $state<Record<string, boolean>>({});
    let busy = $state(false);
    let error = $state('');

    type TestState = 'idle' | 'running' | 'ok' | 'no-answer' | 'failed';
    let tests = $state<Record<string, TestState>>({});
    const running: Record<string, AbortController> = {};

    function draft(id: string): Draft {
        drafts[id] ??= {};
        return drafts[id];
    }

    function channelDraft(id: string, index: number) {
        const d = draft(id);
        d.channels ??= {};
        d.channels[index] ??= {};
        return d.channels[index];
    }

    async function done(list: Device[]) {
        if (busy || list.length === 0) return;
        busy = true;
        error = '';
        try {
            const res = await post<{revision: number; undo: string}>('api/v1/devices/inbox', {
                devices: list.map((d) => itemOf(d, drafts[d.id])),
            });
            const [first] = list;
            const text =
                list.length === 1 && first
                    ? t('"{name}" is done.', {name: drafts[first.id]?.name?.trim() || displayName(first)})
                    : t('{n} devices are done.', {n: list.length});
            for (const d of list) {
                delete drafts[d.id];
                delete open[d.id];
            }
            ondone(text, res.undo);
        } catch (e) {
            error = message(e);
        } finally {
            busy = false;
        }
    }

    async function test(d: Device) {
        if (tests[d.id] === 'running') {
            running[d.id]?.abort();
            return;
        }
        const ac = new AbortController();
        running[d.id] = ac;
        tests[d.id] = 'running';
        try {
            const res = await post<{kind: string; result: 'ok' | 'no-answer'}>(
                `api/v1/devices/${encodeURIComponent(d.interface)}/${encodeURIComponent(d.address)}/test`,
                {},
                ac.signal,
            );
            tests[d.id] = res.result;
        } catch (e) {
            tests[d.id] = ac.signal.aborted ? 'idle' : 'failed';
        } finally {
            delete running[d.id];
        }
    }

    // the running tests end with the page
    $effect(() => () => {
        for (const ac of Object.values(running)) ac.abort();
    });

    const testText = (d: Device, s: TestState) => {
        switch (s) {
            case 'running':
                return d.test === 'sensor' ? t('Please operate the device.') : t('Switching…');
            case 'ok':
                return t('Answer received');
            case 'no-answer':
                return t('No answer');
            case 'failed':
                return t('Test failed');
        }
        return '';
    };
</script>

{#snippet nodeSelect(
    label: string,
    nodes: View['rooms'],
    value: string,
    onchange: (v: string) => void,
    testId: string,
    like: boolean,
    none: string,
)}
    <select
        class="hmm-input dev-select"
        aria-label={label}
        {value}
        onchange={(e) => onchange((e.currentTarget as HTMLSelectElement).value)}
        data-testid={testId}
    >
        {#if like}<option value={LIKE_DEVICE}>{t('As the device')}</option>{/if}
        <option value="">{none}</option>
        {#each nodes as n (n.id)}<option value={n.id}>{nodeName(nodes, n.id, lang)}</option>{/each}
    </select>
{/snippet}

<section class="dev-inbox" data-testid="inbox" aria-labelledby="dev-inbox-title">
    <div class="dev-bar">
        <h2 class="dev-group-title" id="dev-inbox-title">
            <span>{title || t('Inbox')}</span> <span class="dev-muted">{devices.length}</span>
            <HelpLink topic="device-inbox" />
        </h2>
        <button
            type="button"
            class="hmm-button"
            disabled={busy}
            onclick={() => done(devices)}
            data-testid="inbox-all-done">{t('All done')}</button
        >
    </div>
    {#if error}<p class="dev-banner" role="alert" data-testid="inbox-error">
            {t('The names could not be written: {error}', {error})}
        </p>{/if}
    <ul class="dev-inbox-list">
        {#each devices as d (d.id)}
            {@const dr = drafts[d.id]}
            {@const state = tests[d.id] ?? 'idle'}
            <li class="dev-inbox-item" data-testid="inbox-item" data-id={d.id}>
                <div class="dev-inbox-row">
                    <DevicePicture device={d} />
                    <div class="dev-inbox-type">
                        <span class="dev-inbox-typename" title={d.type}>{d.type}</span>
                        <span class="dev-desc" title={descriptionOf(d, lang)}>{descriptionOf(d, lang)}</span>
                    </div>
                    <input
                        class="hmm-input dev-inbox-name"
                        aria-label={t('Name')}
                        placeholder={displayName(d)}
                        value={dr?.name ?? ''}
                        oninput={(e) => (draft(d.id).name = (e.currentTarget as HTMLInputElement).value)}
                        onkeydown={(e) => e.key === 'Enter' && done([d])}
                        data-testid="inbox-name"
                    />
                    {@render nodeSelect(
                        t('Room'),
                        view.rooms,
                        shownPath(dr?.room, d.rooms),
                        (v) => (draft(d.id).room = v),
                        'inbox-room',
                        false,
                        t('dev.No room'),
                    )}
                    {@render nodeSelect(
                        t('dev.Function'),
                        view.functions,
                        shownPath(dr?.func, d.functions),
                        (v) => (draft(d.id).func = v),
                        'inbox-function',
                        false,
                        t('No function'),
                    )}
                    <div class="dev-inbox-test">
                        {#if d.test}
                            <button
                                type="button"
                                class="hmm-button dev-test-button"
                                onclick={() => test(d)}
                                title={t('Function test')}
                                data-testid="inbox-test">{state === 'running' ? t('Cancel') : t('Test')}</button
                            >
                        {/if}
                        <span
                            class="dev-test-result dev-test-{state}"
                            title={testText(d, state)}
                            aria-live="polite"
                            data-testid="inbox-test-result">{testText(d, state)}</span
                        >
                    </div>
                    <button
                        type="button"
                        class="hmm-button dev-done"
                        disabled={busy}
                        onclick={() => done([d])}
                        data-testid="inbox-done">{t('Done')}</button
                    >
                </div>
                {#if d.channel_list.length > 0}
                    <details class="dev-inbox-channels" bind:open={open[d.id]}>
                        <summary data-testid="inbox-channels-toggle"
                            >{t('Channels ({n})', {n: d.channel_list.length})}</summary
                        >
                        <label class="dev-inbox-inherit">
                            <input
                                type="checkbox"
                                checked={dr?.inherit !== false}
                                onchange={(e) => (draft(d.id).inherit = (e.currentTarget as HTMLInputElement).checked)}
                                data-testid="inbox-inherit"
                            />
                            <span>{t('The channels take over the name, room and function of the device')}</span>
                        </label>
                        <table class="dev-table dev-channel-table">
                            <tbody>
                                {#each d.channel_list as c (c.index)}
                                    {@const cd = dr?.channels?.[c.index]}
                                    <tr data-testid="inbox-channel" data-index={c.index}>
                                        <td class="dev-channel-no">{t('Channel {n}', {n: c.index})}</td>
                                        <td>
                                            <input
                                                class="hmm-input dev-inbox-name"
                                                aria-label={t('Name of channel {n}', {n: c.index})}
                                                placeholder={channelPlaceholder(d, dr, c.index)}
                                                value={cd?.name ?? ''}
                                                oninput={(e) =>
                                                    (channelDraft(d.id, c.index).name = (
                                                        e.currentTarget as HTMLInputElement
                                                    ).value)}
                                                data-testid="inbox-channel-name"
                                            />
                                        </td>
                                        <td
                                            >{@render nodeSelect(
                                                t('Room'),
                                                view.rooms,
                                                cd?.room ??
                                                    (dr?.inherit !== false
                                                        ? LIKE_DEVICE
                                                        : shownPath(undefined, c.rooms)),
                                                (v) => (channelDraft(d.id, c.index).room = v),
                                                'inbox-channel-room',
                                                dr?.inherit !== false,
                                                t('dev.No room'),
                                            )}</td
                                        >
                                        <td
                                            >{@render nodeSelect(
                                                t('dev.Function'),
                                                view.functions,
                                                cd?.func ??
                                                    (dr?.inherit !== false
                                                        ? LIKE_DEVICE
                                                        : shownPath(undefined, c.functions)),
                                                (v) => (channelDraft(d.id, c.index).func = v),
                                                'inbox-channel-function',
                                                dr?.inherit !== false,
                                                t('No function'),
                                            )}</td
                                        >
                                    </tr>
                                {/each}
                            </tbody>
                        </table>
                    </details>
                {/if}
            </li>
        {/each}
    </ul>
</section>
