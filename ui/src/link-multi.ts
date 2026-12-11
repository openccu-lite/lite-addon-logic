// Several senders with several receivers in one go (task 97), as homematic-manager makes them:
// every sender with every receiver, one pair after the other - each pair its own plan, so its own
// check, its own result and its own rollback (a pair that fails leaves the others as they are);
// the daemon paces the writes on a radio interface. Only channels of one LINK description identity
// can be chosen together on each side (homematic-manager's multi-apply rule). A whole set made
// can be removed again, and that removal undone.
import {t} from 'occulite-ui/i18n';

import {createPlan, resultLines, type Edit, type Plan, type PlanResult, type Snapshot} from './link-edit.js';

/** A channel offered on either side, as far as this file needs it. */
export interface Choice {
    interface: string;
    address: string;
    /** The LINK paramset description identity: interface, device type, firmware, channel type. */
    identity?: string;
}

/** May c join the chosen ones? Yes when nothing is chosen, when it is chosen, or when it shares their identity. */
export function fitsChosen(chosen: Choice[], c: Choice): boolean {
    const first = chosen[0];
    if (!first || chosen.some((x) => x.interface === c.interface && x.address === c.address)) return true;
    return c.interface === first.interface && !!c.identity && c.identity === first.identity;
}

/** The channels every list has (by address, in the first list's order): the receivers that fit each sender. */
export function common<T extends {address: string}>(lists: T[][]): T[] {
    const [first, ...rest] = lists;
    if (!first) return [];
    return first.filter((c) => rest.every((l) => l.some((x) => x.address === c.address)));
}

export interface Pair {
    sender: string;
    receiver: string;
    name: string;
    description: string;
}

/** Every sender with every receiver, in that order (homematic-manager's and 2.x's). */
export function pairsOf<S, R>(senders: S[], receivers: R[]): [S, R][] {
    return senders.flatMap((s) => receivers.map((r): [S, R] => [s, r]));
}

/** What became of one pair: the plan's result, or why the daemon took no plan at all. */
export interface PairResult {
    sender: string;
    receiver: string;
    result?: PlanResult;
    error?: string;
}

export const pairKey = (p: {sender: string; receiver: string}) => `${p.sender}>${p.receiver}`;

/**
 * Applies one plan per pair, one after the other: each with the link list's revision the one
 * before answered (the first with the draft's), so a pair is refused only for a change made by
 * somebody else meanwhile. A failure is that pair's: its plan is undone by the daemon, the next
 * pair goes on.
 */
export async function applyPairs(
    apply: (plan: Plan) => Promise<PlanResult>,
    iface: string,
    revision: string,
    pairs: Pair[],
    edit: Edit,
    onpair?: (done: PairResult[]) => void,
): Promise<PairResult[]> {
    const out: PairResult[] = [];
    let rev = revision;
    for (const p of pairs) {
        try {
            const result = await apply(createPlan(iface, rev, p.sender, [{address: p.receiver, name: p.name, description: p.description}], edit));
            if (result.revision) rev = result.revision;
            out.push({sender: p.sender, receiver: p.receiver, result});
        } catch (e) {
            out.push({sender: p.sender, receiver: p.receiver, error: e instanceof Error ? e.message : String(e)});
        }
        onpair?.([...out]);
    }
    return out;
}

export type PairStatus = 'done' | 'pending' | 'failed';

/** One pair's state. */
export const pairStatus = (p: PairResult): PairStatus => (p.result ? p.result.status : 'failed');

/** One pair's line in words. */
export function pairText(p: PairResult): string {
    if (!p.result) return t('failed: {error}', {error: p.error ?? ''});
    const line = resultLines(p.result)[0];
    return line ? line.text : p.result.status === 'failed' ? t('failed: {error}', {error: ''}) : t('set up');
}

/** The whole set in one sentence: how many pairs are set up, wait, failed. */
export function pairsSummary(list: PairResult[]): {status: PairStatus; text: string} {
    const n = (s: PairStatus) => list.filter((p) => pairStatus(p) === s).length;
    const failed = n('failed');
    const pending = n('pending');
    const status: PairStatus = failed ? 'failed' : pending ? 'pending' : 'done';
    return {status, text: t('{done} of {n} links set up, {pending} wait for a device, {failed} failed', {done: list.length - failed - pending, n: list.length, pending, failed})};
}

/** The pairs that are there now (set up or waiting): what "remove these links" removes. */
export const madePairs = (list: PairResult[]) => list.filter((p) => pairStatus(p) !== 'failed');

/** Removes links one after the other; answers what each was (for the undo) and what could not be removed. */
export async function removePairs(remove: (p: {sender: string; receiver: string}) => Promise<Snapshot>, pairs: {sender: string; receiver: string}[]): Promise<{removed: Snapshot[]; errors: string[]}> {
    const removed: Snapshot[] = [];
    const errors: string[] = [];
    for (const p of pairs) {
        try {
            removed.push(await remove(p));
        } catch (e) {
            errors.push(`${p.sender} → ${p.receiver}: ${e instanceof Error ? e.message : String(e)}`);
        }
    }
    return {removed, errors};
}

/**
 * Makes removed links again, one after the other. The first plan carries the revision the last
 * removal answered (the list as it is after all of them), each next one the revision the one
 * before answered. Answers which pairs are there again, so they can be removed once more.
 */
export async function undoRemoved(apply: (plan: Plan) => Promise<PlanResult>, removed: Snapshot[]): Promise<{done: number; remade: {sender: string; receiver: string}[]; errors: string[]}> {
    const errors: string[] = [];
    const remade: {sender: string; receiver: string}[] = [];
    let done = 0;
    let rev = removed[removed.length - 1]?.undo.revision ?? '';
    for (const s of removed) {
        try {
            const res = await apply({...s.undo, revision: rev});
            if (res.revision) rev = res.revision;
            if (res.status === 'failed') errors.push(`${s.sender} → ${s.receiver}: ${res.steps.find((x) => x.status === 'failed')?.error ?? ''}`);
            else {
                done++;
                remade.push({sender: s.sender, receiver: s.receiver});
            }
        } catch (e) {
            errors.push(`${s.sender} → ${s.receiver}: ${e instanceof Error ? e.message : String(e)}`);
        }
    }
    return {done, remade, errors};
}
