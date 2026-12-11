// The AI assistant on the page: what the addon answers about its settings and conversations,
// the form of a provider, the conversation as the events build it up, the words for tokens,
// cost and errors, a small Markdown for the answers, and the browser's copy of the
// conversations. The assistant itself runs in the addon; this file only shows it.
import {t} from 'occulite-ui/i18n';

import {newLinkItem} from './link-edit.js';
import {endName, letterText, levelText, linkItem, outputItem, ruleWord, type LinkEnd} from './links.js';

export interface ProviderView {
    id: string;
    label: string;
    kind: string;
    base_url: string;
    model: string;
    effort: string;
    has_key: boolean;
    plain?: boolean;
}

export interface AssistantConfig {
    providers: ProviderView[];
    default: string;
    runtime_values: boolean;
    daily_limit: number;
    instructions: string;
    notes: boolean;
    ready: boolean;
    kinds: string[];
    efforts: string[];
    default_models: Record<string, string>;
    default_bases: Record<string, string>;
    prices_date: string;
}

export const NO_CONFIG: AssistantConfig = {
    providers: [],
    default: '',
    runtime_values: true,
    daily_limit: 0,
    instructions: '',
    notes: true,
    ready: false,
    kinds: ['anthropic', 'openrouter', 'openai-compatible'],
    efforts: ['low', 'medium', 'high', 'xhigh', 'max'],
    default_models: {},
    default_bases: {},
    prices_date: '',
};

/** A provider as the form holds it; key '' with has_key keeps the stored one. */
export interface ProviderForm {
    id: string;
    label: string;
    kind: string;
    base_url: string;
    model: string;
    effort: string;
    key: string;
    has_key: boolean;
    /** The key is to be removed (the form's "remove the key"). */
    drop_key: boolean;
}

export interface ProviderInput {
    id: string;
    label: string;
    kind: string;
    base_url: string;
    model: string;
    effort: string;
    /** Absent: keep the stored key; '': remove it. */
    key?: string;
}

export interface Model {
    id: string;
    name?: string;
    context?: number;
    price_in?: number;
    price_out?: number;
}

export interface Usage {
    input: number;
    output: number;
    cache_read: number;
    cache_write: number;
    cost?: number;
}

export interface UsageEvent {
    step: Usage;
    total: Usage;
    cost?: number;
    approx?: boolean;
    context: number;
    budget: number;
    today: number;
    limit?: number;
}

export interface TestResult {
    ok: boolean;
    code?: string;
    message?: string;
    model: string;
    ms: number;
    usage: Usage;
    text?: string;
}

export interface ToolEvent {
    id: string;
    name: string;
    desc?: string;
    done: boolean;
    failed?: boolean;
    ms?: number;
}

/** What in a proposal needs a second look: an outbound action it adds, or a secret it uses. */
export interface Flag {
    kind: 'webhook' | 'command' | 'wake' | 'secret';
    target: string;
}

/** One change of a link proposal, in the user's words (internal/links Line). */
export interface LinkLine {
    op: 'create' | 'change' | 'delete' | 'move' | 'rule' | 'week';
    sender?: LinkEnd;
    receiver?: LinkEnd;
    to?: LinkEnd;
    channel?: LinkEnd;
    /** What the link does afterwards, and before. */
    summary?: string;
    before?: string;
    rule?: string;
    rule_text?: string;
    was?: string;
    was_text?: string;
    values?: Record<string, unknown>;
    profile?: number;
}

/** What the person must know before applying a link proposal. */
export interface LinkWarning {
    code: 'keys-moved' | 'rule-later' | string;
    device?: string;
    channel?: string;
}

/** An output's truth table after a proposal: every state of the channels fed, and the output. */
export interface TruthTable {
    output: string;
    output_name?: string;
    family: string;
    letters: string[];
    rules: string[];
    varied: boolean[];
    rows: {inputs: number[]; output: number}[];
}

