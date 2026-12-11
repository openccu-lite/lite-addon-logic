<script lang="ts">
    // The source editor: a program as the text of its file (YAML), for those who would rather
    // type than click. The text is checked while it is typed - by the editor itself as far as
    // YAML goes, by the addon as a save would - with what is wrong marked at its line; "Save"
    // goes the way of every save (checked, written in the addon's own form, a new version) and
    // never writes over a program that was saved in the meantime. Beside the text: the
    // program's versions, each compared with the text in the editor, and taken into it.
    import {onMount, untrack} from 'svelte';
    import {Dialog} from 'occulite-ui';
    import {t} from 'occulite-ui/i18n';

    import ConfirmDialog from './ConfirmDialog.svelte';
    import DryRunDialog from './DryRunDialog.svelte';
    import HelpLink from './HelpLink.svelte';
    import VersionCompare from './VersionCompare.svelte';
    import {ApiError, get, post, put} from './api.js';
    import {askAssistant, assistantUI, type EditorContext} from './ask.svelte.js';
    import type {Context, ProgramView} from './model.js';
    import {CHECK_DELAY, problemsOf, problemsText, saveFailure, sourceState, stateText, type Problem, type Source} from './source.js';
    import type {SourceHandle} from './source-editor.js';

    let {
        view,
        ctx,
        onclose,
        ondirty,
        onsaved,
    }: {
        view: ProgramView;
        ctx: Context;
        onclose: () => void;
        ondirty: (dirty: boolean) => void;
        /** The program was saved: the page's data is asked again. */
        onsaved: () => void;
    } = $props();

    // svelte-ignore state_referenced_locally
    const key = view.program.key;
    const url = `api/v1/programs/${key}/source`;

    let host = $state<HTMLElement>();
    let handle: SourceHandle | null = null;
    let loaded = $state(false);
    // the text in the editor, the file as it is saved, and the revision a save names
    let text = $state('');
    let saved = $state('');
    let revision = '';
    let problems = $state<Problem[]>([]);
    let error = $state('');
    let busy = $state(false);
    // somebody else saved the program while this text was edited
    let stale = $state(false);
    let justSaved = $state(false);
    let tab = $state<'text' | 'versions'>('text');
    let mode = $state<'change' | 'now'>('now');
    let leaving = $state(false);
    let conflict = $state(false);
    let trying = $state(false);
    let timer: ReturnType<typeof setTimeout> | undefined;

    const dirty = $derived(text !== saved);
    const status = $derived(sourceState(text, saved, stale, justSaved));
    const said = $derived(error || problemsText(problems));
    const message = (e: unknown) => (e instanceof ApiError || e instanceof Error ? e.message : String(e));

    $effect(() => ondirty(dirty));

    function show(list: Problem[]) {
        problems = list;
        handle?.setProblems(list);
    }

    // the addon's check, a moment after the last keystroke; an answer for a text that is not
    // the editor's any more is dropped
    async function check() {
        const of = text;
        try {
            const found = problemsOf(await post(url + '/check', {text: of}));
            if (of === text) show(found);
        } catch {
            /* a save will say what is wrong */
        }
    }

    function changed(next: string) {
        text = next;
        justSaved = false;
        error = '';
        if (text === saved) stale = false;
        // what is no YAML is said at once; what the addon finds replaces it
        const syntax = handle?.syntax(t('This is not YAML as the editor reads it.')) ?? [];
        if (syntax.length > 0) show(syntax);
        clearTimeout(timer);
        timer = setTimeout(check, CHECK_DELAY);
    }

    onMount(() => {
        let gone = false;
        // while it is open, a message to the assistant carries the text when it is not saved
        const mine: EditorContext = () => ({program: key, ...(dirty ? {draft: text} : {})});
        assistantUI.editor = mine;
        void (async () => {
            try {
                const [mod, src] = await Promise.all([import('./source-editor.js'), get<Source>(url)]);
                if (gone || !host) return;
                saved = text = src.text;
                revision = src.revision;
                handle = mod.createSourceEditor(host, {
                    text: src.text,
                    label: t('Source of {name}', {name: view.program.name}),
                    phrases: Object.fromEntries(mod.PHRASES.map((p) => [p, t('cm.' + p)])),
                    onchange: changed,
                    onsave: () => void save(),
                });
                loaded = true;
            } catch (e) {
                error = message(e);
            }
        })();
        return () => {
            gone = true;
            clearTimeout(timer);
            handle?.destroy();
            ondirty(false);
            if (assistantUI.editor === mine) assistantUI.editor = null;
        };
    });

    // the program as the page knows it changed: by this editor's own save (then the revision is
    // the known one), or by somebody else - a text without changes follows, one with changes
    // says so and is not touched
    const fingerprint = $derived(JSON.stringify(view.program));
    let seen = '';
    $effect(() => {
        const now = fingerprint;
        untrack(() => {
            if (seen && now !== seen && loaded) void theirs();
            seen = now;
        });
    });
    async function theirs() {
        try {
            const src = await get<Source>(url);
            if (src.revision === revision || busy) return;
            if (text === saved) {
                saved = src.text;
                revision = src.revision;
                handle?.setText(src.text);
            } else {
                stale = true;
            }
        } catch {
            /* the program may be gone: the page leaves the editor then */
        }
    }

    async function save() {
        if (busy || !handle || !dirty) return;
        busy = true;
        error = '';
        try {
            const out = await put<Source>(url, {text, revision});
            saved = out.text;
            revision = out.revision;
            stale = false;
            // the file is written in the addon's own form: the editor shows what is saved
            handle.setText(out.text);
            text = out.text;
            show([]);
            justSaved = true;
            onsaved();
        } catch (e) {
            const failure = saveFailure(e);
            if (failure.changed) await conflicted();
            else {
                show(failure.problems);
                error = failure.error;
            }
        }
        busy = false;
    }

    // nothing was written: the editor learns what is saved now, so the versions tab compares with
    // it and a second "Save" - a decision made with that in view - writes over it
    async function conflicted() {
        try {
            const src = await get<Source>(url);
            saved = src.text;
            revision = src.revision;
            stale = text !== saved;
            conflict = stale;
        } catch (e) {
            error = message(e);
        }
    }

    function discard() {
        conflict = false;
        stale = false;
        handle?.setText(saved);
    }

    function compare() {
        conflict = false;
        mode = 'now';
        tab = 'versions';
    }

    function take(_hash: string, version: string) {
        handle?.setText(version);
        showText();
    }

    function showText() {
        tab = 'text';
        // (the editor was hidden: it measures itself again)
        requestAnimationFrame(() => handle?.view.requestMeasure());
    }

    function reveal() {
        const line = problems[0]?.line ?? 0;
        if (error || line === 0) return;
        if (tab === 'text') {
            handle?.reveal(line);
            return;
        }
        showText();
        requestAnimationFrame(() => handle?.reveal(line));
    }

    function close() {
        if (dirty) leaving = true;
        else onclose();
    }
