// Config pending, live (task 98): the devices a notice or a list row shows are asked of the addon
// every few seconds while something on the page shows them - one ask for all of them - so a
// notice clears by itself when the device has taken its data. The answers carry what
// homematic-device-config's pendingGuidance needs to say what to do.
import {PENDING_MESSAGES, pendingGuidance, type PendingGuidance} from 'homematic-device-config/engine';
import {addMessages, t} from 'occulite-ui/i18n';

import {get} from './api.js';

/** One device as `GET api/v1/links/pending` answers it. */
export interface PendingDeviceState {
    interface: string;
    address: string;
    name?: string;
    pending: boolean;
    type?: string;
    rx_mode?: number;
    channels: string[];
    maintenance_params?: string[];
    error?: string;
}

// the notice's words (also the list's pill, which says the same)
addMessages(PENDING_MESSAGES);

/** A device's key: `Interface/ADDRESS` (a channel address stands for its device). */
export function deviceKey(iface: string, address: string): string {
    return `${iface}/${address.split(':')[0]}`;
}

/** The answers by device key; filled in as they come. */
export const pendingStates: Record<string, PendingDeviceState> = $state({});

const watched = new Map<string, number>();
let timer: ReturnType<typeof setTimeout> | undefined;
let interval = 3000;
let asking = false;

/** How often the devices are asked (the tests make it short). */
export function setPendingInterval(ms: number): void {
    interval = ms;
}

async function poll(): Promise<void> {
    timer = undefined;
    const keys = [...watched.keys()];
    if (keys.length === 0) return;
    if (!asking) {
        asking = true;
        try {
            const res = await get<{devices: PendingDeviceState[]}>('api/v1/links/pending?' + keys.map((k) => 'device=' + encodeURIComponent(k)).join('&'));
            for (const d of res.devices) pendingStates[deviceKey(d.interface, d.address)] = d;
        } catch {
            // the next round asks again
        } finally {
            asking = false;
        }
    }
    if (watched.size > 0 && timer === undefined) timer = setTimeout(poll, interval);
}

/** Watches devices until the returned function is called; asks at once for those not watched yet. */
export function watchPending(keys: readonly string[]): () => void {
    let fresh = false;
    for (const k of keys) {
        if (!watched.has(k)) fresh = true;
        watched.set(k, (watched.get(k) ?? 0) + 1);
    }
    if (fresh) {
        if (timer !== undefined) clearTimeout(timer);
        timer = setTimeout(poll, 0);
    }
    return () => {
        for (const k of keys) {
            const n = (watched.get(k) ?? 1) - 1;
            if (n > 0) watched.set(k, n);
            else watched.delete(k);
        }
        if (watched.size === 0 && timer !== undefined) {
            clearTimeout(timer);
            timer = undefined;
        }
    };
}

/** What a device's pending configuration means, from its answer. HmIP's RX_MODE is loose: the
 * :0 channel's LOW_BAT decides battery there (homematic-device-config weighs it first). */
export function guidanceOf(d: PendingDeviceState): PendingGuidance {
    return pendingGuidance(
        {ADDRESS: d.address, TYPE: d.type ?? '', ...(d.rx_mode === undefined ? {} : {RX_MODE: d.rx_mode})},
        {interfaceName: d.interface, channels: d.channels, maintenanceParams: d.maintenance_params},
    );
}

/** What to do about a device, in the page's language: the guidance and its hint. */
export function guidanceText(d: PendingDeviceState): string {
    const g = guidanceOf(d);
    return [t(g.message), g.hint === undefined ? '' : t(g.hint)].filter(Boolean).join(' ');
}
