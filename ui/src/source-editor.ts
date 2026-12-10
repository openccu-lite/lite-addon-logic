// The source editor's editing surface: CodeMirror 6 with YAML, set up for a program's file - line
// numbers, folding, search, undo, the problems of the text marked at their lines. The page loads
// this module (and CodeMirror with it) only when a program's source is opened. Its colours are
// the kit's variables, so it is light or dark as the page is.
import {defaultKeymap, history, historyKeymap, indentWithTab, isolateHistory} from '@codemirror/commands';
import {yaml} from '@codemirror/lang-yaml';
import {bracketMatching, foldGutter, foldKeymap, HighlightStyle, indentOnInput, indentUnit, syntaxHighlighting, syntaxTree} from '@codemirror/language';
import {lintGutter, lintKeymap, setDiagnostics, type Diagnostic} from '@codemirror/lint';
import {highlightSelectionMatches, search, searchKeymap} from '@codemirror/search';
import {EditorState, type Text} from '@codemirror/state';
import {drawSelection, EditorView, highlightActiveLine, highlightActiveLineGutter, keymap, lineNumbers} from '@codemirror/view';
import {tags} from '@lezer/highlight';

import type {Problem} from './source.js';

/** CodeMirror's own words (search, folding, problems): the page translates each as `cm.<phrase>`. */
export const PHRASES = [
    'Find',
    'Replace',
    'next',
    'previous',
    'all',
    'match case',
    'by word',
    'regexp',
    'replace',
    'replace all',
    'close',
    'current match',
    'replaced $ matches',
    'replaced match on line $',
    'on line',
    'Go to line',
    'Folded lines',
    'Unfolded lines',
    'to',
    'folded code',
    'unfold',
    'Fold line',
    'Unfold line',
    'Diagnostics',
    'No diagnostics',
] as const;

const theme = EditorView.theme({
    '&': {height: '100%', color: 'var(--hmm-fg)', backgroundColor: 'var(--hmm-input-bg)'},
    '&.cm-focused': {outline: 'none'},
    '.cm-scroller': {fontFamily: 'var(--hmm-font-mono, monospace)', lineHeight: '1.45'},
    '.cm-content': {caretColor: 'var(--hmm-fg)'},
    '.cm-cursor, .cm-dropCursor': {borderLeftColor: 'var(--hmm-fg)'},
    '&.cm-focused > .cm-scroller > .cm-selectionLayer .cm-selectionBackground, .cm-selectionBackground': {backgroundColor: 'color-mix(in srgb, var(--hmm-accent) 28%, transparent)'},
    '.cm-selectionMatch': {backgroundColor: 'color-mix(in srgb, var(--hmm-accent) 16%, transparent)'},
    '.cm-searchMatch': {backgroundColor: 'color-mix(in srgb, var(--hmm-warn) 35%, transparent)', outline: '1px solid var(--hmm-warn)'},
    '.cm-searchMatch.cm-searchMatch-selected': {backgroundColor: 'color-mix(in srgb, var(--hmm-warn) 65%, transparent)'},
    '.cm-activeLine': {backgroundColor: 'color-mix(in srgb, var(--hmm-fg) 6%, transparent)'},
    '.cm-gutters': {backgroundColor: 'var(--hmm-bg-sunken)', color: 'var(--hmm-fg-muted)', border: '0', borderRight: '1px solid var(--hmm-border)'},
    '.cm-activeLineGutter': {backgroundColor: 'color-mix(in srgb, var(--hmm-fg) 10%, transparent)', color: 'var(--hmm-fg)'},
    '.cm-foldPlaceholder': {backgroundColor: 'var(--hmm-bg-sunken)', border: '1px solid var(--hmm-border)', color: 'var(--hmm-fg-muted)'},
    '.cm-panels': {backgroundColor: 'var(--hmm-bg-sunken)', color: 'var(--hmm-fg)'},
    '.cm-panels.cm-panels-top': {borderBottom: '1px solid var(--hmm-border)'},
    '.cm-panels.cm-panels-bottom': {borderTop: '1px solid var(--hmm-border)'},
    '.cm-panel.cm-search': {fontFamily: 'var(--hmm-font, inherit)'},
    '.cm-panel.cm-search label': {display: 'inline-flex', alignItems: 'center', gap: '3px'},
    '.cm-textfield': {backgroundColor: 'var(--hmm-input-bg)', color: 'var(--hmm-fg)', border: '1px solid var(--hmm-border-strong)', borderRadius: 'var(--hmm-radius, 4px)'},
    '.cm-button': {backgroundImage: 'none', backgroundColor: 'var(--hmm-control-bg)', color: 'var(--hmm-fg)', border: '1px solid var(--hmm-border-strong)', borderRadius: 'var(--hmm-radius, 4px)'},
    '.cm-tooltip': {backgroundColor: 'var(--hmm-bg)', color: 'var(--hmm-fg)', border: '1px solid var(--hmm-border-strong)', borderRadius: 'var(--hmm-radius, 4px)'},
    '.cm-diagnostic-error': {borderLeft: '4px solid var(--hmm-error)'},
    '.cm-lintRange-error': {backgroundImage: 'none', textDecoration: 'underline wavy var(--hmm-error)', textDecorationSkipInk: 'none'},
    '.cm-lint-marker-error': {content: 'none', width: '0.7em', height: '0.7em', borderRadius: '50%', backgroundColor: 'var(--hmm-error)', margin: '0.35em 0.15em'},
});

