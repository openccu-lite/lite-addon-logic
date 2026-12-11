// The Posteingang (D-14): what the user typed for a new device - its name, room and function,
// whether its channels take them over, a channel's own values - and the request "Fertig" sends
// (the daemon's internal/inbox writes it as one revision of the metadata). The naming follows the
// WebUI: a device left without a name keeps "<type> <serial number>", its channels become
// "<name>:<n>" while they take the device's name over.

import {displayName, isNew, listed, type Device} from './model.js';

/** A channel's own values; undefined: what it inherits (or what it has). */
export interface ChannelDraft {
    name?: string;
    room?: string;
    func?: string;
}

/** What the user typed for one device; undefined: untouched. */
export interface Draft {
    name?: string;
    room?: string;
    func?: string;
    /** The channels take the device's name, room and function (on unless the user unticks it). */
    inherit?: boolean;
    channels?: Record<number, ChannelDraft>;
}

/** The value of a channel's room and function select that means "as the device". */
export const LIKE_DEVICE = '*';

/** One device of the request (internal/inbox's Item). */
export interface Item {
    id: string;
    name: string;
    room: string | null;
    function: string | null;
    inherit: boolean;
    channels: Record<string, {name: string; room: string | null; function: string | null}>;
}

/** The devices of the Posteingang, in the list's order. */
export const inboxOf = (devices: Device[]): Device[] => listed(devices).filter(isNew);

/** The name "Fertig" gives the device: what was typed, else the one it shows. */
export const nameOf = (d: Device, draft: Draft | undefined): string => draft?.name?.trim() || displayName(d);

/** The room (function) a device's select shows: what was picked, else its one room (function) if it has exactly one. */
export function shownPath(picked: string | undefined, current: string[]): string {
    if (picked !== undefined) return picked;
    return current.length === 1 ? (current[0] ?? '') : '';
}

/** What a channel's name field shows greyed when nothing is typed: the name it will get. */
export function channelPlaceholder(d: Device, draft: Draft | undefined, index: number): string {
    const ch = d.channel_list.find((c) => c.index === index);
    const own = ch?.name ?? '';
    if (draft?.inherit !== false && overwritable(d, own, index)) return `${nameOf(d, draft)}:${index}`;
    return own || `${d.type} ${d.address}:${index}`;
}

/** Whether inheritance renames a channel (the daemon's rule): it has no name of its own, the WebUI's default, its bare address or the device's name with its number. */
export function overwritable(d: Device, cur: string, index: number): boolean {
    const address = `${d.address}:${index}`;
    return !cur || cur === `${d.type} ${address}` || cur === address || (!!d.name && cur === `${d.name}:${index}`);
}

const pick = (v: string | undefined): string | null => (v === undefined || v === LIKE_DEVICE ? null : v);

/** The request of one device. */
export function itemOf(d: Device, draft: Draft | undefined): Item {
    const channels: Item['channels'] = {};
    for (const [idx, c] of Object.entries(draft?.channels ?? {})) {
        const name = c.name?.trim() ?? '';
        const room = pick(c.room);
        const fn = pick(c.func);
        if (name || room !== null || fn !== null) channels[idx] = {name, room, function: fn};
    }
    return {
        id: d.id,
        name: draft?.name?.trim() ?? '',
        room: draft?.room ?? null,
        function: draft?.func ?? null,
        inherit: draft?.inherit !== false,
        channels,
    };
}
