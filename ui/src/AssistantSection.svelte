<script lang="ts">
    // The AI assistant's settings: the providers (a key is entered once and never shown again),
    // which of them is the default, whether the assistant may see runtime values, a daily limit
    // of tokens and the person's own instructions. Until a provider is usable the assistant is
    // off, and this section is the only place that shows it.
    import {i18n, t} from 'occulite-ui/i18n';

    import AssistantNotes from './AssistantNotes.svelte';
    import ConfirmDialog from './ConfirmDialog.svelte';
    import HelpLink from './HelpLink.svelte';
    import {ApiError, get, post, put} from './api.js';
    import {NO_CONFIG, effortLabel, errorText, formOf, inputOf, kindLabel, newForm, providerName, tokens, type AssistantConfig, type Model, type ProviderForm, type TestResult} from './assistant.js';

    let {onchanged}: {onchanged?: (config: AssistantConfig) => void} = $props();

    let config = $state<AssistantConfig>(NO_CONFIG);
    let loaded = $state(false);
    // the provider being edited ('' id: a new one), or none
    let form = $state<ProviderForm | null>(null);
    let models = $state<Model[]>([]);
    let busy = $state('');
    let error = $state('');
    let saved = $state('');
    let test = $state<TestResult | null>(null);
    let ask = $state<'' | 'remove'>('');
    let removing = $state('');

    // the general settings follow what is stored until somebody types
    let runtime = $state(true);
    let notesOn = $state(true);
    let limit = $state('');
    let instructions = $state('');
    let touched = $state(false);
    let generalError = $state('');
    let generalSaved = $state('');

    function take(c: AssistantConfig) {
        config = c;
        loaded = true;
        if (!touched) {
            runtime = c.runtime_values;
            notesOn = c.notes;
            limit = c.daily_limit ? String(c.daily_limit) : '';
            instructions = c.instructions;
        }
        onchanged?.(c);
    }

    async function load() {
        try {
            take(await get<AssistantConfig>('api/v1/assistant/config'));
        } catch {
            // the page's banner says when the addon does not answer
        }
    }
    $effect(() => {
        load();
    });

    const message = (e: unknown) => (e instanceof ApiError ? errorText(e.code, e.message) : (e as Error).message);

    /** Every provider as stored (keys kept), with one replaced, added or left out. */
    function providersWith(change?: {form?: ProviderForm; remove?: string}) {
        const list = config.providers.filter((p) => p.id !== change?.remove).map((p) => (change?.form && p.id === change.form.id ? inputOf(change.form) : inputOf(formOf(p))));
        if (change?.form && change.form.id === '') list.push(inputOf(change.form));
        return list;
    }

    async function store(body: Partial<{providers: ReturnType<typeof providersWith>; default: string}>, done: string): Promise<boolean> {
        busy = 'save';
        error = '';
        saved = '';
        try {
            const c = await put<AssistantConfig>('api/v1/assistant/config', {
                providers: body.providers ?? providersWith(),
                default: body.default ?? config.default,
                runtime_values: config.runtime_values,
                daily_limit: config.daily_limit,
                instructions: config.instructions,
                notes: config.notes,
            });
            take(c);
            saved = done;
            return true;
        } catch (e) {
            error = message(e);
            return false;
        } finally {
            busy = '';
        }
    }

    function edit(id: string) {
        const p = config.providers.find((x) => x.id === id);
        form = p ? formOf(p) : newForm(config.providers.length === 0 ? 'anthropic' : 'openrouter');
        models = [];
        test = null;
        error = '';
        saved = '';
    }

    async function saveProvider(e: Event) {
        e.preventDefault();
        if (!form) return;
        const isNew = form.id === '';
        if (await store({providers: providersWith({form})}, isNew ? t('The provider was added.') : t('The provider was saved.'))) form = null;
    }

    async function removeProvider() {
        const id = removing;
        ask = '';
        removing = '';
        if (await store({providers: providersWith({remove: id}), default: config.default === id ? '' : config.default}, t('The provider was removed, and its key with it.')) && form?.id === id) form = null;
    }

    async function loadModels() {
        if (!form) return;
        busy = 'models';
        error = '';
        try {
            const out = await post<{models: Model[]}>('api/v1/assistant/models', {provider: inputOf(form)});
            models = out.models;
            if (models.length === 0) error = t('The provider lists no models: enter the model\'s name.');
        } catch (e) {
            error = message(e);
        } finally {
            busy = '';
        }
    }

    async function runTest() {
        if (!form) return;
        busy = 'test';
        error = '';
        test = null;
        try {
            test = await post<TestResult>('api/v1/assistant/test', {provider: inputOf(form)});
        } catch (e) {
            error = message(e);
        } finally {
            busy = '';
        }
    }

    async function saveGeneral(e: Event) {
        e.preventDefault();
        generalSaved = '';
        const n = limit.trim() === '' ? 0 : Number(limit.replace(/[.\s]/g, ''));
        if (!Number.isInteger(n) || n < 0) {
            generalError = t('The daily limit is a whole number of tokens, or empty for none.');
            return;
        }
        generalError = '';
        try {
            const c = await put<AssistantConfig>('api/v1/assistant/config', {
                providers: providersWith(),
                default: config.default,
                runtime_values: runtime,
                daily_limit: n,
                instructions,
                notes: notesOn,
            });
            touched = false;
            take(c);
            generalSaved = t('The settings were saved.');
        } catch (e) {
            generalError = message(e);
        }
    }

    const defaultBase = $derived(form ? (config.default_bases[form.kind] ?? '') : '');
    const defaultModel = $derived(form ? (config.default_models[form.kind] ?? '') : '');
    const testLine = $derived(
        test === null
            ? ''
            : test.ok
              ? t('The connection works: {model} answered in {ms} ms.', {model: test.model, ms: test.ms})
              : errorText(test.code, test.message),
    );
