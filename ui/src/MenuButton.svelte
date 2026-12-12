<script module lang="ts">
    export interface MenuEntry {
        id: string;
        label: string;
        testId: string;
        title?: string;
        disabled?: boolean;
        danger?: boolean;
        /** A line above this entry. */
        separator?: boolean;
    }
</script>

<script lang="ts">
    // A button that opens a short menu under it (the program page's "Run ▾" and "More ▾", a
    // device page's "⋯" with icon="⋯" - the label then is its name and tooltip only): the
    // entries keep their own test ids and titles, a disabled one says why in its title, a danger
    // one is red text. Escape, a click outside or a choice closes it; the arrow keys move.
    let {
        label,
        entries,
        onselect,
        testId,
        title = '',
        align = 'start',
        icon = '',
    }: {
        label: string;
        entries: MenuEntry[];
        onselect: (id: string) => void;
        testId: string;
        title?: string;
        /** Which edge of the button the menu lines up with. */
        align?: 'start' | 'end';
        /** A sign that stands for the label on the button ("⋯"), without "▾". */
        icon?: string;
    } = $props();

    let open = $state(false);
    let root = $state<HTMLSpanElement | undefined>(undefined);

    // a list that would leave the window at its right end opens from the button's right edge
    // instead (a button far right in a row, a phone's width)
    let list = $state<HTMLDivElement | undefined>(undefined);
    let flip = $state(false);
    $effect(() => {
        if (!open) flip = false;
        else if (list && !flip && list.getBoundingClientRect().right > document.documentElement.clientWidth) flip = true;
    });

    function toggle() {
        open = !open;
        if (open) queueMicrotask(() => root?.querySelector<HTMLButtonElement>('[role="menuitem"]:not(:disabled)')?.focus());
    }
    function choose(e: MenuEntry) {
        if (e.disabled) return;
        open = false;
        onselect(e.id);
    }
    function keys(ev: KeyboardEvent) {
        if (!open) return;
        if (ev.key === 'Escape') {
            ev.preventDefault();
            open = false;
            root?.querySelector<HTMLButtonElement>('.lgc-menu-button')?.focus();
            return;
        }
        if (ev.key !== 'ArrowDown' && ev.key !== 'ArrowUp') return;
        ev.preventDefault();
        const items = [...(root?.querySelectorAll<HTMLButtonElement>('[role="menuitem"]:not(:disabled)') ?? [])];
        const at = items.indexOf(document.activeElement as HTMLButtonElement);
        items[(at + (ev.key === 'ArrowDown' ? 1 : items.length - 1)) % items.length]?.focus();
    }
</script>

<svelte:window onmousedown={(ev) => open && root && ev.target instanceof Node && !root.contains(ev.target) && (open = false)} />

<!-- svelte-ignore a11y_no_static_element_interactions -->
<span class="lgc-menu" bind:this={root} onkeydown={keys}>
    {#if icon}
        <button class="hmm-button lgc-menu-button lgc-menu-icon" aria-haspopup="menu" aria-expanded={open} aria-label={label} title={title || label} onclick={toggle} data-testid={testId}>{icon}</button>
    {:else}
        <button class="hmm-button lgc-menu-button" aria-haspopup="menu" aria-expanded={open} {title} onclick={toggle} data-testid={testId}>{label} <span aria-hidden="true">▾</span></button>
    {/if}
    {#if open}
        <div class="lgc-menu-list" class:lgc-menu-end={align === 'end' || flip} bind:this={list} role="menu" aria-label={label} data-testid="{testId}-list">
            {#each entries as e (e.id)}
                {#if e.separator}<div class="lgc-menu-separator" role="separator"></div>{/if}
                <button class="lgc-menu-item" class:lgc-menu-danger={e.danger} role="menuitem" disabled={e.disabled} title={e.title ?? ''} onclick={() => choose(e)} data-testid={e.testId}>{e.label}</button>
            {/each}
        </div>
    {/if}
</span>

<style>
    .lgc-menu {
        position: relative;
        display: inline-flex;
    }
    .lgc-menu-button {
        white-space: nowrap;
    }
    .lgc-menu-icon {
        width: 2.4em;
        padding-left: 0;
        padding-right: 0;
        font-weight: 700;
        line-height: 1;
    }
    .lgc-menu-list {
        position: absolute;
        top: calc(100% + 2px);
        left: 0;
        z-index: 50;
        min-width: 12rem;
        padding: 2px 0;
        border: 1px solid var(--hmm-border-strong);
        border-radius: var(--hmm-radius);
        background: var(--hmm-bg);
        box-shadow: var(--hmm-shadow-menu);
    }
    .lgc-menu-end {
        left: auto;
        right: 0;
    }
    .lgc-menu-item {
        display: block;
        width: 100%;
        padding: 4px 12px;
        border: none;
        background: none;
        color: inherit;
        font: inherit;
        text-align: left;
        white-space: nowrap;
        cursor: pointer;
    }
    .lgc-menu-item:hover:not(:disabled),
    .lgc-menu-item:focus-visible {
        background: var(--hmm-row-selected);
        color: var(--hmm-row-selected-text);
        outline: none;
    }
    .lgc-menu-item:disabled {
        opacity: 0.45;
        cursor: default;
    }
    .lgc-menu-danger {
        color: var(--hmm-error);
    }
    .lgc-menu-separator {
        height: 1px;
        margin: 2px 0;
        background: var(--hmm-border-muted);
    }
</style>