/** A link proposal's part: the plan on one interface, in words. */
export interface LinkProposal {
    interface: string;
    revision: string;
    composed: {lines: LinkLine[]; warnings?: LinkWarning[]; tables?: TruthTable[]};
    /** The assistant's sentence on what may surprise. */
    side_effect?: string;
    status?: string;
}

/**
 * A proposal of the assistant: the whole file of a program or variable, new or changed - or
 * direct links (kind links), with a program for the same task in the same card.
 */
export interface Proposal {
    id: string;
    kind: 'program' | 'variable' | 'links';
    /** The key it changes; '' for a new one, whose key is new_key. */
    key?: string;
    new_key?: string;
    name: string;
    summary: string;
    base?: string;
    base_rev?: string;
    text: string;
    dry_run?: string;
    /** A new program: whether it is active once applied. */
    active?: boolean;
    flags?: Flag[];
    /** The program as the editor takes it. */
    item?: unknown;
    state: 'proposed' | 'applied' | 'discarded' | 'undone';
    auto?: boolean;
    error?: string;
    links?: LinkProposal;
}

export interface AssistantEvent {
    seq: number;
    type: 'user' | 'text' | 'state' | 'tool' | 'usage' | 'error' | 'proposal' | 'note';
    time: string;
    text?: string;
    state?: string;
    tool?: ToolEvent;
    usage?: UsageEvent;
    code?: string;
    proposal?: Proposal;
    note?: NoteEvent;
}

/** A memory note the assistant keeps across conversations (Settings lists them). */
export interface Note {
    id: string;
    text: string;
    created: string;
    by: 'assistant' | 'person';
    /** written after the assistant had read the person's data in that conversation */
    after_data?: boolean;
}

/** A note the assistant wrote or forgot: a line in the conversation, with Undo. */
export interface NoteEvent {
    action: 'remembered' | 'forgot';
    note: Note;
}

export interface ConversationView {
    id: string;
    title: string;
    provider: {id: string; label: string; kind: string; model: string};
    created: string;
    last: string;
    running: boolean;
    auto_apply: boolean;
    full: boolean;
    seq: number;
    usage: UsageEvent;
}

/** What the page tells the assistant with a message: where the user is. */
export interface MessageContext {
    program?: string;
    run?: number;
    draft?: string;
    /** The program editor's unsaved draft, as the page holds it. */
    draft_program?: unknown;
    problem?: string;
    lang?: string;
}

export function formOf(p: ProviderView): ProviderForm {
    return {id: p.id, label: p.label, kind: p.kind, base_url: p.base_url, model: p.model, effort: p.effort, key: '', has_key: p.has_key, drop_key: false};
}

export function newForm(kind = 'anthropic'): ProviderForm {
    return {id: '', label: '', kind, base_url: '', model: '', effort: '', key: '', has_key: false, drop_key: false};
}

/** The form as the addon takes it: a typed key replaces, "remove" removes, nothing keeps. */
export function inputOf(f: ProviderForm): ProviderInput {
    const out: ProviderInput = {id: f.id, label: f.label.trim(), kind: f.kind, base_url: f.base_url.trim(), model: f.model.trim(), effort: f.effort};
    if (f.key.trim() !== '') out.key = f.key.trim();
    else if (f.drop_key) out.key = '';
    return out;
}

/** The kinds of provider in words. */
export function kindLabel(kind: string): string {
    switch (kind) {
        case 'anthropic':
            return 'Anthropic';
        case 'openrouter':
            return 'OpenRouter';
        default:
            return t('OpenAI-compatible (Ollama, LM Studio, vLLM …)');
    }
}

/** A provider in one line: its label, or its kind and model. */
export function providerName(p: {label: string; kind: string; model: string}, defaults: Record<string, string> = {}): string {
    const model = p.model || defaults[p.kind] || '';
    if (p.label) return p.label;
    return model ? `${kindLabel(p.kind)} · ${model}` : kindLabel(p.kind);
}

