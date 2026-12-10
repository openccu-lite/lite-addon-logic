<script lang="ts">
    // A copy of occulite-ui's SidePanel (its main branch, f6f65c4) until a kit release carries it:
    // then this file goes and the import names 'occulite-ui'. Its two strings are in messages.ts.
    import type {Snippet} from 'svelte';

    import {t as kitT} from 'occulite-ui/i18n';

    /**
     * A panel at the side of the page that stays open while the user works in the page: an
     * assistant, details of what is selected, a help text. Put it into the page's row
     * (`display: flex; height: 100%`) after the page (`side="right"`, the default) or before it.
     *
     * - **Beside the page** it is a column of its own, `width` pixels wide; the page keeps the
     *   rest. With `resizable` (the default) the edge towards the page is a handle: drag it, or
     *   focus it and use the arrow keys (Home and End for the narrowest and widest). The app keeps
     *   the width (`bind:width`, `onresize` at the end of a drag) - in its storage, say.
     * - **Below 48rem** (768 px) it covers the whole window, as a dialog: the focus stays inside
     *   it while it is open and goes back to where it came from when it closes. `narrow={false}`
     *   keeps it beside the page at every width.
     * - **Escape** closes it while the focus is inside it, at every width.
     *
     * The panel draws the head (the title, the app's `actions`, the close button), the body that
     * scrolls (`children`) and an optional `footer` that does not - an input line, say. The head
     * and the footer keep their height whatever the content does, so nothing in the page moves
     * while the panel works. A closed panel takes no room and keeps no content mounted; an app
     * that wants its state across a close keeps it outside the panel.
     */
    interface Props {
        /** The panel is shown. */
        open?: boolean;
        /** Its heading, also its accessible name unless `label` is given. */
        title?: string;
        /** The accessible name when it differs from the title. */
        label?: string | undefined;
        /** Which side of the page it stands on. */
        side?: 'left' | 'right';
        /** The width beside the page, in pixels. */
        width?: number;
        minWidth?: number;
        maxWidth?: number;
        /** The edge towards the page is a handle that changes the width. */
        resizable?: boolean;
        /** Below 48rem it covers the window. */
        narrow?: boolean;
        /** The close button in the head; without it the app closes the panel itself. */
        closable?: boolean;
        /** The close button's name; the kit's "Close panel" by default. */
        closeLabel?: string | undefined;
        /** The handle's name; the kit's "Resize panel" by default. */
        resizeLabel?: string | undefined;
        /** The user closed the panel (the button or Escape). Without `bind:open` the app sets `open` itself. */
        onclose?: (() => void) | undefined;
        /** A drag or a key changed the width; called once at the end of a drag. */
        onresize?: ((width: number) => void) | undefined;
        /** Controls of the app's own in the head, before the close button. */
        actions?: Snippet | undefined;
        /** Below the body, a part that does not scroll. */
        footer?: Snippet | undefined;
        children?: Snippet | undefined;
        testId?: string | undefined;
    }

    let {
        open = $bindable(false),
        title = '',
        label = undefined,
        side = 'right',
        width = $bindable(360),
        minWidth = 280,
        maxWidth = 720,
        resizable = true,
        narrow = true,
        closable = true,
        closeLabel = undefined,
        resizeLabel = undefined,
        onclose = undefined,
        onresize = undefined,
        actions = undefined,
        footer = undefined,
        children = undefined,
        testId = undefined,
    }: Props = $props();

    /** The width below which the panel covers the window. */
    const NARROW = '(max-width: 48rem)';
    /** One arrow key moves the edge this far; with Shift ten times as far. */
    const STEP = 16;

    let small = $state(false);
    let panel = $state<HTMLElement | undefined>(undefined);
    let dragging = $state(false);

    const full = $derived(narrow && small);
    const shown = $derived(clamp(width));
    const name = $derived(label ?? (title === '' ? undefined : title));
    const closeText = $derived(closeLabel ?? kitT('Close panel'));
    const resizeText = $derived(resizeLabel ?? kitT('Resize panel'));
    const part = (what: string): string | undefined => (testId === undefined ? undefined : `${testId}-${what}`);

    function clamp(value: number): number {
        const low = Math.max(0, minWidth);
        const high = Math.max(low, maxWidth);
        return Math.round(Math.min(high, Math.max(low, Number.isFinite(value) ? value : low)));
    }

    $effect(() => {
        const query = window.matchMedia(NARROW);
        const follow = (): void => {
            small = query.matches;
        };
        follow();
        query.addEventListener('change', follow);
        return () => {
            query.removeEventListener('change', follow);
        };
    });

    /*
        Covering the window the panel is a dialog: the focus goes into it when it opens and back
        to where it was when it closes. Beside the page the focus stays where the user put it -
        the panel opens while they work in the page.
    */
    $effect(() => {
        if (!open || !full || panel === undefined) {
            return;
        }
        const before = document.activeElement instanceof HTMLElement ? document.activeElement : undefined;
        const target = panel;
        if (!target.contains(document.activeElement)) {
            (focusables(target)[0] ?? target).focus();
        }
        return () => {
            if (before?.isConnected === true) {
                before.focus();
            }
        };
    });

    function focusables(root: HTMLElement): HTMLElement[] {
        return [
            ...root.querySelectorAll<HTMLElement>(
                'a[href], button:not([disabled]), input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])',
            ),
        ].filter((element) => element.getClientRects().length > 0 || !hasLayout());
    }

    /** jsdom lays nothing out; there every element counts as visible. */
    function hasLayout(): boolean {
        return document.body.getBoundingClientRect().width > 0;
    }

    function close(): void {
        open = false;
        onclose?.();
    }

    function onKeyDown(event: KeyboardEvent): void {
        if (event.key === 'Escape') {
            if (closable || onclose !== undefined) {
                event.stopPropagation();
                close();
            }
            return;
        }
        if (event.key !== 'Tab' || !full || panel === undefined) {
            return;
        }
        const list = focusables(panel);
        const first = list[0];
        const last = list.at(-1);
        if (first === undefined || last === undefined) {
            event.preventDefault();
            panel.focus();
            return;
        }
        if (event.shiftKey && (document.activeElement === first || document.activeElement === panel)) {
            event.preventDefault();
            last.focus();
        } else if (!event.shiftKey && document.activeElement === last) {
            event.preventDefault();
            first.focus();
        }
    }

    /** The edge moves with the pointer; a panel on the right grows when the edge moves left. */
    function startDrag(event: PointerEvent): void {
        if (event.button !== 0) {
            return;
        }
        event.preventDefault();
        const handle = event.currentTarget as HTMLElement;
        try {
            handle.setPointerCapture(event.pointerId);
        } catch {
            // a synthetic event has no pointer to capture; the drag works without it
        }
        const startX = event.clientX;
        const startWidth = shown;
        const sign = side === 'right' ? -1 : 1;
        dragging = true;
        const move = (e: PointerEvent): void => {
            width = clamp(startWidth + sign * (e.clientX - startX));
        };
        const end = (): void => {
            dragging = false;
            handle.removeEventListener('pointermove', move);
            handle.removeEventListener('pointerup', end);
            handle.removeEventListener('pointercancel', end);
            if (width !== startWidth) {
                onresize?.(width);
            }
        };
        handle.addEventListener('pointermove', move);
        handle.addEventListener('pointerup', end);
        handle.addEventListener('pointercancel', end);
    }

    function onHandleKey(event: KeyboardEvent): void {
        const step = event.shiftKey ? STEP * 10 : STEP;
        const grow = side === 'right' ? 'ArrowLeft' : 'ArrowRight';
        const shrink = side === 'right' ? 'ArrowRight' : 'ArrowLeft';
        let next: number;
        if (event.key === grow) {
            next = shown + step;
        } else if (event.key === shrink) {
            next = shown - step;
        } else if (event.key === 'Home') {
            next = minWidth;
        } else if (event.key === 'End') {
            next = maxWidth;
        } else {
            return;
        }
        event.preventDefault();
        next = clamp(next);
        if (next !== shown) {
            width = next;
            onresize?.(next);
        }
    }
