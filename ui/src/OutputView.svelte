<script lang="ts">
    // "What drives this output?": an actuator output with its virtual channels A, B and C - each
    // with its level, its rule and what feeds it (links, the device's own keys, its week program,
    // Logic programs) - the chain that combines them and the result the output reports. A session
    // at "configure" changes a channel's rule here (with the truth table before and after) and, in
    // the expert view, moves the device's own keys from A to C; one at "operate" sets a channel's
    // level (the rescue for a stuck B or C). The power-up action is set on the device page.
    import {i18n, t} from 'occulite-ui/i18n';

    import {untrack} from 'svelte';
    import HelpLink from './HelpLink.svelte';
    import PendingNotice from './PendingNotice.svelte';
    import {ApiError, get, post} from './api.js';
    import {linkLineText, linkWarningText, type LinkLine, type LinkWarning} from './assistant.js';
    import type {Plan, PlanResult} from './link-edit.js';
    import {feederText, formula, levelText, outputDevices, outputNames, powerupText, reportTime, roleText, ruleWord, type Output, type OutputChannel} from './links.js';
    import {keepsOff, keyMoves, levelPlan, pairLabels, parsePercent, previewRule, type Change} from './output-edit.js';
    import {userPrefs} from './prefs.svelte.js';

    let {
        iface,
        id,
        tier = '',
        rule: ruleFor = '',
        onback,
        onlink,
        onprogram,
    }: {
        iface: string;
        id: string;
        /** The session's tier (the link list's): configure and above change rules, operate sets levels. */
        tier?: string;
        /** A virtual channel whose rule editor opens at once (from the link editor's question). */
        rule?: string;
        onback: () => void;
        onlink: (item: string) => void;
        onprogram?: (key: string) => void;
    } = $props();

    const canChange = $derived(tier === 'administer' || tier === 'configure');
    const canLevel = $derived(canChange || tier === 'operate');
    const expert = $derived(userPrefs.expert);
    const message = (e: unknown) => (e instanceof Error ? e.message : String(e));

    let out = $state<Output | null>(null);
    let error = $state('');
    let reloads = $state(0);
    $effect(() => {
        void reloads;
        const url = `api/v1/outputs/${encodeURIComponent(iface)}/${encodeURIComponent(id)}?lang=${i18n.language === 'de' ? 'de' : 'en'}`;
        get<Output>(url).then(
            (o) => {
                out = o;
                error = '';
            },
            (e: unknown) => (error = e instanceof ApiError && e.status === 404 ? t('This output is not there (any more).') : message(e)),
        );
    });

    const title = $derived(out ? out.transmitter_name || out.channels.find((c) => c.letter === 'A')?.name || out.device_name || out.id : '');
    const ruleTitle = (c: OutputChannel) => [c.rule_label && c.rule_text ? `${c.rule_label}: ${c.rule_text}` : (c.rule_text ?? ''), c.rule_2_text ? `${c.rule_2_label ?? ''}: ${c.rule_2_text}` : ''].filter(Boolean).join('\n');
    // a blind's height and slats (or a light's two values) get a column each, under one heading
    const pairs = $derived(!!out && out.channels.some((c) => c.level_2 || c.rule_2));
    const labels = $derived(pairLabels(out?.family ?? ''));
    const lettered = $derived(out ? out.channels.filter((c) => c.letter) : []);
    const editable = (c: OutputChannel) => canChange && (c.rule_options?.length ?? 0) > 0;

    // the one editor open at a time: a channel's rule or level, or the keys' move
    let editing = $state<{kind: 'rule' | 'level' | 'move'; address: string} | null>(null);
    // the output and channel whose editor was opened that way (once per arrival, also when the
    // view stays mounted and only the address changes)
    let opened = '';
    $effect(() => {
        // the link editor's "is the rule right?" opens the rule of that channel at once
        const key = `${iface}/${id}/${ruleFor}`;
        if (out && out.interface === iface && out.id === id && ruleFor && opened !== key && canChange) {
            opened = key;
            const c = out.channels.find((x) => x.address === ruleFor);
            if (c && editable(c)) openRule(c);
        }
    });
    const editingChannel = $derived(out && editing ? out.channels.find((c) => c.address === editing!.address) : undefined);

    let busy = $state(false);
    let failure = $state('');
    let done = $state('');
    let later = $state(false);
    let undoPlan = $state<Plan | null>(null);

    function close() {
        editing = null;
        failure = '';
    }
    function reset() {
        failure = '';
        done = '';
        later = false;
        undoPlan = null;
    }
    // another output in the same view: nothing of the last one's editing stays open
    $effect(() => {
        void `${iface}/${id}`;
        untrack(() => {
            editing = null;
            reset();
        });
    });

    // the rule
    let chosen = $state('');
    let chosen2 = $state('');
    function openRule(c: OutputChannel) {
        reset();
        chosen = c.rule ?? '';
        chosen2 = c.rule_2 ?? '';
        editing = {kind: 'rule', address: c.address};
    }
    // the WebUI's words mostly start with the rule's name already: "AND_INVERS (AND with …)"
    const optionText = (o: {rule: string; text?: string}) => (!o.text ? ruleWord(o.rule) : o.text.startsWith(ruleWord(o.rule)) ? o.text : `${ruleWord(o.rule)} - ${o.text}`);
    const options = (list: {rule: string; text?: string}[] | undefined, current: string | undefined) => {
        const all = [...(list ?? [])];
        if (current && !all.some((o) => o.rule === current)) all.unshift({rule: current});
        return all;
    };
    const preview = $derived(out && editing?.kind === 'rule' && chosen ? previewRule(out, editing.address, chosen) : null);
    const ruleChanged = $derived(!!editingChannel && (chosen !== (editingChannel.rule ?? '') || (!!editingChannel.rule_2 && chosen2 !== editingChannel.rule_2)));

    interface Composed {
        plan: Plan;
        undo: Plan;
        lines: LinkLine[];
        warnings?: LinkWarning[];
    }
    // the move of the device's keys: composed first, shown, then applied
    let composed = $state<Composed | null>(null);

    async function write(changes: Change[], text: string) {
        if (!out) return;
        busy = true;
        failure = '';
        try {
            const c = composed ?? (await post<Composed>('api/v1/links/compose', {interface: out.interface, revision: out.links_revision ?? '', changes}));
            const res = await post<PlanResult>('api/v1/links/apply', c.plan);
            if (res.status === 'failed') {
                failure = t('Not done: {why}', {why: res.steps.find((s) => s.status === 'failed')?.error ?? ''});
            } else {
                done = text;
                later = c.plan.steps.some((s) => s.op === 'master');
                undoPlan = {...c.undo, revision: res.revision};
                editing = null;
                composed = null;
                reloads++;
            }
        } catch (e) {
            failure = e instanceof ApiError && e.status === 409 ? t('The links changed meanwhile: the page shows them again; try once more.') : message(e);
            if (e instanceof ApiError && e.status === 409) reloads++;
        }
        busy = false;
    }
    function applyRule() {
        const c = editingChannel;
        if (!c) return;
        const change: Change = {op: 'rule', channel: c.address};
        if (chosen !== c.rule) change.rule = chosen;
        if (c.rule_2 && chosen2 !== c.rule_2) change.rule_2 = chosen2;
        void write([change], t('The rule of {letter} is now {rule}.', {letter: c.letter ?? '', rule: ruleWord(chosen)}));
    }
    async function undo() {
        if (!undoPlan) return;
        busy = true;
        failure = '';
        try {
            const res = await post<PlanResult>('api/v1/links/apply', undoPlan);
            if (res.status === 'failed') failure = t('Undo failed: {error}', {error: res.steps.find((s) => s.status === 'failed')?.error ?? ''});
            else {
                done = t('Undone.');
                undoPlan = null;
                later = res.steps.some((s) => s.step.op === 'master');
            }
        } catch (e) {
            failure = t('Undo failed: {error}', {error: message(e)});
        }
        busy = false;
        reloads++;
    }
    // a changed rule counts from the next level change: A's level sent again is one
    async function applyNow() {
        const a = out?.channels.find((c) => c.letter === 'A');
        if (!out || !a?.level) return;
        busy = true;
        failure = '';
        try {
            const res = await post<PlanResult>('api/v1/links/apply', levelPlan(out.interface, a, out.family, a.level.value));
            if (res.status === 'failed') failure = t('Not done: {why}', {why: res.steps.find((s) => s.status === 'failed')?.error ?? ''});
            else {
                later = false;
                done = t('A\'s level was sent again: the output follows the rules now.');
            }
        } catch (e) {
            failure = message(e);
        }
        busy = false;
        reloads++;
    }

    // the level
    let percent = $state('');
    function openLevel(c: OutputChannel) {
        reset();
        percent = c.level ? String(Math.round(c.level.value * 1000) / 10) : '';
        editing = {kind: 'level', address: c.address};
    }
    async function setLevel(value: number) {
        const c = editingChannel;
        if (!out || !c) return;
        busy = true;
        failure = '';
        try {
            const res = await post<PlanResult>('api/v1/links/apply', levelPlan(out.interface, c, out.family, value));
            if (res.status === 'failed') failure = t('Not done: {why}', {why: res.steps.find((s) => s.status === 'failed')?.error ?? ''});
            else {
                done = t('{letter} set to {level}. The output reports its new state after a few seconds.', {letter: c.letter ?? '', level: levelText(value, out.family)});
                later = false;
                undoPlan = null;
                editing = null;
                reloads++;
            }
        } catch (e) {
            failure = message(e);
        }
        busy = false;
    }
    const percentValue = $derived(parsePercent(percent));

    // the device's own keys from A to C (expert view)
    const moves = $derived(out ? keyMoves(out) : []);
    async function openMove() {
        if (!out) return;
        reset();
        busy = true;
        editing = {kind: 'move', address: ''};
        try {
            composed = await post<Composed>('api/v1/links/compose', {interface: out.interface, revision: out.links_revision ?? '', changes: moves});
        } catch (e) {
            failure = message(e);
            composed = null;
        }
        busy = false;
    }
    function cancelMove() {
        composed = null;
        close();
    }
