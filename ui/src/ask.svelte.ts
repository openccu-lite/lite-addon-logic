// The context buttons' way to the assistant: a button anywhere on the page (Explain on a
// program or a problem line, Why? on a run, Ask the assistant in the editor, the empty program
// list) puts a request here; the App opens the panel and the panel takes it. The buttons are
// drawn only once a provider is set up (`ready`), so the page stays as it was for who does not
// use the assistant. The program editor also says here what it holds, so every message written
// while it is open carries the unsaved draft.
import type {MessageContext} from './assistant.js';

export interface AskRequest {
    id: number;
    /** The message; empty only to open the panel at its input. */
    text: string;
    context: MessageContext;
    /** Sent at once (Explain, Why?), or left in the input for the person to finish. */
    send: boolean;
}

/** What an editor holds while it is open: its program, and the unsaved draft when it differs from the saved one. */
export type EditorContext = () => MessageContext;

export const assistantUI = $state<{ready: boolean; request: AskRequest | null; editor: EditorContext | null}>({ready: false, request: null, editor: null});

let next = 0;

/** Asks the assistant from a context button. */
export function askAssistant(text: string, context: MessageContext = {}, send = true): void {
    next += 1;
    assistantUI.request = {id: next, text, context, send};
}

/** The open editor's part of a message's context. */
export function editorContext(): MessageContext {
    return assistantUI.editor?.() ?? {};
}
