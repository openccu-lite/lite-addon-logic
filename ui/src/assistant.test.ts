import {addMessages, i18n} from 'occulite-ui/i18n';
import {beforeAll, beforeEach, describe, expect, it} from 'vitest';

import {
    COPY_KEY,
    EMPTY,
    MAX_COPIES,
    MAX_COPY_BYTES,
    apply,
    cost,
    dropCopy,
    effortLabel,
    errorText,
    flagText,
    linkLineText,
    linkOpenItem,
    linkWarningText,
    formOf,
    fullness,
    inputOf,
    kindLabel,
    loadCopies,
    markdown,
    newForm,
    noteLine,
    noteUndo,
    noteUndone,
    proposalState,
    proposalTitle,
    providerName,
    replaceProposal,
    storeCopy,
    tokens,
    truthValue,
    toolText,
    usageLine,
    type AssistantEvent,
    type NoteEvent,
    type Copy,
    type Proposal,
    type UsageEvent,
} from './assistant.js';
import {MESSAGES} from './messages.js';

const ev = (seq: number, more: Partial<AssistantEvent>): AssistantEvent => ({seq, type: 'text', time: '2026-12-10T12:00:00Z', ...more});
const usage = (more: Partial<UsageEvent> = {}): UsageEvent => ({
    step: {input: 10, output: 5, cache_read: 0, cache_write: 0},
    total: {input: 1200, output: 300, cache_read: 8000, cache_write: 500},
    context: 50_000,
    budget: 150_000,
    today: 25_000,
    ...more,
});

class Memory {
    data = new Map<string, string>();
    full = false;
    getItem(k: string) {
        return this.data.get(k) ?? null;
    }
    setItem(k: string, v: string) {
        if (this.full) throw new Error('quota');
        this.data.set(k, v);
    }
    removeItem(k: string) {
        this.data.delete(k);
    }
}

