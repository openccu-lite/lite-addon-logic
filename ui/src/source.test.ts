import {readdirSync, readFileSync} from 'node:fs';
import {undo} from '@codemirror/commands';
import {EditorState} from '@codemirror/state';
import {yaml} from '@codemirror/lang-yaml';
import {ensureSyntaxTree} from '@codemirror/language';
import {diagnosticCount} from '@codemirror/lint';
import {addMessages, setLanguage} from 'occulite-ui/i18n';
import {afterEach, beforeAll, describe, expect, it, vi} from 'vitest';

import {ApiError} from './api.js';
import {MESSAGES} from './messages.js';
import {problemsOf, problemsText, problemText, saveFailure, sourceState, stateText} from './source.js';
import {createSourceEditor, diagnostics, PHRASES, syntaxProblems, type SourceHandle} from './source-editor.js';

beforeAll(() => addMessages(MESSAGES));

describe('what the addon says about a source', () => {
    it('reads the problems of a check and of a refused save', () => {
        expect(problemsOf({problems: []})).toEqual([]);
        expect(problemsOf({problems: [{line: 3, message: 'a'}, {line: 0, message: 'b'}, {message: 'c'}, {line: 'x', message: 'd'}, {line: 2}, null]})).toEqual([
            {line: 3, message: 'a'},
            {line: 0, message: 'b'},
            {line: 0, message: 'c'},
            {line: 0, message: 'd'},
        ]);
        expect(problemsOf({})).toEqual([]);
        expect(problemsOf(null)).toEqual([]);
        expect(problemsOf('no JSON')).toEqual([]);
    });
    it('tells a save over a newer file from a refused text and from a failure', () => {
        expect(saveFailure(new ApiError(409, 'changed', 'the program x was changed in the meantime'))).toEqual({changed: true, problems: [], error: ''});
        expect(saveFailure(new ApiError(422, 'invalid', 'm', {error: 'invalid', message: 'm', problems: [{line: 2, message: 'm'}]}))).toEqual({changed: false, problems: [{line: 2, message: 'm'}], error: ''});
        // refused for what is in no line (a value the device does not take): the message is the problem
        expect(saveFailure(new ApiError(422, 'invalid', 'rule 1: no such value', {error: 'invalid'}))).toEqual({changed: false, problems: [{line: 0, message: 'rule 1: no such value'}], error: ''});
        expect(saveFailure(new ApiError(409, 'in-use', 'used'))).toEqual({changed: false, problems: [{line: 0, message: 'used'}], error: ''});
        expect(saveFailure(new TypeError('Failed to fetch'))).toEqual({changed: false, problems: [], error: 'Failed to fetch'});
        expect(saveFailure('gone')).toEqual({changed: false, problems: [], error: 'gone'});
    });
    it('says a problem in one line, in both languages', () => {
        setLanguage('en');
        expect(problemText({line: 4, message: 'a rule needs "when"'})).toBe('Line 4: a rule needs "when"');
        expect(problemText({line: 0, message: 'the program cannot be active'})).toBe('the program cannot be active');
        expect(problemsText([])).toBe('');
        expect(problemsText([{line: 1, message: 'x'}])).toBe('Line 1: x');
        expect(problemsText([{line: 1, message: 'x'}, {line: 2, message: 'y'}, {line: 3, message: 'z'}])).toBe('Line 1: x (and 2 more)');
        setLanguage('de');
        expect(problemsText([{line: 1, message: 'x'}, {line: 2, message: 'y'}])).toBe('Zeile 1: x (und 1 weitere)');
        setLanguage('en');
    });
    it('says the state of the text', () => {
        expect(sourceState('a', 'a', false, false)).toBe('clean');
        expect(sourceState('a', 'a', false, true)).toBe('saved');
        expect(sourceState('b', 'a', false, true)).toBe('dirty');
        expect(sourceState('b', 'a', true, false)).toBe('stale');
        expect(stateText('clean')).toBe('');
        expect(stateText('dirty')).toBe('not saved');
        expect(stateText('stale')).toBe('changed in the meantime');
        expect(stateText('saved')).toBe('saved');
    });
    it('has CodeMirror\'s words in German and English', () => {
        for (const p of PHRASES) {
            const e = MESSAGES['cm.' + p] as {de?: string; en?: string} | undefined;
            expect(e?.en, p).toBe(p);
            expect(e?.de, p).toBeTruthy();
        }
    });
});

const state = (doc: string) => {
    const s = EditorState.create({doc, extensions: [yaml()]});
    ensureSyntaxTree(s, s.doc.length, 5000);
    return s;
};