/** The words for an effort level. */
export function effortLabel(effort: string): string {
    switch (effort) {
        case 'low':
            return t('low');
        case 'medium':
            return t('medium');
        case 'high':
            return t('high');
        case 'xhigh':
            return t('very high');
        case 'max':
            return t('maximum');
        default:
            return t('the provider\'s default');
    }
}

/** What an error of the assistant or its provider means, in the page's language. */
export function errorText(code: string | undefined, message = ''): string {
    switch (code) {
        case 'auth':
            return t('The provider does not accept the key.');
        case 'rate':
            return t('The provider is busy or the account\'s limit is reached: try again in a moment.');
        case 'model':
            return t('The provider does not know this model.');
        case 'network':
            return t('The provider cannot be reached: is the system online, is the address right?');
        case 'timeout':
            return t('The provider did not answer in time.');
        case 'no-tools':
            return t('This model cannot use tools, and the assistant needs them: choose another model.');
        case 'refusal':
            return t('The model declined to answer this.');
        case 'max-tokens':
            return t('The answer was cut off at its length limit.');
        case 'limit':
            return t('The daily limit of tokens is reached; it starts again tomorrow, or raise it in the settings.');
        case 'full':
            return t('This conversation is full: start a new one.');
        case 'budget':
            return t('This conversation is full: start a new one.');
        case 'stopped':
            return t('Stopped.');
        case 'clock':
            return t('The system\'s clock seems wrong, so the provider\'s certificate cannot be checked.');
        case 'redirect':
            return t('The provider\'s address sends the request elsewhere: enter the address it ends at.');
        case 'config':
            return message || t('The provider\'s settings are not complete.');
        case 'not-ready':
            return t('No provider is set up for the assistant yet.');
        case 'busy':
            return t('The assistant is still answering.');
        default:
            return message || t('Something went wrong: {code}', {code: code ?? '?'});
    }
}

/** A tool's step in words, for the line under the question. */
export function toolText(tool: ToolEvent): string {
    const words = TOOL_WORDS[tool.name];
    const name = words ? t(words) : tool.name;
    return tool.desc ? `${name}: ${tool.desc}` : name;
}

const TOOL_WORDS: Record<string, string> = {
    list_programs: 'Lists the programs',
    get_programs: 'Reads programs',
    list_variables: 'Lists the system variables',
    get_variables: 'Reads system variables',
    search: 'Searches',
    get_problems: 'Reads the problems',
    get_runs: 'Reads the runs',
    get_schedule: 'Reads the schedule',
    find_devices: 'Looks for devices',
    get_channel: 'Reads a channel',
    dry_run: 'Tries a program out',
    get_versions: 'Reads the versions',
    read_handbook: 'Reads the guide',
    get_device_history: 'Reads the recorded values',
    list_links: 'Lists the direct links',
    get_link: 'Reads a direct link',
    link_candidates: 'Looks for link profiles',
    get_output_logic: "Reads an output's virtual channels",
    propose_program: 'Proposes a program',
    propose_variable: 'Proposes a system variable',
    propose_links: 'Proposes direct links',
    remember: 'Keeps a note',
    forget: 'Forgets a note',
};

/** One item of the conversation as it is shown. */
export type Item =
    | {kind: 'user'; seq: number; text: string; time: string}
    | {kind: 'answer'; seq: number; text: string}
    | {kind: 'tool'; seq: number; tool: ToolEvent}
    | {kind: 'error'; seq: number; code: string; text: string}
    | {kind: 'proposal'; seq: number; proposal: Proposal}
    | {kind: 'note'; seq: number; event: NoteEvent; undone?: boolean};

export interface Shown {
    items: Item[];
    /** '' (idle), 'thinking', 'calling' */
    state: string;
    usage: UsageEvent | null;
    seq: number;
}

export const EMPTY: Shown = {items: [], state: '', usage: null, seq: 0};

