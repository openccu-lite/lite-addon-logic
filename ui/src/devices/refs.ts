// What Logic itself keeps about the devices (GET api/v1/devices/refs, from its own stores, no
// call to the system): its device helpers - a mark in the device list, with the helper named and
// a link to it - and the system variables assigned to a channel, the CCU's "Kanalzuordnung" - a
// count in the list, and under its channel on the device page with its value.
import type {VariableDef, Value} from '../model.js';
import {kindNoun} from '../helpers.js';

/** A device helper: its kind, its channel ("Interface/ADDRESS:CH") and its leading variable. */
export interface HelperRef {
    kind: string;
    channel: string;
    variable: string;
    name: string;
    off?: boolean;
}

/** A system variable assigned to a channel, with its value. */
export interface ChannelVariable {
    channel: string;
    def: VariableDef;
    value: Value;
}

export interface Refs {
    helpers: HelperRef[];
    variables: ChannelVariable[];
}

/** A device's reception in dBm (expert mode): how well it hears the system, and the system it; null: none. */
export interface Radio {
    rssi_device: number | null;
    rssi_peer: number | null;
}

/** The device ("Interface/ADDRESS") a channel reference belongs to. */
export const deviceOf = (channel: string): string => channel.replace(/:\d+$/, '');

/** What Logic keeps for one device: its helpers and its channels' variables. */
export interface DeviceRefs {
    helpers: HelperRef[];
    variables: ChannelVariable[];
}

const NONE: DeviceRefs = {helpers: [], variables: []};

/** The references by device key. */
export function byDevice(refs: Refs | null | undefined): Map<string, DeviceRefs> {
    const out = new Map<string, DeviceRefs>();
    const at = (id: string) => {
        let r = out.get(id);
        if (!r) out.set(id, (r = {helpers: [], variables: []}));
        return r;
    };
    for (const h of refs?.helpers ?? []) at(deviceOf(h.channel)).helpers.push(h);
    for (const v of refs?.variables ?? []) at(deviceOf(v.channel)).variables.push(v);
    return out;
}

/** One device's references (none: empty lists). */
export const refsOf = (map: Map<string, DeviceRefs>, id: string): DeviceRefs => map.get(id) ?? NONE;

/** The tooltip of a device's helper mark: "Energy: Energiezähler Waschmaschine", one per line. */
export const helperTitle = (helpers: HelperRef[]): string => helpers.map((h) => `${kindNoun(h.kind)}: ${h.name}`).join('\n');

/** The address of a variable in the variables area. */
export const variableHash = (key: string): string => `#/variables/${encodeURIComponent(key)}`;

/** A channel's variables grouped by channel, in the channels' order (the device's own first). */
export function variablesByChannel(variables: ChannelVariable[]): [string, ChannelVariable[]][] {
    const groups = new Map<string, ChannelVariable[]>();
    for (const v of variables) {
        const g = groups.get(v.channel);
        if (g) g.push(v);
        else groups.set(v.channel, [v]);
    }
    const index = (c: string) => Number(/:(\d+)$/.exec(c)?.[1] ?? -1);
    return [...groups.entries()].sort((a, b) => index(a[0]) - index(b[0]));
}