</script>

{#if open}
    <!-- svelte-ignore a11y_no_noninteractive_element_interactions (Escape and the focus trap) -->
    <aside
        class="hmm-sidepanel hmm-sidepanel-{side}"
        class:hmm-sidepanel-full={full}
        class:hmm-sidepanel-dragging={dragging}
        style:width={full ? undefined : `${String(shown)}px`}
        role={full ? 'dialog' : 'complementary'}
        aria-modal={full ? 'true' : undefined}
        aria-label={name}
        tabindex="-1"
        data-testid={testId}
        bind:this={panel}
        onkeydown={onKeyDown}
    >
        {#if resizable && !full}
            <!-- svelte-ignore a11y_no_noninteractive_tabindex (a focusable separator is the ARIA pattern for a splitter) -->
            <div
                class="hmm-sidepanel-handle"
                role="separator"
                aria-orientation="vertical"
                aria-label={resizeText}
                aria-valuenow={shown}
                aria-valuemin={minWidth}
                aria-valuemax={maxWidth}
                tabindex="0"
                data-testid={part('handle')}
                onpointerdown={startDrag}
                onkeydown={onHandleKey}
            ></div>
        {/if}
        <div class="hmm-sidepanel-head">
            <h2 class="hmm-sidepanel-title" title={title === '' ? undefined : title}>{title}</h2>
            {#if actions}
                <div class="hmm-sidepanel-actions" data-testid={part('actions')}>{@render actions()}</div>
            {/if}
            {#if closable}
                <button
                    type="button"
                    class="hmm-sidepanel-close"
                    aria-label={closeText}
                    title={closeText}
                    data-testid={part('close')}
                    onclick={close}>✕</button
                >
            {/if}
        </div>
        <div class="hmm-sidepanel-body" data-testid={part('body')}>
            {#if children}{@render children()}{/if}
        </div>
        {#if footer}
            <div class="hmm-sidepanel-footer" data-testid={part('footer')}>{@render footer()}</div>
        {/if}
    </aside>
{/if}

<style>
    /*
        Beside the page the panel is a column of the page's row with a fixed width; the page
        takes the rest (it needs `min-width: 0` to give room). The border is on the page's side.
    */
    .hmm-sidepanel {
        position: relative;
        display: flex;
        flex-direction: column;
        flex: none;
        align-self: stretch;
        box-sizing: border-box;
        max-width: 100%;
        height: 100%;
        min-height: 0;
        background: var(--hmm-bg);
        color: var(--hmm-fg);
        outline: none;
    }

    .hmm-sidepanel-right {
        border-left: 1px solid var(--hmm-border);
    }

    .hmm-sidepanel-left {
        border-right: 1px solid var(--hmm-border);
    }

    /* Below 48rem: the whole window, over everything the page draws. */
    .hmm-sidepanel-full {
        position: fixed;
        z-index: 45;
        inset: 0;
        width: auto;
        max-width: none;
        height: auto;
        border: none;
    }

    .hmm-sidepanel-dragging {
        user-select: none;
    }

    /* The handle is wider than its line, so it is easy to grab; it lies over the border. */
    .hmm-sidepanel-handle {
        position: absolute;
        z-index: 1;
        top: 0;
        bottom: 0;
        width: 7px;
        cursor: col-resize;
        touch-action: none;
    }

    .hmm-sidepanel-right > .hmm-sidepanel-handle {
        left: -4px;
    }

    .hmm-sidepanel-left > .hmm-sidepanel-handle {
        right: -4px;
    }

    .hmm-sidepanel-handle:hover,
    .hmm-sidepanel-handle:focus-visible,
    .hmm-sidepanel-dragging > .hmm-sidepanel-handle {
        background: linear-gradient(
            to right,
            transparent 2px,
            var(--hmm-accent) 2px,
            var(--hmm-accent) 5px,
            transparent 5px
        );
        outline: none;
    }

    /* As tall as a bar, whatever the title or the actions hold. */
    .hmm-sidepanel-head {
        display: flex;
        align-items: center;
        flex: none;
        gap: 6px;
        box-sizing: border-box;
        height: var(--hmm-header-height);
        padding: 0 6px 0 10px;
        border-bottom: 1px solid var(--hmm-border);
        background: var(--hmm-header-bg);
    }

    .hmm-sidepanel-title {
        flex: 1 1 auto;
        min-width: 0;
        margin: 0;
        overflow: hidden;
        font-size: 0.95rem;
        font-weight: 600;
        line-height: 1.2;
        text-overflow: ellipsis;
        white-space: nowrap;
    }

    .hmm-sidepanel-actions {
        display: flex;
        align-items: center;
        flex: none;
        gap: 4px;
    }

    .hmm-sidepanel-close {
        display: flex;
        align-items: center;
        justify-content: center;
        flex: none;
        width: 28px;
        height: 26px;
        padding: 0;
        border: 1px solid transparent;
        border-radius: var(--hmm-radius);
        background: none;
        color: var(--hmm-fg-muted);
        cursor: pointer;
    }

    .hmm-sidepanel-close:hover {
        border-color: var(--hmm-border);
        background: var(--hmm-control-bg-hover);
        color: var(--hmm-fg);
    }

    .hmm-sidepanel-body {
        flex: 1 1 auto;
        min-height: 0;
        overflow: auto;
        overscroll-behavior: contain;
    }

    .hmm-sidepanel-footer {
        flex: none;
        border-top: 1px solid var(--hmm-border);
    }
</style>