/**
 * Adds events to what is shown: text joins the answer it belongs to, a tool's later event
 * replaces its earlier line, a state says what the assistant does now. Events already seen are
 * left out, so the same event twice (a stream and a poll) changes nothing.
 */
export function apply(shown: Shown, events: AssistantEvent[]): Shown {
    const items = [...shown.items];
    let {state, usage, seq} = shown;
    for (const e of events) {
        if (e.seq <= seq) continue;
        seq = e.seq;
        const last = items[items.length - 1];
        switch (e.type) {
            case 'user':
                items.push({kind: 'user', seq: e.seq, text: e.text ?? '', time: e.time});
                state = 'thinking';
                break;
            case 'text':
                if (last?.kind === 'answer') items[items.length - 1] = {...last, text: last.text + (e.text ?? '')};
                else items.push({kind: 'answer', seq: e.seq, text: e.text ?? ''});
                state = 'thinking';
                break;
            case 'tool': {
                const tool = e.tool!;
                const at = items.findIndex((i) => i.kind === 'tool' && i.tool.id === tool.id);
                if (at >= 0) items[at] = {kind: 'tool', seq: items[at]!.seq, tool};
                else items.push({kind: 'tool', seq: e.seq, tool});
                break;
            }
            case 'usage':
                usage = e.usage ?? usage;
                break;
            case 'proposal':
                put(items, e.proposal!, e.seq);
                break;
            case 'note':
                if (e.note) items.push({kind: 'note', seq: e.seq, event: e.note});
                break;
            case 'error':
                items.push({kind: 'error', seq: e.seq, code: e.code ?? '', text: errorText(e.code, e.text)});
                break;
            case 'state':
                if (e.state === 'idle' || e.state === 'done' || e.state === 'stopped') {
                    state = '';
                    if (e.state === 'stopped' && last?.kind !== 'error') items.push({kind: 'error', seq: e.seq, code: 'stopped', text: errorText('stopped')});
                } else {
                    state = e.state ?? '';
                }
                break;
        }
    }
    return {items, state, usage, seq};
}

/** A proposal's later state replaces its card where it stands. */
function put(items: Item[], proposal: Proposal, seq: number) {
    const at = items.findIndex((i) => i.kind === 'proposal' && i.proposal.id === proposal.id);
    if (at >= 0) items[at] = {kind: 'proposal', seq: items[at]!.seq, proposal};
    else items.push({kind: 'proposal', seq, proposal});
}

/** A note line whose Undo was used: it says so, and Undo is gone. */
export function noteUndone(shown: Shown, seq: number): Shown {
    return {...shown, items: shown.items.map((i) => (i.kind === 'note' && i.seq === seq ? {...i, undone: true} : i))};
}

/** The line of a note the assistant wrote or forgot. */
export function noteLine(e: NoteEvent): string {
    return e.action === 'remembered' ? t('Noted: {text}', {text: e.note.text}) : t('Forgot: {text}', {text: e.note.text});
}

/** What a note line's Undo does: forget a written note, put a forgotten one back. */
export function noteUndo(e: NoteEvent): {method: 'DELETE' | 'POST'; path: string; body?: unknown} {
    return e.action === 'remembered' ? {method: 'DELETE', path: `api/v1/assistant/notes/${e.note.id}`} : {method: 'POST', path: 'api/v1/assistant/notes', body: {note: e.note}};
}

/** What an apply, discard or undo answered, shown at once (the events bring it again). */
export function replaceProposal(shown: Shown, proposal: Proposal): Shown {
    const items = [...shown.items];
    put(items, proposal, shown.seq + 0.5);
    return {...shown, items};
}

/** A proposal's heading: what it is about. */
export function proposalTitle(p: Proposal): string {
    if (p.kind === 'links') return p.text ? t('Direct links and the program “{name}”', {name: p.name}) : t('Direct links');
    if (p.kind === 'variable') return p.key ? t('Change of the variable “{name}”', {name: p.name}) : t('New variable “{name}”', {name: p.name});
    return p.key ? t('Change of the program “{name}”', {name: p.name}) : t('New program “{name}”', {name: p.name});
}

