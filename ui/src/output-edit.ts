// What the output view changes (task 92): a virtual channel's rule, its level, and the device's own
// keys moved from A to C. The rule's preview is the output's truth table before and after, computed
// the way the device does (homematic-device-config's combineLevels); the writes go through the
// links' write path (compose for rules and moves, a level step for a level).
import {combineLevels, combineLevel} from 'homematic-device-config/engine';
import {t} from 'occulite-ui/i18n';

import type {Plan, Step} from './link-edit.js';
import type {Output, OutputChannel} from './links.js';

/** One row of a rule's preview: the channels' levels, the output with the rules now and afterwards. */
export interface PreviewRow {
    inputs: number[];
    before: number;
    after: number;
}

/** A rule's preview: the letters, the rules now and afterwards, and every on/off state of A, B and C. */
export interface Preview {
    letters: string[];
    before: string[];
    after: string[];
    rows: PreviewRow[];
}

/** The virtual channels of an output that take part in its formula (the ones with a letter). */
const lettered = (out: Pick<Output, 'channels'>) => out.channels.filter((c) => c.letter);

/**
 * The output's truth table with one channel's rule changed: every on/off state of the lettered
 * channels (0 and 1 - for a dimmer or blind off and full), the output now and afterwards. Null
 * when a channel's rule is not known.
 */
export function previewRule(out: Pick<Output, 'channels'>, address: string, rule: string): Preview | null {
    const chans = lettered(out);
    if (chans.some((c) => !c.rule)) return null;
    const before = chans.map((c) => c.rule!);
    const after = chans.map((c) => (c.address === address ? rule : c.rule!));
    const rows: PreviewRow[] = [];
    const n = chans.length;
    for (let mask = 0; mask < 1 << n; mask++) {
        const inputs = chans.map((_, i) => (mask >> (n - 1 - i)) & 1);
        const at = (rules: string[]) => combineLevels(rules.map((r, i) => ({rule: r as never, level: inputs[i]!})));
        rows.push({inputs, before: at(before), after: at(after)});
    }
    return {letters: chans.map((c) => c.letter!), before, after, rows};
}

/**
 * Whether a rule on the first channel (A) means A never switches the output on: the device starts
 * from 0, and `0 AND A` is 0 whatever A is. Not for "inactive", which leaves A out on purpose.
 */
export function keepsOff(rule: string): boolean {
    return rule !== 'LOGIC_INACTIVE' && [0, 0.5, 1].every((x) => combineLevel(rule as never, 0, x) === 0);
}

/** The datapoint a channel's level is set by: STATE on a switch, LEVEL otherwise. */
export function levelParam(c: Pick<OutputChannel, 'level'>, family: string): string {
    return c.level?.param || (family === 'switch' ? 'STATE' : 'LEVEL');
}

/** The plan that sets a virtual channel's level (0..1; a switch's on or off). */
export function levelPlan(iface: string, c: Pick<OutputChannel, 'address' | 'level'>, family: string, value: number): Plan {
    const parameter = levelParam(c, family);
    const step: Step = {op: 'level', channel: c.address, parameter, value: parameter === 'STATE' ? value > 0 : value};
    return {interface: iface, steps: [step]};
}

/** A level typed as a percentage, as 0..1; null when it is no number from 0 to 100. */
export function parsePercent(text: string): number | null {
    const v = Number(text.trim().replace(',', '.').replace(/\s*%$/, ''));
    if (text.trim() === '' || !Number.isFinite(v) || v < 0 || v > 100) return null;
    return Math.round(v * 2) / 200;
}

/** A compose change: one of the output view's changes in the write path's terms. */
export interface Change {
    op: 'rule' | 'move';
    channel?: string;
    rule?: string;
    rule_2?: string;
    sender?: string;
    receiver?: string;
    to?: string;
}

/**
 * The device's own keys that act on A, as moves to C (links-plan §3.6): one change per internal
 * link of A. Empty when there is no C or no such link.
 */
export function keyMoves(out: Pick<Output, 'channels'>): Change[] {
    const a = out.channels.find((c) => c.letter === 'A');
    const c = out.channels.find((x) => x.letter === 'C');
    if (!a || !c) return [];
    return a.feeders.filter((f) => f.kind === 'internal' && f.sender && !c.feeders.some((g) => g.sender === f.sender)).map((f) => ({op: 'move', sender: f.sender, receiver: a.address, to: c.address}));
}

/** The words of a channel's two values: a blind's height and slats, else the first and the second. */
export function pairLabels(family: string): [string, string] {
    return family === 'blind' ? [t('Height'), t('Slats')] : [t('Level'), t('Level 2')];
}