describe('the assistant on the page', () => {
    beforeAll(() => addMessages(MESSAGES));
    beforeEach(() => {
        i18n.language = 'en';
    });

    it('turns a provider into a form and back: a typed key replaces, "remove" removes, nothing keeps', () => {
        const view = {id: 'p1', label: ' Mine ', kind: 'anthropic', base_url: '', model: 'claude-opus-5-5', effort: 'high', has_key: true};
        const f = formOf(view);
        expect(f).toMatchObject({id: 'p1', key: '', has_key: true, drop_key: false});
        expect(inputOf(f)).toEqual({id: 'p1', label: 'Mine', kind: 'anthropic', base_url: '', model: 'claude-opus-5-5', effort: 'high'});
        expect(inputOf({...f, key: ' sk-new '}).key).toBe('sk-new');
        expect(inputOf({...f, drop_key: true}).key).toBe('');
        expect(newForm()).toMatchObject({id: '', kind: 'anthropic', has_key: false});
        expect(newForm('openrouter').kind).toBe('openrouter');
    });

    it('names providers, kinds and efforts', () => {
        expect(kindLabel('anthropic')).toBe('Anthropic');
        expect(kindLabel('openrouter')).toBe('OpenRouter');
        expect(kindLabel('openai-compatible')).toContain('OpenAI-compatible');
        expect(providerName({label: 'Home', kind: 'anthropic', model: ''})).toBe('Home');
        expect(providerName({label: '', kind: 'anthropic', model: ''}, {anthropic: 'claude-opus-5-5'})).toBe('Anthropic · claude-opus-5-5');
        expect(providerName({label: '', kind: 'openrouter', model: 'x/y'})).toBe('OpenRouter · x/y');
        expect(providerName({label: '', kind: 'openai-compatible', model: ''})).toContain('OpenAI');
        expect(['low', 'medium', 'high', 'xhigh', 'max', ''].map(effortLabel)).toEqual(['low', 'medium', 'high', 'very high', 'maximum', "the provider's default"]);
        i18n.language = 'de';
        expect(effortLabel('xhigh')).toBe('sehr hoch');
    });

    it('says what an error means', () => {
        for (const code of ['auth', 'rate', 'model', 'network', 'timeout', 'no-tools', 'refusal', 'max-tokens', 'limit', 'full', 'budget', 'stopped', 'clock', 'redirect', 'not-ready', 'busy']) {
            expect(errorText(code)).not.toMatch(/^Something/);
        }
        expect(errorText('config', 'the address is missing')).toBe('the address is missing');
        expect(errorText('config')).toContain('not complete');
        expect(errorText('weird', 'raw message')).toBe('raw message');
        expect(errorText(undefined)).toBe('Something went wrong: ?');
        i18n.language = 'de';
        expect(errorText('auth')).toBe('Der Anbieter nimmt den Schlüssel nicht an.');
    });

    it('words a tool step', () => {
        expect(toolText({id: 'a', name: 'get_programs', desc: 'markise', done: false})).toBe('Reads programs: markise');
        expect(toolText({id: 'a', name: 'list_programs', done: true})).toBe('Lists the programs');
        expect(toolText({id: 'a', name: 'unknown_tool', done: true})).toBe('unknown_tool');
        i18n.language = 'de';
        expect(toolText({id: 'a', name: 'dry_run', done: true})).toBe('Probiert ein Programm aus');
        // a proposal's line says it in words too
        expect(toolText({id: 'a', name: 'propose_program', desc: 'Markise bei Wind', done: true})).toBe('Schlägt ein Programm vor: Markise bei Wind');
    });

    it('builds the conversation from its events, once each', () => {
        let s = apply(EMPTY, [
            ev(1, {type: 'user', text: 'Why?'}),
            ev(2, {type: 'state', state: 'thinking'}),
            ev(3, {type: 'tool', tool: {id: 't1', name: 'get_runs', done: false}}),
            ev(4, {type: 'state', state: 'calling', text: 'get_runs'}),
            ev(5, {type: 'tool', tool: {id: 't1', name: 'get_runs', done: true, ms: 3}}),
            ev(6, {type: 'text', text: 'Because '}),
            ev(7, {type: 'text', text: 'it rained.'}),
            ev(8, {type: 'usage', usage: usage()}),
        ]);
        expect(s.items.map((i) => i.kind)).toEqual(['user', 'tool', 'answer']);
        expect(s.items[1]).toMatchObject({kind: 'tool', seq: 3, tool: {done: true, ms: 3}});
        expect(s.items[2]).toMatchObject({kind: 'answer', text: 'Because it rained.'});
        expect(s.state).toBe('thinking');
        expect(s.usage?.today).toBe(25_000);
        expect(s.seq).toBe(8);
        // the same events again (a stream and a poll both brought them) change nothing
        expect(apply(s, [ev(7, {type: 'text', text: 'it rained.'})])).toEqual(s);
        s = apply(s, [ev(9, {type: 'state', state: 'done'}), ev(10, {type: 'state', state: 'idle'})]);
        expect(s.state).toBe('');
        // an error is a line of its own, in words; a stop says so once
        s = apply(s, [ev(11, {type: 'user', text: 'again'}), ev(12, {type: 'error', code: 'rate', text: '429'}), ev(13, {type: 'state', state: 'idle'})]);
        expect(s.items.at(-1)).toMatchObject({kind: 'error', code: 'rate'});
        s = apply(s, [ev(14, {type: 'user', text: 'more'}), ev(15, {type: 'state', state: 'stopped'})]);
        expect(s.items.at(-1)).toMatchObject({kind: 'error', code: 'stopped', text: 'Stopped.'});
        s = apply(s, [ev(16, {type: 'error', code: 'stopped'}), ev(17, {type: 'state', state: 'stopped'})]);
        expect(s.items.filter((i) => i.kind === 'error' && i.code === 'stopped')).toHaveLength(2);
        // an event without text or state is not lost either
        s = apply(s, [ev(18, {type: 'user'}), ev(19, {type: 'text'}), ev(20, {type: 'state'}), ev(21, {type: 'usage'}), ev(22, {type: 'error'})]);
        expect(s.items.at(-2)).toMatchObject({kind: 'answer', text: ''});
        expect(s.usage?.today).toBe(25_000);
        // a note event without its note shows nothing
        expect(apply(s, [ev(23, {type: 'note'})]).items).toHaveLength(s.items.length);
    });

    it('shows a proposal as a card that its later states replace in place', () => {
        const p: Proposal = {id: 'p1', kind: 'program', name: 'Neu', summary: 'new', text: 'name: Neu\n', state: 'proposed', new_key: 'neu', active: false};
        let s = apply(EMPTY, [ev(1, {type: 'user', text: 'make one'}), ev(2, {type: 'proposal', proposal: p}), ev(3, {type: 'text', text: 'Here.'})]);
        expect(s.items.map((i) => i.kind)).toEqual(['user', 'proposal', 'answer']);
        s = apply(s, [ev(4, {type: 'proposal', proposal: {...p, state: 'applied'}})]);
        expect(s.items[1]).toMatchObject({kind: 'proposal', seq: 2, proposal: {state: 'applied'}});
        // what an action answered is shown at once, the event later changes nothing more
        const r = replaceProposal(s, {...p, state: 'undone'});
        expect(r.items[1]).toMatchObject({proposal: {state: 'undone'}});
        expect(r.items).toHaveLength(3);
        expect(replaceProposal(EMPTY, p).items).toHaveLength(1);
        // the words
        expect(proposalTitle(p)).toBe('New program “Neu”');
        expect(proposalTitle({...p, key: 'neu'})).toBe('Change of the program “Neu”');
        expect(proposalTitle({...p, kind: 'variable'})).toBe('New variable “Neu”');
        expect(proposalTitle({...p, kind: 'variable', key: 'neu'})).toBe('Change of the variable “Neu”');
        expect(['proposed', 'applied', 'discarded', 'undone'].map((state) => proposalState({...p, state: state as Proposal['state']}))).toEqual([
            'Proposed - not applied yet',
            'Applied',
            'Discarded',
            'Undone: as it was before',
        ]);
        expect(proposalState({...p, state: 'applied', auto: true})).toBe('Applied without asking');
        expect((['webhook', 'command', 'wake', 'secret'] as const).map((kind) => flagText({kind, target: 'x'}))).toEqual([
            'Calls a web address it did not call before: x',
            'Runs a command it did not run before: x',
            'Wakes a device it did not wake before: x',
            'Uses the secret x',
        ]);
    });

    it('writes tokens, cost and the usage line', () => {
        expect(tokens(950, 'en')).toBe('950');
        expect(tokens(1234, 'en')).toBe('1.2k');
        expect(tokens(12_345, 'en')).toBe('12k');
        expect(tokens(1_234_567, 'en')).toBe('1.2M');
        expect(tokens(1234, 'de')).toBe('1,2k');
        expect(cost(undefined, false, 'en')).toBe('');
        expect(cost(0.0123, false, 'en')).toBe('$0.012');
        expect(cost(1.5, true, 'en')).toBe('≈ $1.50');
        expect(cost(1.5, false, 'de')).toBe('$1,50');
        expect(usageLine(null, 'en')).toBe('');
        expect(usageLine(usage(), 'en')).toBe('10k tokens · today 25k');
        expect(usageLine(usage({cost: 0.42, approx: true, limit: 200_000}), 'en')).toBe('10k tokens · ≈ $0.42 · today 25k of 200k');
        i18n.language = 'de';
        expect(usageLine(usage(), 'de')).toBe('10k Tokens · heute 25k');
    });

    it('measures how full the conversation is', () => {
        expect(fullness(null)).toBe(0);
        expect(fullness(usage({budget: 0}))).toBe(0);
        expect(fullness(usage())).toBeCloseTo(1 / 3);
        expect(fullness(usage({context: 999_999}))).toBe(1);
    });

    it('renders the answer\'s Markdown without letting HTML through', () => {
        expect(markdown('Hello <b>x</b> & "y"')).toBe('<p>Hello &lt;b&gt;x&lt;/b&gt; &amp; &quot;y&quot;</p>');
        expect(markdown('**bold** and *em* and `co<de>`')).toBe('<p><strong>bold</strong> and <em>em</em> and <code>co&lt;de&gt;</code></p>');
        expect(markdown('a\nb\n\nc')).toBe('<p>a<br>b</p><p>c</p>');
        expect(markdown('# Title\n## Sub')).toBe('<h3>Title</h3><h4>Sub</h4>');
        expect(markdown('- one\n- two\n  more\n\n1. first\n2) second')).toBe('<ul><li>one</li><li>two more</li></ul><ol><li>first</li><li>second</li></ol>');
        expect(markdown('- a\n1. b')).toBe('<ul><li>a</li></ul><ol><li>b</li></ol>');
        expect(markdown('text\n- item\nafter')).toBe('<p>text</p><ul><li>item</li></ul><p>after</p>');
        expect(markdown('```yaml\nname: <x>\n```\nend')).toBe('<pre data-lang="yaml"><code>name: &lt;x&gt;</code></pre><p>end</p>');
        expect(markdown('```\nopen')).toBe('<pre><code>open</code></pre>');
        expect(markdown('[guide](docs/en/#triggers) [web](https://example.org/a) [bad](javascript:alert(1))')).toBe(
            '<p><a href="docs/en/#triggers" target="_blank" rel="noopener noreferrer">guide</a> <a href="https://example.org/a" target="_blank" rel="noopener noreferrer">web</a> [bad](javascript:alert(1))</p>',
        );
        expect(markdown('a\r\nb')).toBe('<p>a<br>b</p>');
        expect(markdown("it's")).toBe('<p>it&#39;s</p>');
    });

    it('keeps copies in the browser within their limits', () => {
        const store = new Memory();
        const copy = (id: string, n = 1, size = 10): Copy => ({
            id,
            title: id,
            provider: 'Anthropic',
            last: '2026-12-10T12:00:00Z',
            shown: {items: Array.from({length: n}, (_, i) => ({kind: 'user' as const, seq: i + 1, text: 'x'.repeat(size), time: ''})), state: '', usage: null, seq: n},
        });
        expect(loadCopies(store)).toEqual([]);
        storeCopy(copy('a'), store);
        storeCopy(copy('b'), store);
        storeCopy(copy('a', 2), store);
        expect(loadCopies(store).map((c) => c.id)).toEqual(['a', 'b']);
        expect(loadCopies(store)[0]!.shown.items).toHaveLength(2);
        for (let i = 0; i < MAX_COPIES + 3; i++) storeCopy(copy(`c${i}`), store);
        expect(loadCopies(store)).toHaveLength(MAX_COPIES);
        // too large: the oldest go, and one alone keeps its newest items
        storeCopy(copy('big', 3, MAX_COPY_BYTES / 2), store);
        const list = loadCopies(store);
        expect(list.map((c) => c.id)).toEqual(['big']);
        expect(list[0]!.shown.items.map((i) => i.seq)).toEqual([3]);
        expect(store.getItem(COPY_KEY)!.length).toBeLessThanOrEqual(MAX_COPY_BYTES);
        // a full storage is no error
        store.full = true;
        expect(storeCopy(copy('d'), store)[0]!.id).toBe('d');
        store.full = false;
        // dropped, and the last one takes the key with it
        expect(dropCopy('nope', store).map((c) => c.id)).toEqual(['big']);
        storeCopy(copy('e'), store);
        expect(dropCopy('big', store).map((c) => c.id)).toEqual(['e']);
        expect(dropCopy('e', store)).toEqual([]);
        expect(store.getItem(COPY_KEY)).toBeNull();
        // what is not a list of copies is no copy
        store.setItem(COPY_KEY, '{nope');
        expect(loadCopies(store)).toEqual([]);
        store.setItem(COPY_KEY, '{"a":1}');
        expect(loadCopies(store)).toEqual([]);
        store.setItem(COPY_KEY, '[{"id":"x"},null,{"id":"y","shown":{"items":[]}}]');
        expect(loadCopies(store).map((c) => c.id)).toEqual(['y']);
        // the browser's own storage is the default
        localStorage.removeItem(COPY_KEY);
        storeCopy(copy('z'));
        expect(loadCopies().map((c) => c.id)).toEqual(['z']);
        expect(dropCopy('z')).toEqual([]);
    });
});