/** A proposal's state, in words. */
export function proposalState(p: Proposal): string {
    switch (p.state) {
        case 'applied':
            return p.auto ? t('Applied without asking') : t('Applied');
        case 'discarded':
            return t('Discarded');
        case 'undone':
            return t('Undone: as it was before');
        default:
            return t('Proposed - not applied yet');
    }
}

/** What in a proposal needs a second look, in words. */
export function flagText(f: Flag): string {
    switch (f.kind) {
        case 'webhook':
            return t('Calls a web address it did not call before: {target}', {target: f.target});
        case 'command':
            return t('Runs a command it did not run before: {target}', {target: f.target});
        case 'wake':
            return t('Wakes a device it did not wake before: {target}', {target: f.target});
        default:
            return t('Uses the secret {target}', {target: f.target});
    }
}

const end = (e: LinkEnd | undefined) => {
    if (!e) return '';
    const letter = letterText(e);
    return letter ? `${endName(e)} (${letter})` : endName(e);
};

/** One change of a link proposal in words. */
export function linkLineText(l: LinkLine): string {
    switch (l.op) {
        case 'create':
            return t('New link {sender} → {receiver}: {what}', {sender: end(l.sender), receiver: end(l.receiver), what: l.summary ?? ''});
        case 'change':
            return t('Changed link {sender} → {receiver}: {before} → {what}', {sender: end(l.sender), receiver: end(l.receiver), before: l.before ?? '', what: l.summary ?? ''});
        case 'delete':
            return t('Deleted link {sender} → {receiver} ({before})', {sender: end(l.sender), receiver: end(l.receiver), before: l.before ?? ''});
        case 'move':
            return t('{sender} moves from {receiver} to {to} ({what})', {sender: end(l.sender), receiver: end(l.receiver), to: end(l.to), what: l.summary ?? ''});
        case 'rule':
            return t('Rule of {channel}: {was} → {rule}', {channel: end(l.channel), was: l.was_text || ruleWord(l.was), rule: l.rule_text || ruleWord(l.rule)});
        case 'week':
            return t('Week program {channel}: {values}', {
                channel: end(l.channel),
                values: Object.entries(l.values ?? {})
                    .sort(([a], [b]) => a.localeCompare(b))
                    .map(([k, v]) => `${k} = ${String(v)}`)
                    .join(', '),
            });
        default:
            return l.op;
    }
}

/** A link proposal's warning in words. */
export function linkWarningText(w: LinkWarning): string {
    switch (w.code) {
        case 'keys-moved':
            return t('The keys of {device} act through channel {channel} afterwards: what they switch then follows its rule.', {device: w.device ?? '', channel: w.channel ?? ''});
        case 'rule-later':
            return t('A changed rule of {channel} takes effect at the next change of a level, not at once.', {channel: w.channel ?? ''});
        default:
            return w.code;
    }
}

/** A truth table's output or input value in words. */
export const truthValue = (v: number, family: string) => levelText(v, family);

/**
 * Where "open in the link editor" goes for a link proposal: one new link opens the editor on
 * it with its profile (applied: the link's page); a changed link its page; a rule or week step its output; '' for a
 * proposal with several links (the list shows them).
 */
export function linkOpenItem(p: Proposal): string {
    const lines = p.links?.composed.lines ?? [];
    const iface = p.links?.interface ?? '';
    const first = lines[0];
    if (!first) return '';
    if (lines.length === 1 && first.op === 'create' && first.sender && first.receiver)
        // once applied the link is there: its page
        return p.state === 'applied' ? linkItem({interface: iface, sender: first.sender, receiver: first.receiver}) : newLinkItem({iface, sender: first.sender.address, receivers: [first.receiver.address], profile: first.profile});
    if (lines.length === 1 && first.op === 'change' && first.sender && first.receiver) return linkItem({interface: iface, sender: first.sender, receiver: first.receiver});
    // (a week program's channel belongs to no one output: it goes with the others)
    const out = lines.filter((l) => l.op !== 'week').map((l) => l.channel?.output ?? l.receiver?.output ?? l.to?.output ?? '');
    if (out[0] && out.every((o) => o === out[0])) return outputItem(iface, out[0]);
    return '';
}