const highlight = HighlightStyle.define([
    {tag: tags.definition(tags.propertyName), color: 'var(--hmm-link)'},
    {tag: [tags.string, tags.special(tags.string)], color: 'var(--hmm-ok)'},
    {tag: tags.lineComment, color: 'var(--hmm-fg-muted)', fontStyle: 'italic'},
    {tag: [tags.separator, tags.punctuation, tags.squareBracket, tags.brace, tags.meta], color: 'var(--hmm-fg-muted)'},
    {tag: [tags.labelName, tags.typeName, tags.keyword], color: 'var(--hmm-warn)'},
]);

/** Where the text is no YAML as far as the editor's own reading goes: the lines the parser could not make sense of, each once. */
export function syntaxProblems(state: EditorState, message: string): Problem[] {
    const lines = new Set<number>();
    syntaxTree(state).iterate({
        enter: (node) => {
            if (node.type.isError) lines.add(state.doc.lineAt(Math.min(node.from, state.doc.length)).number);
        },
    });
    return [...lines].sort((a, b) => a - b).map((line) => ({line, message}));
}

/** The problems as the editor marks them: each at its line's text (a problem without a line, or past the end, is not marked). */
export function diagnostics(doc: Text, problems: Problem[]): Diagnostic[] {
    const out: Diagnostic[] = [];
    for (const p of problems) {
        if (p.line < 1 || p.line > doc.lines) continue;
        const line = doc.line(p.line);
        const indent = /^\s*/.exec(line.text)![0].length;
        // (an empty line has nothing to underline: the mark in the gutter says it)
        out.push({from: Math.min(line.from + indent, line.to), to: line.to, severity: 'error', message: p.message});
    }
    return out;
}

export interface SourceOptions {
    text: string;
    /** What the editor is, for a screen reader. */
    label: string;
    /** CodeMirror's words in the page's language. */
    phrases: Record<string, string>;
    onchange: (text: string) => void;
    /** Ctrl-S (Cmd-S). */
    onsave: () => void;
}

export interface SourceHandle {
    view: EditorView;
    text: () => string;
    /** Replaces the whole text - as one step that "undo" takes back. */
    setText: (text: string) => void;
    setProblems: (problems: Problem[]) => void;
    /** Where the text is no YAML (see syntaxProblems). */
    syntax: (message: string) => Problem[];
    /** Puts the cursor at a line and brings it into view. */
    reveal: (line: number) => void;
    focus: () => void;
    destroy: () => void;
}

export function createSourceEditor(parent: HTMLElement, o: SourceOptions): SourceHandle {
    const view = new EditorView({
        parent,
        state: EditorState.create({
            doc: o.text,
            extensions: [
                lineNumbers(),
                highlightActiveLineGutter(),
                foldGutter(),
                lintGutter(),
                history(),
                drawSelection(),
                indentOnInput(),
                bracketMatching(),
                highlightActiveLine(),
                highlightSelectionMatches(),
                search({top: true}),
                EditorState.tabSize.of(2),
                indentUnit.of('  '),
                EditorState.phrases.of(o.phrases),
                EditorView.contentAttributes.of({'aria-label': o.label, 'data-testid': 'source-text', autocapitalize: 'off', autocorrect: 'off', spellcheck: 'false'}),
                keymap.of([
                    {key: 'Mod-s', preventDefault: true, run: () => (o.onsave(), true)},
                    ...defaultKeymap,
                    ...historyKeymap,
                    ...searchKeymap,
                    ...foldKeymap,
                    ...lintKeymap,
                    indentWithTab,
                ]),
                yaml(),
                syntaxHighlighting(highlight),
                theme,
                EditorView.updateListener.of((u) => {
                    if (u.docChanged) o.onchange(u.state.doc.toString());
                }),
            ],
        }),
    });
    const text = () => view.state.doc.toString();
    return {
        view,
        text,
        setText: (next) => {
            if (next === text()) return;
            // (a step of its own: "undo" takes back this and nothing typed just before it)
            view.dispatch({changes: {from: 0, to: view.state.doc.length, insert: next}, selection: {anchor: Math.min(view.state.selection.main.anchor, next.length)}, annotations: isolateHistory.of('full')});
        },
        setProblems: (problems) => view.dispatch(setDiagnostics(view.state, diagnostics(view.state.doc, problems))),
        syntax: (message) => syntaxProblems(view.state, message),
        reveal: (line) => {
            const at = view.state.doc.line(Math.max(1, Math.min(line, view.state.doc.lines)));
            view.dispatch({selection: {anchor: at.from}, effects: EditorView.scrollIntoView(at.from, {y: 'center'})});
            view.focus();
        },
        focus: () => view.focus(),
        destroy: () => view.destroy(),
    };
}