</script>

<section class="lgc-section" data-testid="settings-assistant">
    <div class="lgc-section-head lgc-head-tight">
        <h2>{t('AI assistant')}</h2>
        <HelpLink topic="assistant" />
    </div>
    <p class="lgc-muted">{t('An AI model that explains programs, finds out why one did not run and proposes changes - which you look at and take over yourself. It is off until a provider is entered here; it then answers in a panel beside the page.')}</p>
    <p class="lgc-assistant-privacy" data-testid="assistant-privacy">
        {t('While you talk to it, what it reads goes to the provider: programs, system variables, device and channel names, and - unless switched off below - current values and recent runs. Nothing goes out while you do not use it.')}
        <HelpLink topic="assistant-privacy" />
    </p>

    <div class="lgc-assistant-providers" role="list" data-testid="assistant-providers">
        {#each config.providers as p (p.id)}
            <div class="lgc-assistant-provider" role="listitem" data-testid="assistant-provider">
                <label class="lgc-assistant-default" title={t('Use for new conversations')}>
                    <input type="radio" name="lgc-assistant-default" checked={config.default === p.id} disabled={busy !== ''} onchange={() => store({default: p.id}, t('The default provider was changed.'))} data-testid="assistant-default" />
                    <span class="lgc-cut" title={providerName(p, config.default_models)}>{providerName(p, config.default_models)}</span>
                </label>
                <span class="lgc-muted lgc-small lgc-cut">{kindLabel(p.kind)}</span>
                <span class={'lgc-pill ' + (p.has_key || p.kind === 'openai-compatible' ? 'ok' : 'warn')} data-testid="assistant-key-state">{p.has_key ? t('key stored') : t('no key')}</span>
                <span class="lgc-assistant-provider-buttons">
                    <button class="hmm-button" type="button" disabled={busy !== ''} onclick={() => edit(p.id)} data-testid="assistant-edit">{t('Edit')}</button>
                    <button class="hmm-button" type="button" disabled={busy !== ''} onclick={() => { removing = p.id; ask = 'remove'; }} data-testid="assistant-remove">{t('Remove')}</button>
                </span>
            </div>
        {:else}
            <p class="lgc-muted" data-testid="assistant-none">{t('No provider is entered: the assistant is off.')}</p>
        {/each}
    </div>
    {#if !form}
        <div class="lgc-actions">
            <button class="hmm-button" type="button" disabled={!loaded || busy !== '' || config.providers.length >= 8} onclick={() => edit('')} data-testid="assistant-add">{t('Add a provider…')}</button>
        </div>
    {/if}

    {#if form}
        <form class="lgc-settings-form lgc-assistant-form" onsubmit={saveProvider} data-testid="assistant-form">
            <label class="lgc-field">
                <span>{t('Provider')}</span>
                <select class="hmm-input" bind:value={form.kind} onchange={() => { models = []; test = null; }} data-testid="assistant-kind">
                    {#each config.kinds as k (k)}<option value={k}>{kindLabel(k)}</option>{/each}
                </select>
                <span class="lgc-muted lgc-small">{form.kind === 'openai-compatible' ? t('a server of your own, or another service with the same interface') : form.kind === 'openrouter' ? t('many models from many makers through one account') : t('the makers of the Claude models')}</span>
            </label>
            <label class="lgc-field">
                <span>{t('Name')}</span>
                <input class="hmm-input" type="text" maxlength="200" bind:value={form.label} placeholder={providerName({...form, label: ''}, config.default_models)} data-testid="assistant-label" />
                <span class="lgc-muted lgc-small">{t('optional, for the list')}</span>
            </label>
            <label class="lgc-field">
                <span>{t('Address')}</span>
                <input class="hmm-input lgc-remote-wide" type="text" spellcheck="false" autocomplete="off" bind:value={form.base_url} placeholder={defaultBase || 'http://192.168.1.20:11434/v1'} data-testid="assistant-base" />
                <span class="lgc-muted lgc-small">{defaultBase ? t('empty: the provider\'s own') : t('needed: where the server answers')}</span>
            </label>
            <label class="lgc-field">
                <span>{t('Key')}</span>
                <input class="hmm-input" type="password" autocomplete="new-password" bind:value={form.key} placeholder={form.has_key && !form.drop_key ? t('unchanged') : ''} data-testid="assistant-key" />
                <span class="lgc-muted lgc-small lgc-assistant-keynote">
                    {t('stored on the system, never shown again')}
                    {#if form.has_key}<button class="lgc-linkbutton" type="button" onclick={() => { if (form) { form.drop_key = !form.drop_key; form.key = ''; } }} data-testid="assistant-drop-key">{form.drop_key ? t('keep the key') : t('remove the key')}</button>{/if}
                </span>
            </label>
            <label class="lgc-field">
                <span>{t('Model')}</span>
                <input class="hmm-input" type="text" spellcheck="false" autocomplete="off" list="lgc-assistant-models" bind:value={form.model} placeholder={defaultModel} data-testid="assistant-model" />
                <span class="lgc-assistant-model-tools">
                    <button class="hmm-button" type="button" disabled={busy !== ''} onclick={loadModels} data-testid="assistant-models">{busy === 'models' ? t('Loading…') : t('Load the list')}</button>
                    <span class="lgc-muted lgc-small">{models.length ? t('{n} models', {n: models.length}, models.length) : defaultModel ? t('empty: {model}', {model: defaultModel}) : ''}</span>
                </span>
            </label>
            <datalist id="lgc-assistant-models">
                {#each models as m (m.id)}<option value={m.id}>{m.name ?? m.id}</option>{/each}
            </datalist>
            <label class="lgc-field">
                <span>{t('Effort')}</span>
                <select class="hmm-input" bind:value={form.effort} data-testid="assistant-effort">
                    <option value="">{t('default (medium)')}</option>
                    {#each config.efforts as e (e)}<option value={e}>{effortLabel(e)}</option>{/each}
                </select>
                <span class="lgc-muted lgc-small">{t('more thought: better answers, more tokens')}</span>
            </label>
            <div class="lgc-actions">
                <button class="hmm-button lgc-primary" type="submit" disabled={busy !== ''} data-testid="assistant-save">{t('Save')}</button>
                <button class="hmm-button" type="button" disabled={busy !== ''} onclick={runTest} data-testid="assistant-test">{busy === 'test' ? t('Testing…') : t('Test the connection')}</button>
                <button class="hmm-button" type="button" disabled={busy !== ''} onclick={() => { form = null; error = ''; test = null; }} data-testid="assistant-cancel">{t('Cancel')}</button>
            </div>
            <p class="lgc-settings-message lgc-cut" role="status" data-testid="assistant-test-result">
                {#if testLine}<span class={test?.ok ? 'lgc-good' : 'lgc-bad'} title={testLine}>{testLine}</span>{:else}&nbsp;{/if}
            </p>
        </form>
    {/if}
    <p class="lgc-settings-message lgc-cut" role="status" data-testid="assistant-message">
        {#if error}<span class="lgc-bad" title={error}>{error}</span>{:else if saved}{saved}{:else}&nbsp;{/if}
    </p>

    <form class="lgc-settings-form" onsubmit={saveGeneral} data-testid="assistant-general">
        <label class="lgc-field lgc-assistant-check">
            <span>{t('Runtime values')}</span>
            <span class="lgc-assistant-switch">
                <input type="checkbox" bind:checked={runtime} onchange={() => (touched = true)} data-testid="assistant-runtime" />
                {t('the assistant may read current values, recent runs and the recorded history')}
                <HelpLink topic="assistant-privacy" />
            </span>
        </label>
        <label class="lgc-field lgc-assistant-check">
            <span>{t('Memory notes')}</span>
            <span class="lgc-assistant-switch">
                <input type="checkbox" bind:checked={notesOn} onchange={() => (touched = true)} data-testid="assistant-notes-on" />
                {t('the assistant may keep notes about this installation for later conversations')}
                <HelpLink topic="assistant-notes" />
            </span>
        </label>
        <label class="lgc-field">
            <span>{t('Daily limit')}</span>
            <input class="hmm-input lgc-num-input" type="text" inputmode="numeric" bind:value={limit} oninput={() => (touched = true)} placeholder={t('none')} data-testid="assistant-limit" />
            <span class="lgc-muted lgc-small">{t('tokens a day; empty: no limit')}{config.daily_limit ? ` (${tokens(config.daily_limit, i18n.language)})` : ''} <HelpLink topic="assistant-cost" /></span>
        </label>
        <label class="lgc-field lgc-assistant-instructions">
            <span>{t('Own instructions')}</span>
            <textarea class="hmm-input" rows="4" maxlength="2000" bind:value={instructions} oninput={() => (touched = true)} placeholder={t('e.g. "Answer briefly. The living room is called Wohnzimmer here."')} data-testid="assistant-instructions"></textarea>
            <span class="lgc-muted lgc-small">{instructions.length} / 2000</span>
        </label>
        <div class="lgc-actions">
            <button class="hmm-button lgc-primary" type="submit" data-testid="assistant-general-save">{t('Save')}</button>
            {#if config.prices_date}<span class="lgc-muted lgc-small" data-testid="assistant-prices">{t('Costs are estimated from the price list of {date} where the provider does not report them.', {date: config.prices_date})}</span>{/if}
        </div>
        <p class="lgc-settings-message lgc-cut" role="status" data-testid="assistant-general-message">
            {#if generalError}<span class="lgc-bad" title={generalError}>{generalError}</span>{:else if generalSaved}{generalSaved}{:else}&nbsp;{/if}
        </p>
    </form>
    <AssistantNotes />
</section>
<ConfirmDialog
    open={ask === 'remove'}
    title={t('Remove the provider?')}
    message={t('Its key is removed from this system.')}
    confirmLabel={t('Remove')}
    danger
    testId="confirm-assistant-remove"
    onconfirm={removeProvider}
    onclose={() => { ask = ''; removing = ''; }}
/>