/** A number of tokens, short: 950, 12.3k, 1.2M. */
export function tokens(n: number, language: string): string {
    const f = (v: number, d: number) => v.toLocaleString(language === 'de' ? 'de-DE' : 'en-GB', {maximumFractionDigits: d});
    if (n < 1000) return f(n, 0);
    if (n < 1_000_000) return `${f(n / 1000, n < 10_000 ? 1 : 0)}k`;
    return `${f(n / 1_000_000, 1)}M`;
}

/** A cost in US dollars; "≈" when it was computed from the price list, not reported. */
export function cost(dollars: number | undefined, approx: boolean | undefined, language: string): string {
    if (dollars === undefined) return '';
    const digits = dollars < 0.1 ? 3 : 2;
    const s = dollars.toLocaleString(language === 'de' ? 'de-DE' : 'en-GB', {minimumFractionDigits: digits, maximumFractionDigits: digits});
    return `${approx ? '≈ ' : ''}$${s}`;
}

/** The line under the conversation: tokens of this conversation, its cost, today's tokens. */
export function usageLine(u: UsageEvent | null, language: string): string {
    if (!u) return '';
    const total = u.total.input + u.total.output + u.total.cache_read + u.total.cache_write;
    const parts = [t('{n} tokens', {n: tokens(total, language)})];
    const c = cost(u.cost, u.approx, language);
    if (c) parts.push(c);
    if (u.limit) parts.push(t('today {n} of {limit}', {n: tokens(u.today, language), limit: tokens(u.limit, language)}));
    else parts.push(t('today {n}', {n: tokens(u.today, language)}));
    return parts.join(' · ');
}

/** How full the conversation is, 0 to 1. */
export function fullness(u: UsageEvent | null): number {
    if (!u || !u.budget) return 0;
    return Math.min(1, u.context / u.budget);
}

// ---- a small Markdown, for the answers: escaped first, so nothing the model writes is HTML ----

function escape(s: string): string {
    return s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;').replace(/'/g, '&#39;');
}