describe('the notes in the conversation', () => {
    const note = {id: 'n3', text: 'Der Flur heißt Diele.', created: '2026-12-10T12:00:00Z', by: 'assistant' as const};
    it('are a line each, with what Undo does, and a line whose Undo was used says so', () => {
        i18n.language = 'en';
        const kept: NoteEvent = {action: 'remembered', note};
        const gone: NoteEvent = {action: 'forgot', note};
        const shown = apply(EMPTY, [
            {seq: 1, type: 'note', time: '', note: kept},
            {seq: 2, type: 'note', time: '', note: gone},
        ] as AssistantEvent[]);
        expect(shown.items.map((i) => i.kind)).toEqual(['note', 'note']);
        expect(noteLine(kept)).toBe('Noted: Der Flur heißt Diele.');
        expect(noteLine(gone)).toBe('Forgot: Der Flur heißt Diele.');
        expect(noteUndo(kept)).toEqual({method: 'DELETE', path: 'api/v1/assistant/notes/n3'});
        expect(noteUndo(gone)).toEqual({method: 'POST', path: 'api/v1/assistant/notes', body: {note}});
        const after = noteUndone(shown, 2);
        expect(after.items.map((i) => (i.kind === 'note' ? !!i.undone : null))).toEqual([false, true]);
        i18n.language = 'de';
        expect(noteLine(kept)).toBe('Gemerkt: Der Flur heißt Diele.');
    });
});

