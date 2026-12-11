<script lang="ts">
    // The AI assistant beside the page: a conversation with the model the addon talks to. A
    // message starts a turn in the addon; its steps come back as a stream of events (or, where
    // the stream does not get through, by asking again). The answer is shown as it is written,
    // each tool the assistant uses as one line. The browser keeps a copy of the conversations, so
    // they stay readable after the addon restarted - then they cannot go on.
    import {tick, untrack} from 'svelte';
    import {i18n, t} from 'occulite-ui/i18n';

    import HelpLink from './HelpLink.svelte';
    import ProposalCard from './ProposalCard.svelte';
    import {SidePanel} from 'occulite-ui';
    import {assistantUI, type AskRequest} from './ask.svelte.js';
    import {ApiError, apiUrl, del, get, post, put} from './api.js';
    import {EMPTY, apply, dropCopy, errorText, fullness, loadCopies, markdown, noteLine, noteUndo, noteUndone, providerName, replaceProposal, storeCopy, toolText, usageLine, type AssistantEvent, type Copy, type ConversationView, type MessageContext, type NoteEvent, type Proposal, type Shown} from './assistant.js';

    let {
        open = $bindable(false),
        context = () => ({}),
        onopen = () => {},
        onchanged = () => {},
    }: {
        open?: boolean;
        /** Where the user is when a message goes out: the open program, say. */
        context?: () => MessageContext;
        /** Opens a proposal for a program in the editor. */
        onopen?: (p: Proposal) => void;
        /** A proposal was applied or undone: the page's data is asked again. */
        onchanged?: () => void;
    } = $props();

    const WIDTH_KEY = 'logic.assistant.width';
    let width = $state(Number(localStorage.getItem(WIDTH_KEY)) || 400);

    let conv = $state<ConversationView | null>(null);
    let shown = $state<Shown>(EMPTY);
    // a copy from the browser whose conversation the addon no longer has: read only
    let readOnly = $state(false);
    let copies = $state<Copy[]>(loadCopies());
    let text = $state('');
    let busy = $state(false);
    let error = $state('');
    let body = $state<HTMLElement | undefined>(undefined);
    let input = $state<HTMLTextAreaElement | undefined>(undefined);
    // on a narrow screen (a phone) the input's placeholder leaves out the key hint: it would wrap
    // past the input's three rows
    const NARROW = '(max-width: 48rem)';
    let narrow = $state(window.matchMedia(NARROW).matches);
    $effect(() => {
        const q = window.matchMedia(NARROW);
        const on = () => (narrow = q.matches);
        q.addEventListener('change', on);
        return () => q.removeEventListener('change', on);
    });
    // the proposal being applied, discarded or undone
    let acting = $state('');
    // "apply without asking" for this conversation: off for every new one
    let auto = $state(false);

    const running = $derived(shown.state !== '' || (conv?.running ?? false));
    const usage = $derived(usageLine(shown.usage, i18n.language));
    const full = $derived(fullness(shown.usage));

    let source: EventSource | null = null;
    let polling = false;

    function stopListening() {
        source?.close();
        source = null;
        polling = false;
    }

    function take(events: AssistantEvent[]) {
        if (events.length === 0) return;
        shown = apply(shown, events);
        keep();
        follow();
    }

    /** The copy in the browser, after every change. */
    function keep() {
        if (!conv) return;
        copies = storeCopy({id: conv.id, title: conv.title || firstQuestion(), provider: providerName(conv.provider), last: new Date().toISOString(), shown: $state.snapshot(shown) as Shown});
    }

    function firstQuestion(): string {
        const q = shown.items.find((i) => i.kind === 'user');
        return q && q.kind === 'user' ? q.text.slice(0, 80) : '';
    }

    /** The newest line stays in view while the user has not scrolled up. */
    async function follow() {
        if (!body) return;
        const atEnd = body.scrollHeight - body.scrollTop - body.clientHeight < 60;
        await tick();
        if (atEnd && body) body.scrollTop = body.scrollHeight;
    }

    /** Events while a turn runs: a stream; where it fails before the first event, asking again. */
    function listen() {
        if (!conv || source || polling) return;
        const id = conv.id;
        let got = false;
        if (typeof EventSource !== 'undefined') {
            source = new EventSource(apiUrl(`api/v1/assistant/conversations/${id}/events?after=${shown.seq}`), {withCredentials: true});
            source.onmessage = (m) => {
                got = true;
                if (conv?.id === id) take([JSON.parse(m.data) as AssistantEvent]);
            };
            source.addEventListener('end', () => {
                stopListening();
                if (conv?.id === id) refreshView();
            });
            source.onerror = () => {
                // the browser would try again by itself; the poll takes over instead
                source?.close();
                source = null;
                if (conv?.id === id && (!got || running)) poll(id);
            };
            return;
        }
        poll(id);
    }

    async function poll(id: string) {
        if (polling) return;
        polling = true;
        try {
            while (polling && conv?.id === id) {
                const out = await get<{events: AssistantEvent[]; running: boolean}>(`api/v1/assistant/conversations/${id}/events?after=${shown.seq}`);
                take(out.events);
                if (!out.running && out.events.length === 0) break;
            }
        } catch (e) {
            if (conv?.id === id) error = errorOf(e);
        } finally {
            polling = false;
        }
        if (conv?.id === id) refreshView();
    }

    async function refreshView() {
        if (!conv) return;
        try {
            conv = await get<ConversationView>(`api/v1/assistant/conversations/${conv.id}`);
        } catch {
            /* gone: the copy stays */
        }
    }

    const errorOf = (e: unknown) => (e instanceof ApiError ? errorText(e.code, e.message) : (e as Error).message);

    /** Opens a conversation: the addon's when it still has it, else the browser's copy, read only. */
    async function openConversation(id: string) {
        stopListening();
        error = '';
        const copy = copies.find((c) => c.id === id);
        try {
            const view = await get<ConversationView>(`api/v1/assistant/conversations/${id}`);
            conv = view;
            auto = view.auto_apply;
            readOnly = false;
            shown = copy && copy.shown.seq <= view.seq ? copy.shown : EMPTY;
            const out = await get<{events: AssistantEvent[]; running: boolean}>(`api/v1/assistant/conversations/${id}/events?after=${shown.seq}`);
            shown = apply(shown, out.events);
            keep();
            if (out.running) listen();
        } catch {
            conv = copy ? {id: copy.id, title: copy.title, provider: {id: '', label: copy.provider, kind: '', model: ''}, created: copy.last, last: copy.last, running: false, auto_apply: false, full: false, seq: copy.shown.seq, usage: copy.shown.usage!} : null;
            shown = copy ? {...copy.shown, state: ''} : EMPTY;
            readOnly = copy !== undefined;
        }
        await tick();
        if (body) body.scrollTop = body.scrollHeight;
    }

    /** The newest conversation when the panel opens: the addon's, else the newest copy. */
    let started = false;
    let loading = $state(false);
    // a message typed while the newest conversation is still being opened goes into it
    let opened: Promise<unknown> = Promise.resolve();
    $effect(() => {
        if (!open || started) return;
        started = true;
        loading = true;
        opened = (async () => {
            try {
                const out = await get<{conversations: ConversationView[]}>('api/v1/assistant/conversations');
                const newest = [...out.conversations].sort((a, b) => b.last.localeCompare(a.last))[0];
                if (newest) return await openConversation(newest.id);
            } catch {
                /* the banner says it */
            }
            if (copies[0]) await openConversation(copies[0].id);
        })().finally(() => (loading = false));
        input?.focus();
    });

    // a context button's request (Explain, Why?, Ask the assistant), once the panel has opened
    // its conversation: a question is sent at once - in a new conversation when the open one
    // already has one - unless an answer is still coming; then, like "Ask the assistant", it
    // waits in the input. Its context goes with the next message sent.
    let handled = 0;
    let extra: MessageContext = {};
    $effect(() => {
        const r = assistantUI.request;
        if (!r || r.id === handled || !open || loading) return;
        handled = r.id;
        untrack(() => void request(r));
    });
    async function request(r: AskRequest) {
        if (r.send && !busy && !running) {
            if (readOnly || shown.items.length > 0) fresh();
            extra = r.context;
            text = r.text;
            return send();
        }
        extra = r.context;
        if (r.text) text = r.text;
        await tick();
        input?.focus();
    }
    $effect(() => () => stopListening());

    function fresh() {
        stopListening();
        conv = null;
        shown = EMPTY;
        readOnly = false;
        auto = false;
        error = '';
        extra = {};
        input?.focus();
    }

    async function send(e?: Event) {
        e?.preventDefault();
        const message = text.trim();
        if (!message || busy || running || readOnly) return;
        busy = true;
        error = '';
        try {
            await opened;
            if (readOnly) return;
            if (!conv) {
                conv = await post<ConversationView>('api/v1/assistant/conversations', {lang: i18n.language});
                if (auto) await put(`api/v1/assistant/conversations/${conv.id}/auto-apply`, {on: true});
            }
            conv = await post<ConversationView>(`api/v1/assistant/conversations/${conv.id}/messages`, {text: message, context: {...context(), ...extra, lang: i18n.language}});
            text = '';
            extra = {};
            listen();
        } catch (err) {
            error = errorOf(err);
        } finally {
            busy = false;
        }
    }

    /** Switches "apply without asking"; a conversation not started yet takes it at its start. */
    async function setAuto(on: boolean) {
        auto = on;
        if (!conv || readOnly) return;
        try {
            conv = await put<ConversationView>(`api/v1/assistant/conversations/${conv.id}/auto-apply`, {on});
        } catch (e) {
            auto = !on;
            error = errorOf(e);
        }
    }

    /** Undoes a note the assistant wrote or forgot; the line says so. */
    async function undoNote(seq: number, e: NoteEvent) {
        if (acting) return;
        acting = 'note';
        try {
            const u = noteUndo(e);
            if (u.method === 'DELETE') await del(u.path);
            else await post(u.path, u.body);
            shown = noteUndone(shown, seq);
            keep();
        } catch (err) {
            error = errorOf(err);
        } finally {
            acting = '';
        }
    }

    /** Applies, discards or undoes a proposal; its card shows the answer at once. */
    async function act(p: Proposal, what: 'apply' | 'discard' | 'undo') {
        if (!conv || acting) return;
        acting = p.id;
        try {
            const out = await post<{proposal: Proposal}>(`api/v1/assistant/conversations/${conv.id}/proposals/${p.id}/${what}`);
            shown = replaceProposal(shown, out.proposal);
            if (what !== 'discard') onchanged();
        } catch (e) {
            shown = replaceProposal(shown, {...p, error: errorOf(e)});
        } finally {
            acting = '';
            keep();
        }
    }

    async function stop() {
        if (!conv) return;
        try {
            await post(`api/v1/assistant/conversations/${conv.id}/cancel`);
        } catch (e) {
            error = errorOf(e);
        }
    }

    async function forget(id: string) {
        try {
            await del(`api/v1/assistant/conversations/${id}`);
        } catch {
            /* the addon had it no more */
        }
        copies = dropCopy(id);
        if (conv?.id === id) fresh();
    }

    function onKey(e: KeyboardEvent) {
        // Enter sends, Shift+Enter is a new line
        if (e.key === 'Enter' && !e.shiftKey && !e.isComposing) {
            e.preventDefault();
            send();
        }
    }

    const choice = $derived(conv?.id ?? '');
