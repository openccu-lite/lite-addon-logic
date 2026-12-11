// Deleting and exchanging a device (decision D-129, ported from lite-addon-devices): what the
// delete dialog offers and says before the click - the device's direct links, and Logic's own
// programs, system variables and device helpers that name it. The options are the WebUI's - "Gerät in den Werkszustand
// zurücksetzen" (flag 1), "Gerät ablernen" (0, not on HmIP) - and, for a device that cannot be
// reached, its two ways out at once instead of after a failed attempt: "Später automatisch
// löschen" (+4) and "Aus Homematic Zentrale löschen" (+2).

import {displayName, type Device, type View} from './model.js';
import type {DeviceRefs} from './refs.js';

export const FLAG_RESET = 1;
export const FLAG_FORCE = 2;
export const FLAG_DEFER = 4;

/** A direct device connection of the device. */
export interface Link {
    sender: string;
    receiver: string;
    name?: string;
    /** Sender and receiver are channels of the device itself (expert mode shows those). */
    internal?: boolean;
}

/** What the daemon says before a delete (GET …/delete). */
export interface Impact {
    interface: string;
    address: string;
    options: {reset: boolean; remove: boolean; replace: boolean};
    links: Link[];
    links_error?: string;
}

/** What of Logic names the device (GET api/v1/devices/using): programs and system variables. */
export interface Using {
    programs: {key: string; name: string}[];
    variables: {key: string; name: string}[];
}

/** The first choice: reset the device or only take it out of the system. */
export type Mode = 'reset' | 'remove';
/** The way out for a device that cannot be reached; '' tries the delete as it is. */
export type Way = '' | 'defer' | 'force';

/** The flags of a choice. */
export function flagsOf(mode: Mode, way: Way): number {
    return (mode === 'reset' ? FLAG_RESET : 0) | (way === 'defer' ? FLAG_DEFER : way === 'force' ? FLAG_FORCE : 0);
}

/** Whether the device cannot be reached now (its maintenance channel says UNREACH). */
export const unreachable = (d: Device) => d.messages.includes('UNREACH');

/** The links the dialog names: without the device's internal ones unless expert mode is on. */
export const shownLinks = (links: Link[], expert: boolean) => links.filter((l) => expert || !l.internal);

/** A channel's name as the list knows it: its own, or the device's with the channel's number. */
export function channelName(view: View, iface: string, address: string): string {
    const [device = address, index] = address.split(':');
    const d = view.devices.find((x) => x.interface === iface && x.address === device);
    if (!d) return address;
    const ch = d.channel_list.find((c) => c.address === address);
    if (ch?.name) return ch.name;
    return index === undefined ? displayName(d) : `${displayName(d)}:${index}`;
}

/** A link in words: "sender → receiver", or its own name when it has one. */
export function linkText(view: View, iface: string, l: Link): string {
    const plain = `${channelName(view, iface, l.sender)} → ${channelName(view, iface, l.receiver)}`;
    return l.name ? `${l.name} (${plain})` : plain;
}

/** The devices (by key) of the view the exchange may replace, in the order of the list. */
export const candidates = (view: View, ids: string[]): Device[] => view.devices.filter((d) => ids.includes(d.id));

/** The call the expert sees: `deleteDevice("ADDR", flags)`. */
export const callText = (address: string, flags: number) => `deleteDevice("${address}", ${flags})`;

/** The API path of a device's delete or exchange: `api/v1/devices/<interface>/<address>/<what>`. */
export const devicePath = (d: Device, what: 'delete' | 'replace') =>
    `api/v1/devices/${encodeURIComponent(d.interface)}/${encodeURIComponent(d.address)}/${what}`;

/** Whether the device offers "Tauschen": Homematic and Homematic Wired (hmipserver has no exchange). */
export const replaceable = (d: Device) =>
    !d.group && !d.foreign && (d.interface === 'BidCos-RF' || d.interface === 'BidCos-Wired');


/** A link into Logic: a program, a system variable or a device helper's leading variable. */
export interface LogicUse {
    key: string;
    name: string;
}

/**
 * What of Logic the delete dialog names: the programs that use the device, the system variables
 * that name it or are assigned to one of its channels (each once), and its device helpers - a
 * helper's own variable is named as the helper, not again as a variable.
 */
export function logicUses(
    using: Using | null,
    own: DeviceRefs,
): {programs: LogicUse[]; variables: LogicUse[]; helpers: LogicUse[]} {
    const helpers = own.helpers.map((h) => ({key: h.variable, name: h.name || h.variable}));
    const taken = new Set(helpers.map((h) => h.key));
    const variables: LogicUse[] = [];
    const add = (key: string, name: string) => {
        if (taken.has(key)) return;
        taken.add(key);
        variables.push({key, name: name || key});
    };
    for (const v of using?.variables ?? []) add(v.key, v.name);
    for (const v of own.variables) add(v.def.key, v.def.name);
    const programs = (using?.programs ?? []).map((p) => ({key: p.key, name: p.name || p.key}));
    return {programs, variables, helpers};
}