</script>

<section class="lgc-section lgc-section-wide lgc-tablepage lgc-src" data-testid="source-editor">
    <div class="lgc-section-head">
        <h2 class="lgc-cut" title={view.program.name} data-testid="source-name">{t('Source: {name}', {name: view.program.name})}</h2>
        <HelpLink topic="source" />
        <span class="lgc-spacer"></span>
        <button class="hmm-button" onclick={() => (trying = true)} disabled={!loaded || dirty || view.problems.length > 0}
            title={dirty ? t('Save first: the dry run tries the program as it is saved.') : t('What the program would do - nothing is sent or written.')} data-testid="source-dry-run">{t('Dry run…')}</button>
        {#if assistantUI.ready}
            <button class="hmm-button" onclick={() => askAssistant('', {}, false)} title={t('The assistant sees this text as it is now, saved or not.')} data-testid="source-ask">{t('Ask the assistant')}</button>
        {/if}
        <button class="hmm-button" onclick={close} data-testid="source-close">{t('Close')}</button>
        <button class="hmm-button lgc-primary" onclick={save} disabled={!loaded || busy || !dirty} title={t('Save (Ctrl+S): checked, and kept as a new version')} data-testid="source-save">{t('Save')}</button>
    </div>
    <p class="lgc-muted lgc-small lgc-src-hint">{t('The program as the text of its file. Saving checks it and writes it in Logic\'s own form: the order, the quotes and the comments are Logic\'s, comments of your own are not kept.')}</p>
    <div class="lgc-src-bar">
        <div class="lgc-src-tabs" role="tablist">
            <button class="hmm-button" class:lgc-src-on={tab === 'text'} role="tab" aria-selected={tab === 'text'} onclick={showText} data-testid="source-tab-text">{t('Text')}</button>
            <button class="hmm-button" class:lgc-src-on={tab === 'versions'} role="tab" aria-selected={tab === 'versions'} onclick={() => (tab = 'versions')} data-testid="source-tab-versions">{t('Versions and differences')}</button>
        </div>
        <span class={'lgc-src-state lgc-cut lgc-small lgc-src-' + status} title={stateText(status)} role="status" data-testid="source-state">{stateText(status)}</span>
    </div>
    <div class="lgc-src-said lgc-small" role="alert">
        {#if said}
            <button class="lgc-linklike lgc-error-inline lgc-cut" title={said} onclick={reveal} data-testid="source-problem">{said}</button>
        {/if}
    </div>
    <div class="lgc-tablebox lgc-src-body">
        <div class="lgc-src-text" class:lgc-src-hidden={tab !== 'text'} bind:this={host} data-testid="source-host">
            {#if !loaded && !error}<p class="lgc-muted lgc-src-loading">{t('Loading…')}</p>{/if}
        </div>
        {#if tab === 'versions'}
            <VersionCompare kind="programs" {key} against={text} bind:mode nowLabel={t('from this version to the text in the editor')} actionLabel={t('Take into the editor')}
                sameTitle={t('This version is what the editor holds.')} actionTestId="version-take" onaction={take}
                confirm={dirty ? {title: t('Replace the text in the editor?'), message: t('The text in the editor is not saved. It is replaced by this version; nothing is saved by that.'), label: t('Replace'), testId: 'confirm-take'} : null} />
        {/if}
    </div>
</section>
<ConfirmDialog open={leaving} title={t('Discard the changes?')} message={t('The program was changed and is not saved yet.')} confirmLabel={t('Discard')} danger testId="confirm-discard"
    onconfirm={() => { leaving = false; onclose(); }} onclose={() => (leaving = false)} />
<Dialog open={conflict} title={t('The program was changed in the meantime')} width="32rem" onclose={() => (conflict = false)} testId="source-conflict">
    <p>{t('{name} was saved by somebody else while you were editing it. Nothing was written. Compare your text with what is saved now; saving again writes your text over it.', {name: view.program.name})}</p>
    {#snippet buttons()}
        <button class="hmm-button hmm-button-danger" onclick={discard} data-testid="source-conflict-discard">{t('Discard my changes')}</button>
        <button class="hmm-button lgc-primary" onclick={compare} data-testid="source-conflict-compare">{t('Compare')}</button>
    {/snippet}
</Dialog>
{#if trying}<DryRunDialog program={view.program} {ctx} onclose={() => (trying = false)} />{/if}