describe('the editor\'s own reading of YAML', () => {
    it('finds nothing in the files the addon writes', () => {
        let n = 0;
        for (const seed of ['shot-seed', 'time-seed', 'table-seed']) {
            for (const kind of ['programs', 'variables']) {
                const dir = `${process.cwd()}/e2e/${seed}/${kind}/`;
                let files: string[] = [];
                try {
                    files = readdirSync(dir);
                } catch {
                    /* a seed without this kind */
                }
                for (const f of files) {
                    expect(syntaxProblems(state(readFileSync(dir + f, 'utf8')), 'no YAML'), seed + '/' + f).toEqual([]);
                    n++;
                }
            }
        }
        expect(n).toBeGreaterThan(10);
    });
    it('finds nothing in the guide\'s examples', () => {
        const guide = readFileSync(process.cwd() + '/../docs/en/guide.md', 'utf8');
        const blocks = [...guide.matchAll(/```yaml\n([\s\S]*?)```/g)].map((m) => m[1]!);
        expect(blocks.length).toBeGreaterThan(5);
        for (const b of blocks) expect(syntaxProblems(state(b), 'no YAML'), b).toEqual([]);
    });
    it('names the lines that are no YAML, each once', () => {
        expect(syntaxProblems(state('name: x\nrules: [\n'), 'no YAML').map((p) => p.message)).toContain('no YAML');
        const found = syntaxProblems(state('name: x\n active: true\nrules:\n  - when: {a: [}\n -c\n'), 'no YAML');
        expect(found.map((p) => p.line)).toEqual([2, 4, 5]);
        expect(new Set(found.map((p) => p.line)).size).toBe(found.length);
        expect(found.map((p) => p.line)).toEqual([...found.map((p) => p.line)].sort((a, b) => a - b));
        expect(syntaxProblems(state(''), 'no YAML')).toEqual([]);
    });
    it('marks a problem at its line\'s text', () => {
        const doc = state('name: x\n  note: y\n\nrules: []').doc;
        expect(diagnostics(doc, [{line: 2, message: 'm'}])).toEqual([{from: 10, to: 17, severity: 'error', message: 'm'}]);
        // an empty line, the last line; no line and a line past the end are not marked
        expect(diagnostics(doc, [{line: 3, message: 'e'}, {line: 4, message: 'l'}, {line: 0, message: 'n'}, {line: 9, message: 'p'}])).toEqual([
            {from: 18, to: 18, severity: 'error', message: 'e'},
            {from: 19, to: 28, severity: 'error', message: 'l'},
        ]);
    });
});

describe('the editing surface', () => {
    let h: SourceHandle | undefined;
    const make = (text: string, onchange = vi.fn(), onsave = vi.fn()) => {
        const parent = document.createElement('div');
        document.body.append(parent);
        h = createSourceEditor(parent, {text, label: 'Source of Test', phrases: {Find: 'Suchen'}, onchange, onsave});
        return {parent, onchange, onsave, h};
    };
    afterEach(() => {
        h?.destroy();
        h = undefined;
        document.body.innerHTML = '';
    });

    it('holds the text, tells every change, and is labelled', () => {
        const {parent, onchange, h} = make('name: x\nrules: []\n');
        expect(h.text()).toBe('name: x\nrules: []\n');
        const content = parent.querySelector('.cm-content')!;
        expect(content.getAttribute('aria-label')).toBe('Source of Test');
        expect(content.getAttribute('data-testid')).toBe('source-text');
        expect(h.view.state.phrase('Find')).toBe('Suchen');
        h.view.dispatch({changes: {from: 6, to: 7, insert: 'y'}});
        expect(onchange).toHaveBeenLastCalledWith('name: y\nrules: []\n');
        expect(h.text()).toBe('name: y\nrules: []\n');
    });
    it('replaces the whole text as one step, and not at all when it is the same', () => {
        const {onchange, h} = make('name: x\nrules: []\n');
        h.view.dispatch({selection: {anchor: 18}});
        h.setText('name: x\nrules: []\n');
        expect(onchange).not.toHaveBeenCalled();
        h.setText('a: 1\n');
        expect(onchange).toHaveBeenCalledExactlyOnceWith('a: 1\n');
        // (the cursor stays inside the shorter text)
        expect(h.view.state.selection.main.anchor).toBe(5);
        // "undo" takes back the replacement alone, also right after something typed
        h.view.dispatch({changes: {from: 5, insert: 'b: 2\n'}, userEvent: 'input.type'});
        h.setText('c: 3\n');
        undo(h.view);
        expect(h.text()).toBe('a: 1\nb: 2\n');
    });
    it('marks the problems, and takes the marks away', () => {
        const {onchange, h} = make('name: x\nrules: 1\n');
        h.setProblems([{line: 2, message: 'rules is a list'}, {line: 0, message: 'nowhere'}]);
        expect(diagnosticCount(h.view.state)).toBe(1);
        h.setProblems([]);
        expect(diagnosticCount(h.view.state)).toBe(0);
        expect(onchange).not.toHaveBeenCalled();
        expect(h.syntax('no YAML')).toEqual([]);
        h.setText('rules: [\n');
        ensureSyntaxTree(h.view.state, h.view.state.doc.length, 5000);
        expect(h.syntax('no YAML').length).toBeGreaterThan(0);
    });
    it('goes to a line, and stays inside the text', () => {
        const {h} = make('a: 1\nb: 2\nc: 3');
        h.reveal(2);
        expect(h.view.state.selection.main.anchor).toBe(5);
        h.reveal(99);
        expect(h.view.state.selection.main.anchor).toBe(10);
        h.reveal(0);
        expect(h.view.state.selection.main.anchor).toBe(0);
        h.focus();
    });
    it('saves on Ctrl-S', () => {
        const {parent, onsave} = make('a: 1\n');
        const e = new KeyboardEvent('keydown', {key: 's', code: 'KeyS', ctrlKey: true, bubbles: true, cancelable: true});
        parent.querySelector('.cm-content')!.dispatchEvent(e);
        expect(onsave).toHaveBeenCalledOnce();
        expect(e.defaultPrevented).toBe(true);
    });
});
