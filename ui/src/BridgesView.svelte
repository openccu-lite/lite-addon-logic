<script lang="ts">
    // The bridges across interfaces: a key of one interface (an HmIP wall button) dims or moves an
    // actuator of another (a BidCos-Wired dimmer) through two virtual keys of the actuator's
    // interface - Logic links them to it and presses them while the key is pressed. The list, a
    // new bridge (target, mode, senders, the plan, apply), one bridge (test, write again,
    // remove, activate), and the import from ccu-addon-longpressdim.
    import {t} from 'occulite-ui/i18n';

    import ConfirmDialog from './ConfirmDialog.svelte';
    import HelpLink from './HelpLink.svelte';
    import {ApiError, del, get, post} from './api.js';
    import {
        LONGPRESSDIM,
        channelName,
        draft,
        modeText,
        roleText,
        senderChoices,
        stateClass,
        stateText,
        stateTitle,
        stepText,
        type ApplyResult,
        type BridgeList,
        type BridgeView,
        type Channel,
        type ImportResult,
        type Mode,
        type Plan,
        type Sender,
    } from './bridges.js';

    let {
        item = $bindable('bridges'),
        canChange = false,
    }: {
        /** `bridges` (the list), `bridges/new`, `bridges/<id>`. */
        item?: string;
        canChange?: boolean;
    } = $props();

    const id = $derived(item.startsWith('bridges/') ? item.slice('bridges/'.length) : '');
    let list = $state<BridgeList | null>(null);
    let error = $state('');
    let busy = $state(false);
    let notice = $state('');
    const message = (e: unknown) => (e instanceof ApiError || e instanceof Error ? e.message : String(e));

    // (an action's error stays after the list is read again; a move to another view clears it)
    async function load() {
        try {
            list = await get<BridgeList>('api/v1/bridges');
        } catch (e) {
            error = message(e);
        }
    }
    $effect(() => {
        void item;
        error = '';
        notice = '';
        load();
    });
    const open = $derived(list?.bridges.find((b) => b.id === id) ?? null);

    // --- a new bridge ------------------------------------------------------------------------
    let targets = $state<Channel[]>([]);
    let senders = $state<Channel[]>([]);
    let targetKey = $state('');
    let mode = $state<Mode>('two-key');
    let chosen = $state<Sender[]>([]);
    let step = $state(5);
    let plan = $state<Plan | null>(null);
    let result = $state<ApplyResult | null>(null);
    const target = $derived(targets.find((c) => `${c.interface}/${c.address}` === targetKey) ?? null);
    const choices = $derived(senderChoices(senders, target, chosen));
    let addSender = $state('');

    $effect(() => {
        if (id !== 'new') return;
        targetKey = '';
        chosen = [];
        plan = null;
        result = null;
        Promise.all([get<{targets: Channel[]}>('api/v1/bridges/targets'), get<{senders: Channel[]}>('api/v1/bridges/senders')]).then(
            ([a, b]) => {
                targets = a.targets;
                senders = b.senders;
            },
            (e) => (error = message(e)),
        );
    });
    // the plan follows the draft
    $effect(() => {
        if (id !== 'new' || !target) {
            plan = null;
            return;
        }
        const d = draft(target, mode, chosen, step);
        post<{plan: Plan}>('api/v1/bridges/plan', d).then(
            (p) => {
                plan = p.plan;
                error = '';
            },
            (e) => {
                plan = null;
                error = message(e);
            },
        );
    });
    function add() {
        const c = choices.find((x) => `${x.interface}/${x.address}` === addSender);
        if (!c) return;
        chosen = [...chosen, {interface: c.interface, address: c.address, role: mode === 'one-key' ? 'both' : chosen.some((s) => s.role === 'up') ? 'down' : 'up'}];
        addSender = '';
    }
    const senderName = (s: Sender) => {
        const c = senders.find((x) => x.interface === s.interface && x.address === s.address);
        return c ? channelName(c) : s.address;
    };
    async function apply() {
        if (!plan) return;
        busy = true;
        try {
            result = await post<ApplyResult>('api/v1/bridges', plan.binding);
            error = '';
        } catch (e) {
            const r = e instanceof ApiError ? (e.body as {result?: ApplyResult} | undefined)?.result : undefined;
            if (r) result = r;
            error = message(e);
        }
        busy = false;
        await load();
    }

    // --- one bridge ----------------------------------------------------------------------------
    let asking = $state(false);
    async function act(f: () => Promise<unknown>, done: string) {
        busy = true;
        notice = '';
        try {
            await f();
            notice = done;
            error = '';
        } catch (e) {
            error = message(e);
        }
        busy = false;
        await load();
    }
    const press = (direction: 'up' | 'down', datapoint: string) => act(() => post(`api/v1/bridges/${id}/press`, {direction, datapoint}), t('Pressed.'));
    const reapply = () => act(() => post(`api/v1/bridges/${id}/reapply`), t('Written again.'));
    async function remove() {
        asking = false;
        await act(() => del(`api/v1/bridges/${id}`), '');
        if (!error) item = 'bridges';
    }
    // an imported bridge is switched on only once longpressdim no longer answers
    async function activate() {
        busy = true;
        error = '';
        if (await longpressdimRuns()) {
            error = t('ccu-addon-longpressdim still runs: remove it on the system\'s Addons page first - two relays would double every step.');
            busy = false;
            return;
        }
        busy = false;
        await act(() => post(`api/v1/bridges/${id}/activate`), t('The bridge is active.'));
    }
    async function longpressdimRuns(): Promise<boolean> {
        try {
            const r = await fetch(LONGPRESSDIM + 'health', {credentials: 'same-origin'});
            return r.ok;
        } catch {
            return false;
        }
    }

    // --- the import from ccu-addon-longpressdim ------------------------------------------------
    let imported = $state<ImportResult[] | null>(null);
    async function importLongpressdim() {
        busy = true;
        error = '';
        imported = null;
        try {
            const r = await fetch(LONGPRESSDIM + 'bindings', {credentials: 'same-origin'});
            if (!r.ok) throw new Error(t('ccu-addon-longpressdim does not answer: is it installed and running?'));
            const body = (await r.json()) as {bindings?: unknown[]};
            imported = (await post<{results: ImportResult[]}>('api/v1/bridges/import', {bindings: body.bindings ?? []})).results;
        } catch (e) {
            error = message(e);
        }
        busy = false;
        await load();
    }
    const importText = (r: ImportResult) => (r.state === 'taken' ? t('taken over, inactive') : r.state === 'known' ? t('taken over before') : t('not taken: {why}', {why: r.detail ?? ''}));
