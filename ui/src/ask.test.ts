import {describe, expect, it} from 'vitest';

import {askAssistant, assistantUI, editorContext} from './ask.svelte.js';

describe('the context buttons', () => {
    it('put a request with a new number each time', () => {
        askAssistant('What does this program do?', {program: 'markise'});
        const first = assistantUI.request!;
        expect(first).toMatchObject({text: 'What does this program do?', context: {program: 'markise'}, send: true});
        askAssistant('');
        expect(assistantUI.request).toMatchObject({text: '', context: {}, send: true});
        askAssistant('A program that ', {}, false);
        expect(assistantUI.request!.send).toBe(false);
        expect(assistantUI.request!.id).toBe(first.id + 2);
    });

    it('take the open editor into every message, nothing without one', () => {
        assistantUI.editor = null;
        expect(editorContext()).toEqual({});
        assistantUI.editor = () => ({program: 'markise', draft: 'name: x\n'});
        expect(editorContext()).toEqual({program: 'markise', draft: 'name: x\n'});
        assistantUI.editor = null;
    });
});
