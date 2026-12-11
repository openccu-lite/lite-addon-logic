// What the links tab keeps while the page is open: the link removed last, whose snapshot makes it
// again ("Undo" in the list's notice, links-plan §1.3) - in the page only, never on the system.
import type {Snapshot} from './link-edit.js';

export const removed = $state<{snapshot: Snapshot | null; title: string}>({snapshot: null, title: ''});