</script>

<section class="lgc-section lgc-section-wide" data-testid="bridges">
    <div class="lgc-section-head">
        <button class="hmm-button" onclick={() => (item = id ? 'bridges' : '')} data-testid="bridge-back">← {id ? t('Bridges') : t('Direct links')}</button>
        <h2>{id === 'new' ? t('New bridge') : open ? channelName({name: open.target_name, address: open.target.address}) : t('Bridges between interfaces')}</h2>
        <HelpLink topic="bridges" />
        {#if !id}
            <span class="lgc-spacer"></span>
            {#if canChange}
                <button class="hmm-button" onclick={importLongpressdim} disabled={busy} title={t('Takes over the bindings of ccu-addon-longpressdim')} data-testid="bridges-import">{t('Import from longpressdim')}</button>
                <button class="hmm-button lgc-primary" onclick={() => (item = 'bridges/new')} data-testid="bridges-new">{t('New bridge')}</button>
            {/if}
        {/if}
    </div>
    {#if error}<p class="lgc-error" role="alert" data-testid="bridges-error">{error}</p>{/if}
    {#if notice}<p class="lgc-muted" role="status" data-testid="bridges-notice">{notice}</p>{/if}

    {#if !id}
        <p class="lgc-muted">{t('A key on one interface cannot be linked directly to an actuator on another (an HmIP button and a BidCos-Wired dimmer). A bridge links two virtual keys of the actuator\'s interface to it and presses them while the key is pressed: short switches, held dims or moves.')}</p>
        {#if list && !list.health.stream}
            <p class="lgc-error" role="alert" data-testid="bridges-stream">{t('The bridges do not receive the keys\' presses: {why}', {why: list.health.stream_detail ?? ''})}</p>
        {/if}
        {#if imported}
            <ul class="lgc-notice" data-testid="bridges-imported">
                {#each imported as r (r.binding)}<li data-state={r.state}><strong>{r.binding}</strong>: {importText(r)}</li>{/each}
                {#if imported.length === 0}<li>{t('longpressdim has no bindings.')}</li>{/if}
            </ul>
            {#if imported.some((r) => r.state === 'taken')}
                <p class="lgc-notice">{t('The bridges taken over stay inactive while longpressdim runs. Remove longpressdim on the system\'s Addons page - its links stay - then activate each bridge here.')}</p>
            {/if}
        {/if}
        {#if !list && !error}
            <p class="lgc-muted">{t('Loading…')}</p>
        {:else if list && list.bridges.length === 0}
            <p class="lgc-muted" data-testid="bridges-empty">{t('There are no bridges yet.')}</p>
        {:else if list}
            <div class="lgc-links" data-testid="bridges-list">
                {#each list.bridges as b (b.id)}
                    <div class="lgc-link-row lgc-bridge-row" data-testid="bridge-row" data-id={b.id}>
                        <button class="lgc-linklike lgc-cut" onclick={() => (item = 'bridges/' + b.id)} title={b.target.interface + ' ' + b.target.address} data-testid="bridge-open">
                            {b.sender_views.map((s) => s.name || s.address).join(', ') || t('no sender')} → {channelName({name: b.target_name, address: b.target.address})}
                        </button>
                        <span class="lgc-muted lgc-small lgc-cut">{modeText(b.mode)} · {b.up_name || b.up} / {b.down_name || b.down}</span>
                        <span class="lgc-pill {stateClass(b)}" title={stateTitle(b)} data-testid="bridge-state">{stateText(b)}</span>
                    </div>
                {/each}
            </div>
        {/if}
    {:else if id === 'new'}
        {#if !canChange}
            <p class="lgc-notice" data-testid="bridge-readonly">{t('Changing direct links needs a session at the level "configure" or above.')}</p>
        {:else}
            <div class="lgc-bridge-form">
                <label class="lgc-field">
                    <span>{t('Actuator (dimmer or blind)')}</span>
                    <select class="hmm-select" bind:value={targetKey} data-testid="bridge-target">
                        <option value="">{t('Choose…')}</option>
                        {#each targets as c (c.interface + c.address)}
                            <option value="{c.interface}/{c.address}">{channelName(c)} ({c.interface}, {c.device})</option>
                        {/each}
                    </select>
                </label>
                <fieldset class="lgc-field">
                    <legend>{t('Mode')}</legend>
                    <label class="lgc-radio"><input type="radio" bind:group={mode} value="two-key" data-testid="bridge-mode-two" /> {t('two keys: one for on and brighter, one for off and darker')}</label>
                    <label class="lgc-radio"><input type="radio" bind:group={mode} value="one-key" data-testid="bridge-mode-one" /> {t('one key: short switches on and off, held dims up and down in turns')}</label>
                </fieldset>
                <div class="lgc-field">
                    <span>{t('Senders (keys on another interface)')}</span>
                    {#each chosen as s, i (s.interface + s.address)}
                        <div class="lgc-row" data-testid="bridge-sender">
                            <span class="lgc-cut">{senderName(s)}</span>
                            {#if mode === 'two-key'}
                                <select class="hmm-select" bind:value={chosen[i]!.role} aria-label={t('What the key does')} data-testid="bridge-sender-role">
                                    <option value="up">{roleText('up', mode)}</option>
                                    <option value="down">{roleText('down', mode)}</option>
                                </select>
                            {:else}
                                <span class="lgc-muted lgc-small">{roleText('both', mode)}</span>
                            {/if}
                            <button class="lgc-linklike" onclick={() => (chosen = chosen.filter((_, j) => j !== i))} data-testid="bridge-sender-remove">{t('Remove')}</button>
                        </div>
                    {/each}
                    <div class="lgc-row">
                        <select class="hmm-select" bind:value={addSender} disabled={!target} aria-label={t('Add a sender')} data-testid="bridge-sender-add">
                            <option value="">{t('Add a sender…')}</option>
                            {#each choices as c (c.interface + c.address)}
                                <option value="{c.interface}/{c.address}">{channelName(c)} ({c.interface})</option>
                            {/each}
                        </select>
                        <button class="hmm-button" onclick={add} disabled={!addSender} data-testid="bridge-sender-add-button">{t('Add')}</button>
                    </div>
                    <span class="lgc-muted lgc-small">{t('Without a sender the keys are pressed from outside (a program, another system).')}</span>
                </div>
                {#if target?.kind !== 'blind'}
                    <label class="lgc-field">
                        <span>{t('Step per press (%)')}</span>
                        <input class="hmm-input" type="number" min="1" max="100" bind:value={step} data-testid="bridge-step" />
                    </label>
                {/if}
            </div>
            {#if plan}
                <h3>{t('What will be done')}</h3>
                <ol class="lgc-plan" data-testid="bridge-plan">
                    {#each plan.steps as s, i (i)}<li>{stepText(s)}</li>{/each}
                </ol>
                {#each plan.warnings ?? [] as w (w)}<p class="lgc-notice" data-testid="bridge-warning">⚠ {w}</p>{/each}
            {/if}
            {#if result}
                <p class={result.failed ? 'lgc-error' : 'lgc-ok'} role="status" data-testid="bridge-result" data-status={result.failed ? 'failed' : result.pending ? 'pending' : 'done'}>
                    {result.failed ? t('Not done: {why}', {why: result.failed}) : result.pending ? t('Done; the device takes the rest when it is reached.') : t('Done.')}
                </p>
                {#if !result.failed}
                    <button class="hmm-button lgc-primary" onclick={() => (item = 'bridges/' + result!.plan.binding.id)} data-testid="bridge-new-open">{t('Show the bridge')}</button>
                {/if}
            {:else}
                <div class="lgc-actions">
                    <button class="hmm-button lgc-primary" onclick={apply} disabled={!plan || busy} data-testid="bridge-apply">{t('Apply')}</button>
                </div>
            {/if}
        {/if}
    {:else if !list}
        <p class="lgc-muted">{t('Loading…')}</p>
    {:else if !open}
        <p class="lgc-error" data-testid="bridge-missing">{t('There is no such bridge.')}</p>
    {:else}
        <dl class="lgc-kv" data-testid="bridge-detail">
            <dt>{t('State')}</dt>
            <dd><span class="lgc-pill {stateClass(open)}" title={stateTitle(open)} data-testid="bridge-state">{stateText(open)}</span> {#if open.status.detail}<span class="lgc-muted lgc-small">{open.status.detail}</span>{/if}</dd>
            <dt>{t('Actuator')}</dt>
            <dd>{channelName({name: open.target_name, address: open.target.address})} <span class="lgc-muted lgc-small">{open.target.interface} {open.target.address}</span></dd>
            <dt>{t('Mode')}</dt>
            <dd>{modeText(open.mode)}</dd>
            <dt>{t('Senders')}</dt>
            <dd data-testid="bridge-senders">
                {#each open.sender_views as s (s.interface + s.address)}<div>{s.name || s.address} <span class="lgc-muted lgc-small">({s.interface}) - {roleText(s.role, open.mode)}</span></div>{/each}
                {#if open.sender_views.length === 0}<span class="lgc-muted">{t('none: the keys are pressed from outside')}</span>{/if}
            </dd>
            <dt>{t('Virtual keys')}</dt>
            <dd data-testid="bridge-keys">▲ {open.up_name || open.up} <span class="lgc-muted lgc-small">{open.up}</span><br />▼ {open.down_name || open.down} <span class="lgc-muted lgc-small">{open.down}</span></dd>
            {#if open.imported}
                <dt>{t('Taken over')}</dt>
                <dd>{t('from ccu-addon-longpressdim ({binding})', {binding: open.imported.binding})}</dd>
            {/if}
        </dl>
        {#if canChange}
            <div class="lgc-actions lgc-bridge-actions">
                {#if open.inactive}
                    <button class="hmm-button lgc-primary" onclick={activate} disabled={busy} data-testid="bridge-activate">{t('Activate')}</button>
                {:else}
                    <button class="hmm-button" onclick={() => press('up', 'PRESS_SHORT')} disabled={busy} data-testid="bridge-test-up">{t('Test ▲ short')}</button>
                    <button class="hmm-button" onclick={() => press('up', 'PRESS_LONG')} disabled={busy} data-testid="bridge-test-up-long">{t('Test ▲ long')}</button>
                    <button class="hmm-button" onclick={() => press('down', 'PRESS_SHORT')} disabled={busy} data-testid="bridge-test-down">{t('Test ▼ short')}</button>
                    <button class="hmm-button" onclick={() => press('down', 'PRESS_LONG')} disabled={busy} data-testid="bridge-test-down-long">{t('Test ▼ long')}</button>
                    <button class="hmm-button" onclick={reapply} disabled={busy} data-testid="bridge-reapply">{t('Write again')}</button>
                {/if}
                <span class="lgc-spacer"></span>
                <button class="hmm-button hmm-button-danger" onclick={() => (asking = true)} disabled={busy} data-testid="bridge-remove">{t('Remove')}</button>
            </div>
        {:else}
            <p class="lgc-muted lgc-small" data-testid="bridge-readonly">{t('Changing direct links needs a session at the level "configure" or above.')}</p>
        {/if}
    {/if}
    <ConfirmDialog open={asking} title={t('Remove the bridge?')} message={t('Its two links are removed and its keys are free again. The sender keys are not touched.')} confirmLabel={t('Remove')} danger testId="confirm-bridge-remove"
        onconfirm={remove} onclose={() => (asking = false)} />
</section>