</script>

<SidePanel
    bind:open
    bind:width
    title={t('Assistant')}
    minWidth={320}
    maxWidth={900}
    onresize={(w) => localStorage.setItem(WIDTH_KEY, String(w))}
    testId="assistant"
>
    {#snippet actions()}
        <select class="hmm-input lgc-assistant-pick" value={choice} onchange={(e) => { const id = e.currentTarget.value; if (id) openConversation(id); else fresh(); }} title={t('Conversations')} aria-label={t('Conversations')} data-testid="assistant-pick">
            <option value="">{t('New conversation')}</option>
            {#each copies as c (c.id)}<option value={c.id}>{c.title || t('(no question yet)')}</option>{/each}
        </select>
        <button class="hmm-button" type="button" onclick={fresh} disabled={!conv} title={t('New conversation')} data-testid="assistant-new">{t('New')}</button>
        <HelpLink topic="assistant" />
    {/snippet}

    <div class="lgc-assistant-body" bind:this={body} data-testid="assistant-items">
        {#if shown.items.length === 0}
            <div class="lgc-assistant-empty" data-testid="assistant-empty">
                <p>{t('Ask about your programs: why one did not run, what it does, how to build something. The assistant reads what it needs and proposes changes; it changes nothing by itself.')}</p>
                <p class="lgc-muted lgc-small">{t('It can be wrong. Check what it says, and try a proposal out before it runs.')}</p>
            </div>
        {/if}
        {#each shown.items as item (item.seq)}
            {#if item.kind === 'user'}
                <div class="lgc-assistant-user" data-testid="assistant-user">{item.text}</div>
            {:else if item.kind === 'answer'}
                <!-- eslint-disable-next-line svelte/no-at-html-tags (markdown() escapes everything first) -->
                <div class="lgc-assistant-answer" data-testid="assistant-answer">{@html markdown(item.text)}</div>
            {:else if item.kind === 'tool'}
                <div class="lgc-assistant-tool" class:lgc-assistant-tool-failed={item.tool.failed} title={toolText(item.tool)} data-testid="assistant-tool">
                    <span class="lgc-assistant-tool-mark" aria-hidden="true">{item.tool.done ? (item.tool.failed ? '✕' : '✓') : '…'}</span>
                    <span class="lgc-cut">{toolText(item.tool)}</span>
                </div>
            {:else if item.kind === 'proposal'}
                <ProposalCard proposal={item.proposal} busy={acting !== ''} {readOnly} onapply={() => act(item.proposal, 'apply')} ondiscard={() => act(item.proposal, 'discard')}
                    onundo={() => act(item.proposal, 'undo')} onopen={() => onopen(item.proposal)} />
            {:else if item.kind === 'note'}
                <div class="lgc-assistant-note lgc-small" data-testid="assistant-note" data-action={item.event.action}>
                    <span class="lgc-cut" title={noteLine(item.event)}>{noteLine(item.event)}</span>
                    <span class="lgc-assistant-note-act">
                        {#if item.undone}
                            <span class="lgc-muted" data-testid="assistant-note-undone">{t('Undone')}</span>
                        {:else}
                            <button class="lgc-linklike" disabled={readOnly || acting !== ''} onclick={() => undoNote(item.seq, item.event)} data-testid="assistant-note-undo">{t('Undo')}</button>
                        {/if}
                    </span>
                </div>
            {:else}
                <div class="lgc-assistant-error" role="alert" data-testid="assistant-error" data-code={item.code}>{item.text}</div>
            {/if}
        {/each}
    </div>

    {#snippet footer()}
        <form class="lgc-assistant-input" onsubmit={send}>
            <!-- the state line is always there, so the input does not move when the assistant works -->
            <p class="lgc-assistant-state lgc-cut" role="status" data-testid="assistant-state">
                {#if error}<span class="lgc-bad" title={error}>{error}</span>{:else if readOnly}{t('This conversation ended when the addon restarted: it can be read, not continued.')}{:else if shown.state === 'calling' || shown.state === 'thinking' || running}{t('The assistant is working…')}{:else}&nbsp;{/if}
            </p>
            <textarea class="hmm-input" rows="3" bind:value={text} bind:this={input} onkeydown={onKey} disabled={readOnly} placeholder={narrow ? t('Ask the assistant…') : t('Ask the assistant… (Enter sends, Shift+Enter: new line)')} aria-label={t('Message to the assistant')} data-testid="assistant-text"></textarea>
            <div class="lgc-assistant-row">
                {#if running}
                    <button class="hmm-button lgc-assistant-send" type="button" onclick={stop} data-testid="assistant-stop">{t('Stop')}</button>
                {:else}
                    <button class="hmm-button lgc-primary lgc-assistant-send" type="submit" disabled={busy || readOnly || text.trim() === ''} data-testid="assistant-send">{t('Send')}</button>
                {/if}
                <span class="lgc-assistant-meter" title={t('How full the conversation is: {p} %', {p: Math.round(full * 100)})} aria-hidden="true"><span style:width={`${Math.round(full * 100)}%`} class:lgc-assistant-meter-high={full > 0.8}></span></span>
                <span class="lgc-muted lgc-small lgc-cut" title={usage} data-testid="assistant-usage">{usage || ' '}</span>
                {#if conv && !readOnly}<button class="lgc-linkbutton lgc-small" type="button" onclick={() => conv && forget(conv.id)} data-testid="assistant-forget">{t('Delete')}</button>{/if}
            </div>
            <div class="lgc-assistant-row lgc-assistant-model">
                <span class="lgc-muted lgc-small lgc-cut" data-testid="assistant-model">{conv ? providerName(conv.provider) : ' '}</span>
                <label class="lgc-small lgc-assistant-auto" title={t('Proposals are applied at once, for this conversation only; one that calls an address, runs a command or uses a secret still waits for you.')}>
                    <input type="checkbox" checked={auto} disabled={readOnly} onchange={(e) => setAuto(e.currentTarget.checked)} data-testid="assistant-auto" />
                    {t('Apply without asking')}
                </label>
                <HelpLink topic="assistant-changes" />
            </div>
        </form>
    {/snippet}
</SidePanel>
