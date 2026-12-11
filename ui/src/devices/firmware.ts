// The device firmware page (decision D-8): every device's firmware state in plain words, which
// devices can be updated now, and the batch the daemon runs for the selected ones. The files come
// from the system's "Updates" page; this page starts the update of a device whose interface has
// the file, and says where a newer version still has to be fetched or delivered.

import type {Device, State, T} from './model.js';

/** A background transfer as the system reports it (occulited's `transfer`). */
export interface Transfer {
    state: 'running' | 'paused' | 'interrupted' | 'done' | string;
    percent: number;
    unit?: string;
    reason?: string;
    eta_seconds?: number | null;
}

/** What the system knows of a device's firmware beyond its description. */
export interface Info {
    latest?: string;
    not_listed?: boolean;
    not_updatable?: boolean;
}

/** One device of the batch. */
export interface Item {
    id: string;
    state: 'queued' | 'waiting' | 'running' | 'pending' | 'done' | 'started' | 'failed' | 'skipped';
    reason?: string;
    error?: string;
}

/** GET api/v1/firmware. */
export interface Status {
    fetch: boolean;
    last_run?: string;
    devices: Record<string, Info>;
    system_error?: string;
    batch: Item[];
    busy?: boolean;
    busy_interface?: string;
}

/** A device as the firmware page needs it: the model's device with its transfer. */
export type FwDevice = Device & {transfer?: Transfer};

/** The firmware states of a device, in plain words. */
export type FwState =
    | 'unknown'
    | 'not-updatable'
    | 'current'
    | 'available'
    | 'transfer-waits'
    | 'transferring'
    | 'paused'
    | 'interrupted'
    | 'ready'
    | 'pending'
    | 'installing'
    | 'fetch'
    | 'automatic'
    | 'unsupported';

/** The access points that update themselves, and those whose firmware below 2.1 cannot (the WebUI's firmware page). */
const LIVE_AUTO = ['HmIP-HAP2', 'HmIP-HAP2-A'];
const LIVE_OLD = ['HmIPW-DRAP', 'HmIP-HAP', 'HmIP-HAP-A', 'HmIP-HAP-B1', 'HmIP-HAP JS1'];
const BEFORE_21 = /^([01]\.\d+\.\d+|2\.0\.\d+)/;

/** Compares two dotted versions number by number; a version given only as major.minor is compared on those. */
export function newer(a: string, b: string): boolean {
    const pa = a.split('.'),
        pb = b.split('.');
    for (let i = 0; i < Math.min(pa.length, pb.length); i++) {
        const x = parseInt(pa[i]!, 10) || 0,
            y = parseInt(pb[i]!, 10) || 0;
        if (x !== y) return x > y;
    }
    return false;
}

/** Whether an AVAILABLE_FIRMWARE is an offer: `0.0.0` and "" are none. */
const offered = (v?: string): v is string => !!v && v !== '0.0.0';

/** The devices the page lists: every device of the normal list but the groups (they have no firmware). */
export const firmwareDevices = (devices: FwDevice[]): FwDevice[] => devices.filter((d) => !d.foreign && !d.group);

/** A device's firmware state. */
export function fwState(d: FwDevice, info?: Info): FwState {
    if (d.stale) return 'unknown';
    if (info?.not_updatable) return 'not-updatable';
    // the update states are hmipserver's: its background transfer and install (rfd has none)
    switch (d.interface === 'HmIP-RF' ? d.update_state : undefined) {
        case 'READY_FOR_UPDATE':
            return 'ready';
        case 'LIVE_NEW_FIRMWARE_AVAILABLE':
            if (LIVE_AUTO.includes(d.type)) return 'automatic';
            if (LIVE_OLD.includes(d.type) && BEFORE_21.test(d.firmware)) return 'unsupported';
            return 'ready';
        case 'DO_UPDATE_PENDING':
            return 'pending';
        case 'LIVE_DELIVER_FIRMWARE_IMAGE':
        case 'PERFORMING_UPDATE':
            return 'installing';
        case 'LIVE_UP_TO_DATE':
        case 'UP_TO_DATE':
            break;
        case 'NEW_FIRMWARE_AVAILABLE':
        case 'DELIVER_FIRMWARE_IMAGE':
            if (d.transfer?.state === 'paused') return 'paused';
            if (d.transfer?.state === 'interrupted') return 'interrupted';
            if (d.transfer && d.transfer.percent >= 0) return 'transferring';
            return d.update_state === 'DELIVER_FIRMWARE_IMAGE' ? 'transferring' : 'transfer-waits';
    }
    if (offered(d.available_firmware) && newer(d.available_firmware, d.firmware)) return 'available';
    if (info?.latest && newer(info.latest, d.firmware)) return 'fetch';
    return 'current';
}

/** Whether a device's update can be started now (the daemon's firmware.Ready). */
export const startable = (d: FwDevice, info?: Info): boolean => {
    const s = fwState(d, info);
    return s === 'ready' || s === 'available';
};

/** Whether a device has something going on or waiting: the "Update available" chip. */
export const hasUpdate = (d: FwDevice, info?: Info): boolean =>
    !['current', 'unknown', 'not-updatable'].includes(fwState(d, info));