</script>

<section class="lgc-section lgc-section-wide" data-testid="output-view">
    <div class="lgc-section-head">
        <button class="hmm-button" onclick={onback} data-testid="output-back">← {t('Direct links')}</button>
        <HelpLink topic="outputs" />
    </div>
    {#if error}
        <p class="lgc-error" role="alert" data-testid="output-error">{error}</p>
    {:else if !out}
        <p class="lgc-muted">{t('Loading…')}</p>
    {:else}
        <h2 class="lgc-link-title" data-testid="output-title">
            {title} <span class="lgc-muted lgc-small lgc-mono">{out.device_type ?? ''}{out.transmitter ? ' · ' + out.transmitter : ''}</span>
        </h2>
        <p class="lgc-row" data-testid="output-result">
            <strong>{t('Output')}: {levelText(out.result?.value, out.family)}</strong>
            {#if out.result?.at}<span class="lgc-muted lgc-small">({t('reported {time}', {time: reportTime(out.result.at, i18n.language)})})</span>{/if}
        </p>
        {#key out.interface + '/' + out.id}<PendingNotice iface={out.interface} devices={outputDevices(out)} names={outputNames(out)} testId="output-pending" />{/key}
        {#if out.combinable && lettered.length > 0}
            <!-- the chain the device computes, left to right: 0, then each channel by its rule -->
            <div class="lgc-chain" data-testid="output-chain" aria-label={t('How the output is combined')}>
                <span class="lgc-chain-node lgc-mono">0</span>
                {#each lettered as c (c.address)}
                    <span class="lgc-chain-arrow" aria-hidden="true">→</span>
                    <span class="lgc-chain-rule lgc-mono" title={c.rule_text ?? ''} data-testid="output-chain-rule">{ruleWord(c.rule)}</span>
                    <span class="lgc-chain-node" data-testid="output-chain-node"><strong>{c.letter}</strong> <span class="lgc-small">{levelText(c.level?.value, out.family)}</span></span>
                {/each}
                <span class="lgc-chain-arrow" aria-hidden="true">→</span>
                <span class="lgc-chain-node lgc-chain-out" data-testid="output-chain-result">{t('Output')} <strong>{levelText(out.computed, out.family)}</strong></span>
            </div>
        {/if}
        <div class="lgc-tablewrap">
            <table class="lgc-output-table" data-testid="output-channels">
                <thead>
                    {#if pairs}
                        <tr>
                            <th rowspan="2">{t('Channel')}</th><th colspan="2">{t('Level')}</th><th colspan="2">{t('Rule')}</th><th rowspan="2">{t('Fed by')}</th><th rowspan="2">{t('Role')}</th>
                            {#if canLevel}<th rowspan="2"><span class="lgc-sr">{t('Change')}</span></th>{/if}
                        </tr>
                        <tr><th>{labels[0]}</th><th>{labels[1]}</th><th>{labels[0]}</th><th>{labels[1]}</th></tr>
                    {:else}
                        <tr>
                            <th>{t('Channel')}</th><th>{t('Level')}</th><th>{t('Rule')}</th><th>{t('Fed by')}</th><th>{t('Role')}</th>
                            {#if canLevel}<th><span class="lgc-sr">{t('Change')}</span></th>{/if}
                        </tr>
                    {/if}
                </thead>
                <tbody>
                    {#each out.channels as c (c.address)}
                        <tr data-testid="output-channel" data-letter={c.letter} class:lgc-editing={editing?.address === c.address}>
                            <td><strong>{c.letter ?? ''}</strong> <span class="lgc-muted lgc-small" title={c.address}>{c.name ?? ''}{expert ? ` · ${c.address}` : ''}</span></td>
                            {#if pairs}
                                <td data-label={`${t('Level')}: ${labels[0]}`} data-testid="output-level">{levelText(c.level?.value, out.family)}</td>
                                <td data-label={`${t('Level')}: ${labels[1]}`} data-testid="output-level-2">{c.level_2 ? levelText(c.level_2.value, out.family) : '–'}</td>
                                <td data-label={`${t('Rule')}: ${labels[0]}`} data-testid="output-rule" title={ruleTitle(c)}><span class="lgc-mono">{ruleWord(c.rule)}</span></td>
                                <td data-label={`${t('Rule')}: ${labels[1]}`} data-testid="output-rule-2" title={ruleTitle(c)}><span class="lgc-mono">{c.rule_2 ? ruleWord(c.rule_2) : '–'}</span></td>
                            {:else}
                                <td data-label={t('Level')} data-testid="output-level">{levelText(c.level?.value, out.family)}</td>
                                <td data-label={t('Rule')} data-testid="output-rule" title={ruleTitle(c)}>
                                    <div>
                                        <span class="lgc-mono">{ruleWord(c.rule)}</span>
                                        {#if c.rule_text}<div class="lgc-muted lgc-small lgc-cut">{c.rule_text}</div>{/if}
                                    </div>
                                </td>
                            {/if}
                            <td data-label={t('Fed by')} data-testid="output-feeders">
                                <div>
                                {#each c.feeders as f, i (i)}
                                    <div class="lgc-cut" data-testid="output-feeder" data-kind={f.kind}>
                                        {#if f.kind === 'program' && f.program && onprogram}
                                            <button class="lgc-linklike" onclick={() => onprogram?.(f.program!)}>{feederText(f, out.family)}</button>
                                        {:else if (f.kind === 'link' || f.kind === 'internal') && f.sender}
                                            <button class="lgc-linklike" onclick={() => onlink(`${out!.interface}/${f.sender}/${c.address}`)}>{feederText(f, out.family)}</button>
                                            {#if f.kind === 'internal'}<span class="lgc-muted lgc-small">({t('device key')})</span>{/if}
                                        {:else}
                                            {feederText(f, out.family)}
                                        {/if}
                                    </div>
                                {:else}
                                    <span class="lgc-muted">{t('no feeder')}</span>
                                {/each}
                                </div>
                            </td>
                            <td data-label={t('Role')} data-testid="output-role">{c.role ? roleText(c.role) : ''}</td>
                            {#if canLevel}
                                <td class="lgc-output-actions">
                                    {#if c.letter}
                                        {#if editable(c)}<button class="hmm-button" onclick={() => openRule(c)} disabled={busy} data-testid="output-edit-rule">{t('Rule…')}</button>{/if}
                                        <button class="hmm-button" onclick={() => openLevel(c)} disabled={busy} data-testid="output-edit-level">{t('Level…')}</button>
                                    {/if}
                                </td>
                            {/if}
                        </tr>
                    {/each}
                </tbody>
            </table>
        </div>
        {#if done || failure}
            <div class="lgc-row lgc-output-message">
                {#if done}<p class="lgc-ok" role="status" data-testid="output-done">{done}</p>{/if}
                {#if failure}<p class="lgc-error" role="alert" data-testid="output-failure">{failure}</p>{/if}
            </div>
        {/if}
        {#if later || undoPlan}
            <div class="lgc-notice lgc-output-later" data-testid="output-later">
                {#if later}<p>{t('A changed rule takes effect at the next level change of A, B or C. "Apply now" sends A\'s level again, which is such a change.')}</p>{/if}
                <div class="lgc-actions">
                    {#if later && lettered[0]?.level}<button class="hmm-button" onclick={applyNow} disabled={busy} data-testid="output-apply-now">{t('Apply now')}</button>{/if}
                    {#if undoPlan}<button class="hmm-button" onclick={undo} disabled={busy} data-testid="output-undo">{t('Undo')}</button>{/if}
                </div>
            </div>
        {/if}

        {#if editing?.kind === 'rule' && editingChannel}
            {@const c = editingChannel}
            <div class="lgc-output-editor" data-testid="output-rule-editor" data-letter={c.letter}>
                <h3>{t('The rule of {letter}', {letter: c.letter ?? ''})}</h3>
                <p class="lgc-muted lgc-small">{t('How {letter} joins what the channels before it give: the device computes the output from 0, then A, B and C by their rules, in this order.', {letter: c.letter ?? ''})}</p>
                <label class="lgc-field">
                    <span>{c.rule_label || t('Rule')}{c.rule_2_options?.length ? ` (${labels[0]})` : ''}</span>
                    <select class="hmm-select" bind:value={chosen} data-testid="output-rule-select">
                        {#each options(c.rule_options, c.rule) as o (o.rule)}<option value={o.rule}>{optionText(o)}</option>{/each}
                    </select>
                </label>
                {#if c.rule_2_options?.length}
                    <label class="lgc-field">
                        <span>{c.rule_2_label || t('Rule')} ({labels[1]})</span>
                        <select class="hmm-select" bind:value={chosen2} data-testid="output-rule-2-select">
                            {#each options(c.rule_2_options, c.rule_2) as o (o.rule)}<option value={o.rule}>{optionText(o)}</option>{/each}
                        </select>
                    </label>
                {/if}
                {#if c.letter === 'A' && keepsOff(chosen)}
                    <p class="lgc-warning" data-testid="output-rule-warning">⚠ {t('With this rule A never switches the output on: the device starts from 0, and 0 {rule} A is 0 whatever A is.', {rule: ruleWord(chosen)})}</p>
                {/if}
                {#if preview}
                    <table class="lgc-small lgc-truth" data-testid="output-rule-preview">
                        <caption class="lgc-muted">{t('The output for every state of the channels (on = full level), with the rule now and afterwards')}</caption>
                        <thead>
                            <tr>{#each preview.letters as l, i (l)}<th title={`${ruleWord(preview.before[i])} → ${ruleWord(preview.after[i])}`}>{l}</th>{/each}<th>{t('now')}</th><th>{t('afterwards')}</th></tr>
                        </thead>
                        <tbody>
                            {#each preview.rows as r, i (i)}
                                <tr class:lgc-truth-changed={r.before !== r.after} data-testid="output-preview-row" data-changed={r.before !== r.after}>
                                    {#each r.inputs as v, j (j)}<td>{levelText(v, out.family)}</td>{/each}
                                    <td>{levelText(r.before, out.family)}</td><td><strong>{levelText(r.after, out.family)}</strong></td>
                                </tr>
                            {/each}
                        </tbody>
                    </table>
                {/if}
                <div class="lgc-actions">
                    <button class="hmm-button lgc-primary" onclick={applyRule} disabled={busy || !ruleChanged} data-testid="output-rule-apply">{t('Apply')}</button>
                    <button class="hmm-button" onclick={close} disabled={busy} data-testid="output-rule-cancel">{t('Cancel')}</button>
                </div>
            </div>
        {:else if editing?.kind === 'level' && editingChannel}
            {@const c = editingChannel}
            <div class="lgc-output-editor" data-testid="output-level-editor" data-letter={c.letter}>
                <h3>{t('The level of {letter}', {letter: c.letter ?? ''})}</h3>
                <p class="lgc-muted lgc-small">{t('Sets the channel as a key press or a program would. Its links and programs set it again at their next change.')}</p>
                <div class="lgc-actions">
                    {#if out.family === 'switch'}
                        <button class="hmm-button" onclick={() => setLevel(1)} disabled={busy} data-testid="output-level-on">{t('on')}</button>
                        <button class="hmm-button" onclick={() => setLevel(0)} disabled={busy} data-testid="output-level-off">{t('off')}</button>
                    {:else}
                        <input class="hmm-input lgc-narrow" inputmode="decimal" bind:value={percent} aria-label={t('Level in percent')} data-testid="output-level-input" /> %
                        <button class="hmm-button" onclick={() => percentValue !== null && setLevel(percentValue)} disabled={busy || percentValue === null} data-testid="output-level-set">{t('Set')}</button>
                    {/if}
                    <button class="hmm-button" onclick={close} disabled={busy} data-testid="output-level-cancel">{t('Cancel')}</button>
                </div>
            </div>
        {:else if editing?.kind === 'move'}
            <div class="lgc-output-editor" data-testid="output-move-editor">
                <h3>{t('Move the device\'s keys to C')}</h3>
                {#if composed}
                    <ul data-testid="output-move-lines">{#each composed.lines as l, i (i)}<li>{linkLineText(l)}</li>{/each}</ul>
                    {#each composed.warnings ?? [] as w, i (i)}<p class="lgc-warning" data-testid="output-move-warning" data-code={w.code}>⚠ {linkWarningText(w)}</p>{/each}
                {:else if busy}
                    <p class="lgc-muted">{t('Loading…')}</p>
                {/if}
                <div class="lgc-actions">
                    <button class="hmm-button lgc-primary" onclick={() => write(moves, t('The device\'s keys act through C now.'))} disabled={busy || !composed} data-testid="output-move-apply">{t('Apply')}</button>
                    <button class="hmm-button" onclick={cancelMove} disabled={busy} data-testid="output-move-cancel">{t('Cancel')}</button>
                </div>
            </div>
        {/if}

        {#if out.combinable}
            <p data-testid="output-formula">
                {t('Result')}: <span class="lgc-mono">{formula(out.channels)}</span>
                {#if out.computed !== undefined} = <strong>{levelText(out.computed, out.family)}</strong>{/if}
            </p>
        {/if}
        {#if expert && canChange && moves.length > 0 && editing?.kind !== 'move'}
            <p class="lgc-row">
                <button class="hmm-button" onclick={openMove} disabled={busy} data-testid="output-move-keys">{t('Move the device\'s keys to C…')}</button>
                <span class="lgc-pill lgc-pill-expert">{t('Expert')}</span>
                <span class="lgc-muted lgc-small">{t('The keys then act through C and its rule; links and programs keep A.')}</span>
            </p>
        {/if}
        <p data-testid="output-powerup">
            {t('When the device gets power')}:
            {out.channels.map((c) => `${c.letter ?? ''} ${powerupText(c.powerup, out!.family)}`).join(', ')}
            <span class="lgc-muted lgc-small">({t('set in the device')})</span>
        </p>
        {#each out.errors ?? [] as e (e)}<p class="lgc-error lgc-small" data-testid="output-read-error">{e}</p>{/each}
    {/if}
</section>