function inline(s: string): string {
    // code spans first: nothing inside them is formatted
    const parts = s.split(/(`[^`\n]+`)/);
    return parts
        .map((p, i) => {
            if (i % 2 === 1) return `<code>${escape(p.slice(1, -1))}</code>`;
            let h = escape(p);
            h = h.replace(/\*\*([^*\n]+)\*\*/g, '<strong>$1</strong>');
            h = h.replace(/(^|[^*\w])\*([^*\n]+)\*(?!\w)/g, '$1<em>$2</em>');
            // links only to the page's own guide or to https: never javascript: or data:
            h = h.replace(/\[([^\]\n]+)\]\((https:\/\/[^\s)]+|docs\/(?:de|en)\/#[a-z0-9-]+)\)/g, (_m, text: string, url: string) => `<a href="${url}" target="_blank" rel="noopener noreferrer">${text}</a>`);
            return h;
        })
        .join('');
}

/** The answer's Markdown as HTML: paragraphs, headings, lists, code blocks, emphasis, links. */
export function markdown(src: string): string {
    const lines = src.replace(/\r\n?/g, '\n').split('\n');
    const out: string[] = [];
    let para: string[] = [];
    let list: {tag: 'ul' | 'ol'; items: string[]} | null = null;
    const flushPara = () => {
        if (para.length) out.push(`<p>${para.map(inline).join('<br>')}</p>`);
        para = [];
    };
    const flushList = () => {
        if (list) out.push(`<${list.tag}>${list.items.map((i) => `<li>${inline(i)}</li>`).join('')}</${list.tag}>`);
        list = null;
    };
    for (let i = 0; i < lines.length; i++) {
        const line = lines[i]!;
        const fence = /^```\s*([\w-]*)\s*$/.exec(line);
        if (fence) {
            flushPara();
            flushList();
            const code: string[] = [];
            for (i++; i < lines.length && !/^```\s*$/.test(lines[i]!); i++) code.push(lines[i]!);
            const name = fence[1] ?? '';
            const lang = name ? ` data-lang="${escape(name)}"` : '';
            out.push(`<pre${lang}><code>${escape(code.join('\n'))}</code></pre>`);
            continue;
        }
        const heading = /^(#{1,4})\s+(.*)$/.exec(line);
        const bullet = /^\s*[-*]\s+(.*)$/.exec(line);
        const numbered = /^\s*\d+[.)]\s+(.*)$/.exec(line);
        if (heading) {
            flushPara();
            flushList();
            const level = Math.min(6, heading[1]!.length + 2);
            out.push(`<h${level}>${inline(heading[2]!)}</h${level}>`);
        } else if (bullet || numbered) {
            flushPara();
            const tag = bullet ? 'ul' : 'ol';
            if (list && list.tag !== tag) flushList();
            list ??= {tag, items: []};
            list.items.push((bullet ?? numbered)![1]!);
        } else if (line.trim() === '') {
            flushPara();
            flushList();
        } else if (list && /^\s{2,}\S/.test(line)) {
            list.items[list.items.length - 1] += ' ' + line.trim();
        } else {
            flushList();
            para.push(line);
        }
    }
    flushPara();
    flushList();
    return out.join('');
}

// ---- the browser's copy: the conversations stay readable after a restart of the addon ----

export const COPY_KEY = 'logic.assistant';
export const MAX_COPIES = 10;
export const MAX_COPY_BYTES = 400_000;

export interface Copy {
    id: string;
    title: string;
    provider: string;
    last: string;
    shown: Shown;
}

export function loadCopies(storage: Pick<Storage, 'getItem'> = localStorage): Copy[] {
    try {
        const raw = storage.getItem(COPY_KEY);
        const list = raw ? (JSON.parse(raw) as Copy[]) : [];
        return Array.isArray(list) ? list.filter((c) => c && typeof c.id === 'string' && c.shown && Array.isArray(c.shown.items)) : [];
    } catch {
        return [];
    }
}

/**
 * Keeps a conversation in the browser, newest first: at most MAX_COPIES conversations and
 * MAX_COPY_BYTES of text - the oldest go first, and a single conversation larger than that keeps
 * its newest items only.
 */
export function storeCopy(copy: Copy, storage: Pick<Storage, 'getItem' | 'setItem'> = localStorage): Copy[] {
    let list = [copy, ...loadCopies(storage).filter((c) => c.id !== copy.id)].slice(0, MAX_COPIES);
    let text = JSON.stringify(list);
    while (text.length > MAX_COPY_BYTES && list.length > 1) {
        list = list.slice(0, -1);
        text = JSON.stringify(list);
    }
    while (text.length > MAX_COPY_BYTES && list[0]!.shown.items.length > 1) {
        const head = list[0]!;
        list[0] = {...head, shown: {...head.shown, items: head.shown.items.slice(1)}};
        text = JSON.stringify(list);
    }
    try {
        storage.setItem(COPY_KEY, text);
    } catch {
        // a full storage: the copy is a convenience, the conversation goes on without it
    }
    return list;
}

export function dropCopy(id: string, storage: Pick<Storage, 'getItem' | 'setItem' | 'removeItem'> = localStorage): Copy[] {
    const list = loadCopies(storage).filter((c) => c.id !== id);
    if (list.length) storage.setItem(COPY_KEY, JSON.stringify(list));
    else storage.removeItem(COPY_KEY);
    return list;
}
