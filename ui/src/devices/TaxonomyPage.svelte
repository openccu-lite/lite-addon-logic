<script lang="ts">
    // The rooms and functions (D-9, plan §3): the WebUI's "Räume" and "Gewerke" in a small
    // editor - create, rename, delete - written to the system's metadata, each undoable from the
    // notice that confirms it. Deleting asks first, in the page's own dialog, and says how many
    // devices lose the assignment.
    import Dialog from 'occulite-ui/components/Dialog';
    import {i18n, t} from 'occulite-ui/i18n';

    import HelpLink from '../HelpLink.svelte';
    import NoticeBar, {type Notice} from './NoticeBar.svelte';
    import {message, post, send} from '../api.js';
    import {listed, nodeName, type Node, type View} from './model.js';

    let {view, backHref}: {view: View; backHref: string} = $props();

    const lang = $derived(i18n.language === 'de' ? 'de' : 'en');
    let notice = $state<Notice | null>(null);
    let busy = $state(false);

    // the new names being typed, and the node being renamed with its field
    let fresh = $state<Record<string, string>>({room: '', function: ''});
    let editing = $state('');
    let draft = $state('');

    // the node whose deletion is asked for
    let doomed = $state<Node | null>(null);
    let asking = $state(false);

    const sections = $derived([
        {
            enum: 'room',
            title: t('Rooms'),
            nodes: view.rooms,
            placeholder: t('New room'),
            empty: t('No room has been created yet.'),
        },
        {
            enum: 'function',
            title: t('Functions'),
            nodes: view.functions,
            placeholder: t('New function'),
            empty: t('No function has been created yet.'),
        },
    ]);

    /** How many devices have the node or one below it (on the device or a channel). */
    function members(id: string): number {
        const inside = (p: string) => p === id || p.startsWith(id + '/');
        return listed(view.devices).filter((d) => d.rooms.some(inside) || d.functions.some(inside)).length;
    }

    const count = (n: number) => (n === 1 ? t('1 device') : t('{n} devices', {n}));
    const nameOf = (n: Node) => nodeName(n.id.startsWith('room/') ? view.rooms : view.functions, n.id, lang);
    const own = (n: Node) => n.own?.[lang] ?? nameOf(n);
    const pathOf = (id: string) => id.split('/').map(encodeURIComponent).join('/');

    async function write(f: () => Promise<{undo: string}>, text: string) {
        if (busy) return false;
        busy = true;
        try {
            const res = await f();
            notice = {text, undo: res.undo};
            return true;
        } catch (e) {
            notice = {text: t('It could not be written: {error}', {error: message(e)}), error: true};
            return false;
        } finally {
            busy = false;
        }
    }

    async function create(enumId: string) {
        const name = (fresh[enumId] ?? '').trim();
        if (!name) return;
        if (await write(() => post(`api/v1/taxonomy/${enumId}`, {name}), t('"{name}" has been created.', {name})))
            fresh[enumId] = '';
    }

    function startRename(n: Node) {
        editing = n.id;
        draft = own(n);
    }

    async function rename(n: Node) {
        const name = draft.trim();
        if (!name || name === own(n)) {
            editing = '';
            return;
        }
        if (
            await write(
                () => send('PATCH', `api/v1/taxonomy/${pathOf(n.id)}`, {name, lang}),
                t('"{name}" has been renamed.', {name}),
            )
        )
            editing = '';
    }

    function askDelete(n: Node) {
        doomed = n;
        asking = true;
    }

    async function remove() {
        const n = doomed;
        asking = false;
        if (!n) return;
        await write(
            () => send('DELETE', `api/v1/taxonomy/${pathOf(n.id)}`, undefined),
            t('"{name}" has been deleted.', {name: nameOf(n)}),
        );
        doomed = null;
    }
</script>

