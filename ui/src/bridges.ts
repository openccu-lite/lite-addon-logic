// The bridges across interfaces: a key of one interface dims or moves an actuator of another,
// through two virtual keys of the actuator's interface that Logic links to it and presses for
// the key (ccu-addon-longpressdim's function). The shapes of api/v1/bridges and the page's
// helpers around them.

import {t} from 'occulite-ui/i18n';

export type Mode = 'two-key' | 'one-key';
export type SenderRole = 'up' | 'down' | 'both';
export type State = 'active' | 'pending' | 'changed' | 'missing-link' | 'error' | 'unknown';

export interface Sender {
    interface: string;
    address: string;
    role: SenderRole;
}

export interface SenderView extends Sender {
    name?: string;
    device?: string;
    rooms?: string[];
}

export interface Options {
    on_level?: number;
    step?: number;
    travel?: number;
    min_level?: number;
    max_level?: number;
}

export interface Bridge {
    id: string;
    target: {interface: string; address: string; type?: string; family?: string};
    mode: Mode;
    up: string;
    down: string;
    senders: Sender[];
    options: Options;
    step_interval_ms?: number;
    adopted?: boolean;
    inactive?: boolean;
    imported?: {from: string; binding: string; at: string};
    created?: string;
    updated?: string;
}

export interface BridgeView extends Bridge {
    target_name?: string;
    target_device?: string;
    target_rooms?: string[];
    kind: 'dimmer' | 'blind';
    up_name?: string;
    down_name?: string;
    sender_views: SenderView[];
    status: {state: State; detail?: string; checked_at?: string};
    activity: {last_hold?: string; last_direction?: string; steps: number; dropped: number; holding: boolean; level: number; errors: number};
}

export interface BridgeList {
    bridges: BridgeView[];
    health: {stream: boolean; stream_detail?: string};
    can_change?: boolean;
}

export interface Channel {
    interface: string;
    address: string;
    type: string;
    device: string;
    family?: string;
    kind?: 'dimmer' | 'blind';
    name?: string;
    rooms?: string[];
}

export interface PlanStep {
    kind: 'addLink' | 'putParamset' | 'removeLink' | 'setMeta';
    interface: string;
    key: string;
    receiver?: string;
    role?: string;
    params?: Record<string, unknown>;
    name?: string;
    note?: string;
    unchanged?: boolean;
}

export interface Plan {
    binding: Bridge;
    steps: PlanStep[];
    warnings?: string[];
}

export interface ApplyResult {
    plan: Plan;
    steps: {step: PlanStep; state: 'done' | 'pending' | 'failed' | 'skipped'; detail?: string}[];
    pending?: boolean;
    failed?: string;
}

export interface ImportResult {
    binding: string;
    id?: string;
    state: 'taken' | 'known' | 'skipped';
    detail?: string;
}

/** A channel's name for the page: its name, else its address. */
export const channelName = (c: {name?: string; address: string}) => c.name || c.address;

/** The words of a bridge's state (short: they stand in a pill; stateTitle says more). */
export function stateText(b: Pick<BridgeView, 'inactive' | 'status'>): string {
    if (b.inactive) return t('inactive');
    switch (b.status.state) {
        case 'active':
            return t('active');
        case 'pending':
            return t('waits for the device');
        case 'changed':
            return t('changed elsewhere');
        case 'missing-link':
            return t('a link is missing');
        case 'error':
            return t('error');
        default:
            return t('not checked yet');
    }
}

/** What the pill's tooltip says: why a bridge is inactive, or the check's detail. */
export function stateTitle(b: Pick<BridgeView, 'inactive' | 'status'>): string {
    if (b.inactive) return t('Taken over from ccu-addon-longpressdim: it relays nothing until longpressdim is removed and the bridge is activated.');
    return b.status.detail ?? '';
}

/** The pill's colour of a bridge's state. */
export function stateClass(b: Pick<BridgeView, 'inactive' | 'status'>): string {
    if (b.inactive) return '';
    switch (b.status.state) {
        case 'active':
            return 'ok';
        case 'pending':
        case 'unknown':
            return 'warn';
        default:
            return 'bad';
    }
}

/** What a sender's role does, in words. */
export function roleText(role: SenderRole, mode: Mode): string {
    if (mode === 'one-key' || role === 'both') return t('on/off and dims up and down in turns');
    return role === 'up' ? t('on and brighter (up)') : t('off and darker (down)');
}

/** The mode in words. */
export const modeText = (mode: Mode) => (mode === 'one-key' ? t('one key') : t('two keys'));

/** The senders a new or changed bridge may take: key channels on another interface than its target. */
export function senderChoices(all: Channel[], target: {interface: string} | null, taken: Sender[]): Channel[] {
    if (!target) return [];
    return all.filter((c) => c.interface !== target.interface && !taken.some((s) => s.interface === c.interface && s.address === c.address));
}

/** The draft the editor posts: a new bridge (no id, no keys - the daemon finds free ones). */
export function draft(target: Channel, mode: Mode, senders: Sender[], step: number): Bridge {
    const roles = senders.map((s) => ({...s, role: mode === 'one-key' ? ('both' as const) : s.role === 'both' ? ('up' as const) : s.role}));
    return {id: '', target: {interface: target.interface, address: target.address}, mode, up: '', down: '', senders: roles, options: step && step !== 5 ? {step: step / 100} : {}};
}

/** A plan step in words. */
export function stepText(s: PlanStep): string {
    switch (s.kind) {
        case 'addLink':
            return t('link {key} to {receiver}', {key: s.key, receiver: s.receiver ?? ''});
        case 'putParamset':
            return Object.keys(s.params ?? {}).length ? t('write {n} values of the link {key}', {n: Object.keys(s.params ?? {}).length, key: s.key}) : t('the link {key} is as it should be', {key: s.key});
        case 'removeLink':
            return t('remove the link {key} → {receiver}', {key: s.key, receiver: s.receiver ?? ''});
        default:
            return s.unchanged ? t('{key} is marked already', {key: s.key}) : s.name ? t('mark {key} and name it "{name}"', {key: s.key, name: s.name}) : t('mark {key}', {key: s.key});
    }
}

/** longpressdim's own API, read with the user's session (same origin): its bindings, and whether it still runs. */
export const LONGPRESSDIM = '/addons/longpressdim/api/v1/';