/** Whether a device's update runs now (the "Running" chip). */
export const isRunning = (d: FwDevice, info?: Info, item?: Item): boolean =>
    ['transferring', 'paused', 'interrupted', 'pending', 'installing'].includes(fwState(d, info)) ||
    item?.state === 'running' ||
    item?.state === 'waiting' ||
    item?.state === 'queued';

/** The pill's words and tone: the batch's state while the device is in it, else the device's. */
export function pill(d: FwDevice, info: Info | undefined, item: Item | undefined, t: T): State {
    switch (item?.state) {
        case 'queued':
            return {key: t('In the queue'), tone: 'info'};
        case 'waiting':
            return {key: t('Waits for the radio'), tone: 'warn'};
        case 'running':
            return {key: t('Being updated'), tone: 'info'};
        case 'failed':
            if (fwState(d, info) !== 'current') return {key: t('Update failed'), tone: 'error'};
    }
    switch (fwState(d, info)) {
        case 'unknown':
            return {key: t('Unknown'), tone: 'muted'};
        case 'not-updatable':
            return {key: t('Not updatable over the air'), tone: 'muted'};
        case 'available':
            return {key: t('Update available'), tone: 'info'};
        case 'transfer-waits':
            return {key: t('Waits for the transfer'), tone: 'muted'};
        case 'transferring':
            return d.transfer && d.transfer.percent >= 0
                ? {key: t('Being transferred · {p} %', {p: d.transfer.percent}), tone: 'info'}
                : {key: t('Being transferred'), tone: 'info'};
        case 'paused':
            return {key: t('Transfer paused'), tone: 'warn'};
        case 'interrupted':
            return {key: t('Transfer interrupted'), tone: 'warn'};
        case 'ready':
            return {key: t('Ready to install'), tone: 'info'};
        case 'pending':
            return {key: t('Waits for the device'), tone: 'warn'};
        case 'installing':
            return {key: t('Being installed'), tone: 'info'};
        case 'fetch':
            return {key: t('Newer at eQ-3'), tone: 'muted'};
        case 'automatic':
            return {key: t('Updates itself'), tone: 'info'};
        case 'unsupported':
            return {key: t('Update available'), tone: 'warn'};
    }
    return {key: t('Up to date'), tone: 'ok'};
}

/** The version the page shows under "Available": the interface's offer, else eQ-3's newer one, else none. */
export function availableOf(d: FwDevice, info?: Info): string {
    if (offered(d.available_firmware) && d.available_firmware !== d.firmware) return d.available_firmware;
    if (info?.latest && newer(info.latest, d.firmware)) return info.latest;
    return '';
}

/** The time left as words: minutes under two hours, else hours. */
export function eta(seconds: number, t: T): string {
    const m = Math.max(1, Math.round(seconds / 60));
    return m < 120 ? t('about {n} min left', {n: m}) : t('about {n} h left', {n: Math.round(m / 60)});
}

/** The line under a device's name: what the user has to do, or why the batch passed it. */
export function hint(d: FwDevice, info: Info | undefined, item: Item | undefined, t: T): string {
    if (item?.state === 'failed')
        return item.error
            ? t('The system answered: {error}', {error: item.error})
            : t('The device refused the update.');
    if (item?.state === 'skipped' && item.reason === 'transferring')
        return t('The file is still being transferred to the device; it can be installed once it is ready.');
    switch (fwState(d, info)) {
        case 'pending':
            return t('The device installs when it wakes up; a battery device sooner when you press its system button.');
        case 'transferring':
            return d.transfer?.eta_seconds
                ? eta(d.transfer.eta_seconds, t)
                : t(
                      'The system transfers the file in the background; for a battery device this can take 8 to 42 hours.',
                  );
        case 'transfer-waits':
            return t('The system transfers the file in the background, one device after the other.');
        case 'paused':
            return t('The radio has been busy; the system continues by itself.');
        case 'interrupted':
            return d.transfer?.reason === 'unreachable'
                ? t('The device could not be reached; the system continues by itself.')
                : t('The system continues by itself.');
        case 'available':
            return d.interface === 'BidCos-RF'
                ? t('A battery device starts the update when you press its configuration button.')
                : '';
        case 'fetch':
            return t('Deliver it on the system page "Updates".');
        case 'automatic':
            return t('The update is carried out automatically in the background.');
        case 'unsupported':
            return t('The currently installed device firmware does not support this function.');
    }
    return '';
}

/** The batch's devices by id. */
export const itemsById = (batch: Item[]): Map<string, Item> => new Map(batch.map((i) => [i.id, i]));

/** Whether the batch still has devices to start or one it runs. */
export const batchRuns = (batch: Item[]): boolean =>
    batch.some((i) => i.state === 'queued' || i.state === 'waiting' || i.state === 'running');

/** The chips of the page. */
export const FW_FILTERS = ['update', 'running', 'all'] as const;
export type FwFilter = (typeof FW_FILTERS)[number];

/** The devices a chip shows. */
export function fwFilter(devices: FwDevice[], f: FwFilter, s: Status | null): FwDevice[] {
    const items = itemsById(s?.batch ?? []);
    if (f === 'update')
        return devices.filter(
            (d) => hasUpdate(d, s?.devices[d.id]) || (items.get(d.id) && batchRuns([items.get(d.id)!])),
        );
    if (f === 'running') return devices.filter((d) => isRunning(d, s?.devices[d.id], items.get(d.id)));
    return devices;
}