<section class="dev-section" data-testid="taxonomy">
    <nav class="dev-crumbs">
        <a href={backHref} data-testid="back">{t('Devices')}</a> <span aria-hidden="true">›</span>
        <span>{t('Rooms and functions')}</span>
    </nav>
    <h1 class="dev-title">{t('Rooms and functions')} <HelpLink topic="device-rooms" /></h1>
    <NoticeBar bind:notice />
    <div class="dev-taxonomy">
        {#each sections as sec (sec.enum)}
            <section class="dev-taxonomy-list" data-testid="taxonomy-{sec.enum}">
                <h2 class="dev-group-title">{sec.title}</h2>
                {#if sec.nodes.length === 0}<p class="dev-muted" data-testid="taxonomy-empty">{sec.empty}</p>{/if}
                <ul>
                    {#each sec.nodes as n (n.id)}
                        <li class="dev-node" data-testid="node" data-id={n.id}>
                            {#if editing === n.id}
                                <input
                                    class="hmm-input dev-node-input"
                                    aria-label={t('Name')}
                                    bind:value={draft}
                                    onkeydown={(e) => {
                                        if (e.key === 'Enter') void rename(n);
                                        if (e.key === 'Escape') editing = '';
                                    }}
                                    data-testid="node-input"
                                />
                                <button
                                    type="button"
                                    class="hmm-button dev-node-button"
                                    disabled={busy}
                                    onclick={() => rename(n)}
                                    data-testid="node-apply">{t('Apply')}</button
                                >
                                <button
                                    type="button"
                                    class="hmm-button dev-node-button"
                                    onclick={() => (editing = '')}
                                    data-testid="node-cancel">{t('Cancel')}</button
                                >
                            {:else}
                                <span class="dev-node-name" title={nameOf(n)} data-testid="node-name">{nameOf(n)}</span>
                                <span class="dev-muted dev-node-count" data-testid="node-count"
                                    >{count(members(n.id))}</span
                                >
                                <button
                                    type="button"
                                    class="hmm-button dev-node-button"
                                    onclick={() => startRename(n)}
                                    data-testid="node-rename">{t('Rename')}</button
                                >
                                <button
                                    type="button"
                                    class="hmm-button dev-node-button"
                                    onclick={() => askDelete(n)}
                                    data-testid="node-delete">{t('Delete')}</button
                                >
                            {/if}
                        </li>
                    {/each}
                </ul>
                <form class="dev-node dev-node-new" onsubmit={(e) => (e.preventDefault(), create(sec.enum))}>
                    <input
                        class="hmm-input dev-node-input"
                        aria-label={sec.placeholder}
                        placeholder={sec.placeholder}
                        bind:value={fresh[sec.enum]}
                        data-testid="node-new"
                    />
                    <button
                        type="submit"
                        class="hmm-button dev-node-button"
                        disabled={busy || !(fresh[sec.enum] ?? '').trim()}
                        data-testid="node-add">{t('Add')}</button
                    >
                </form>
            </section>
        {/each}
    </div>
</section>

<Dialog
    bind:open={asking}
    title={doomed ? t('Delete "{name}"?', {name: nameOf(doomed)}) : ''}
    width="440px"
    testId="delete-dialog"
>
    {#if doomed}
        {@const n = members(doomed.id)}
        <p data-testid="delete-text">
            {n > 1
                ? t(
                      '{n} devices are assigned to it; the assignment is removed. Rooms or functions below it are deleted with it.',
                      {n},
                  )
                : n === 1
                  ? t(
                        'One device is assigned to it; the assignment is removed. Rooms or functions below it are deleted with it.',
                    )
                  : t('No device is assigned to it.')}
        </p>
    {/if}
    {#snippet buttons()}
        <button type="button" class="hmm-button" onclick={() => (asking = false)} data-testid="delete-cancel"
            >{t('Cancel')}</button
        >
        <button type="button" class="hmm-button hmm-button-danger" onclick={remove} data-testid="delete-confirm"
            >{t('Delete')}</button
        >
    {/snippet}
</Dialog>