describe('a link proposal on the page', () => {
    beforeAll(() => addMessages(MESSAGES));
    beforeEach(() => {
        i18n.language = 'en';
    });
    const key = {address: 'K:1', device: 'K', device_name: 'Taster', type: 'KEY_TRANSCEIVER'};
    const c = {address: 'D:4', device: 'D', device_name: 'Licht', type: 'SWITCH_VIRTUAL_RECEIVER', letter: 'C', output: 'D:1', family: 'switch'};
    const b = {...c, address: 'D:3', letter: 'B', role: 'cap'};
    const base: Proposal = {id: 'p1', kind: 'links', name: 'x', summary: 'x', text: '', state: 'proposed', links: {interface: 'HmIP-RF', revision: 'r', composed: {lines: []}}};
    const withLines = (lines: NonNullable<Proposal['links']>['composed']['lines'], more: Partial<Proposal> = {}): Proposal => ({...base, ...more, links: {...base.links!, composed: {lines}}});

    it('names it, with the program of a hybrid', () => {
        expect(proposalTitle(base)).toBe('Direct links');
        expect(proposalTitle({...base, text: 'name: Nacht', name: 'Nacht'})).toBe('Direct links and the program “Nacht”');
    });

    it('says every change in words, with the letter of a virtual channel', () => {
        expect(linkLineText({op: 'create', sender: key, receiver: c, summary: 'on'})).toBe('New link Taster:1 → Licht:4 (C): on');
        expect(linkLineText({op: 'change', sender: key, receiver: b, before: 'on', summary: 'off'})).toMatch(/^Changed link Taster:1 → Licht:3 \(B · Cap\): on → off$/);
        expect(linkLineText({op: 'delete', sender: key, receiver: {...key, address: 'K:2', name: 'Lampe'}, before: 'on'})).toBe('Deleted link Taster:1 → Lampe (on)');
        expect(linkLineText({op: 'move', sender: key, receiver: {...c, letter: 'A', address: 'D:2'}, to: c, summary: 'toggle'})).toBe('Taster:1 moves from Licht:2 (A) to Licht:4 (C) (toggle)');
        expect(linkLineText({op: 'rule', channel: b, was: 'LOGIC_OR', rule: 'LOGIC_AND'})).toBe('Rule of Licht:3 (B · Cap): OR → AND');
        expect(linkLineText({op: 'rule', channel: b, was: 'LOGIC_OR', rule: 'LOGIC_AND', was_text: 'ODER', rule_text: 'UND'})).toBe('Rule of Licht:3 (B · Cap): ODER → UND');
        expect(linkLineText({op: 'week', channel: {...key, address: 'D:33', name: 'Woche'}, values: {'02_WP_LEVEL': 1, '01_WP_FIXED_HOUR': 7}})).toBe('Week program Woche: 01_WP_FIXED_HOUR = 7, 02_WP_LEVEL = 1');
        expect(linkLineText({op: 'week'} as never)).toBe('Week program : ');
        expect(linkLineText({op: 'other'} as never)).toBe('other');
        expect(linkLineText({op: 'create'} as never)).toBe('New link  → : ');
        expect(linkLineText({op: 'change'} as never)).toBe('Changed link  → :  → ');
        expect(linkLineText({op: 'delete'} as never)).toBe('Deleted link  →  ()');
        expect(linkLineText({op: 'move'} as never)).toBe(' moves from  to  ()');
    });

    it('says the warnings, and the values of a truth table', () => {
        expect(linkWarningText({code: 'keys-moved', device: 'Licht', channel: 'C'})).toBe('The keys of Licht act through channel C afterwards: what they switch then follows its rule.');
        expect(linkWarningText({code: 'rule-later', channel: 'B'})).toBe('A changed rule of B takes effect at the next change of a level, not at once.');
        expect(linkWarningText({code: 'keys-moved'})).toContain('The keys of  act');
        expect(linkWarningText({code: 'rule-later'})).toContain('rule of  takes');
        expect(linkWarningText({code: 'else'})).toBe('else');
        expect([truthValue(1, 'switch'), truthValue(0, 'switch'), truthValue(0.5, 'dimmer')]).toEqual(['on', 'off', '50 %']);
        i18n.language = 'de';
        expect(linkWarningText({code: 'rule-later', channel: 'B'})).toBe('Eine geänderte Regel von B wirkt erst ab der nächsten Pegeländerung, nicht sofort.');
    });

    it('opens one new link in the editor, a changed one, an output, else nothing', () => {
        expect(linkOpenItem(withLines([{op: 'create', sender: key, receiver: c, profile: 3}]))).toBe('new?sender=HmIP-RF%2FK%3A1&receiver=HmIP-RF%2FD%3A4&profile=3');
        expect(linkOpenItem(withLines([{op: 'create', sender: key, receiver: c, profile: 3}], {state: 'applied'}))).toBe('HmIP-RF/K:1/D:4');
        expect(linkOpenItem(withLines([{op: 'change', sender: key, receiver: c}]))).toBe('HmIP-RF/K:1/D:4');
        expect(linkOpenItem(withLines([{op: 'rule', channel: b}, {op: 'create', sender: key, receiver: c}]))).toBe('outputs/HmIP-RF/D:1');
        expect(linkOpenItem(withLines([{op: 'move', sender: key, receiver: c, to: b}]))).toBe('outputs/HmIP-RF/D:1');
        expect(linkOpenItem(withLines([{op: 'delete', sender: key, receiver: {...key, address: 'K:2'}}]))).toBe('');
        expect(linkOpenItem(withLines([{op: 'week', channel: {...key, address: 'D:33'}}]))).toBe('');
        expect(linkOpenItem(withLines([{op: 'rule', channel: b}, {op: 'week', channel: {...key, address: 'D:33'}}]))).toBe('outputs/HmIP-RF/D:1');
        expect(linkOpenItem(withLines([]))).toBe('');
        expect(linkOpenItem({...base, links: undefined})).toBe('');
        expect(linkOpenItem(withLines([{op: 'create', sender: key, receiver: c}, {op: 'create', sender: key, receiver: {...c, output: 'E:1'}}]))).toBe('');
    });
});
