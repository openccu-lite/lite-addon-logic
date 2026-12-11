// The keyboard (plan §5.4): `/` focuses the search, Enter opens, Esc closes, Ctrl+S is
// "Übernehmen". The page's own keys only act while the user is not typing into a field, and never
// while a dialog or a menu is open - those take their keys themselves (Esc closes them).

/** Whether a key went to something the user types into: an input, a text area, a select, an editable element. */
export function typing(target: EventTarget | null): boolean {
    if (!target || typeof (target as Element).closest !== 'function') return false;
    const el = target as HTMLElement;
    if (el.isContentEditable) return true;
    return el.closest('input, textarea, select, [contenteditable=""], [contenteditable="true"]') !== null;
}

/** Whether a dialog or a menu is open over the page. */
export const overlayOpen = (doc: Document = document) =>
    doc.querySelector('dialog[open], [role="dialog"], [role="menu"]') !== null;

/** Whether a key is the page's "/" - focus the search: no modifier, not typing, nothing open. */
export const isSearchKey = (e: KeyboardEvent, doc: Document = document) =>
    e.key === '/' && !e.ctrlKey && !e.metaKey && !e.altKey && !typing(e.target) && !overlayOpen(doc);

/** Whether a key is Ctrl+S (Cmd+S on a Mac) - "Übernehmen". */
export const isSaveKey = (e: KeyboardEvent) => (e.ctrlKey || e.metaKey) && !e.altKey && e.key.toLowerCase() === 's';
