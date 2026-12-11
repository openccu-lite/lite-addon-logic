// The heating groups (decision D-10): the WebUI's "Gruppen" - a heating control of Homematic
// thermostats, or of Homematic IP ones - kept by the system (occulited's /groups, which drives
// hmipserver's group pages). The page lists them, creates, edits and deletes them; the group's
// own settings are a device's settings page (VirtualDevices).

import {displayName, type Device, type T} from './model.js';

/** A device a group holds or could take: hmipserver's id (the address), serial number and type. */
export interface Member {
    id: string;
    serial: string;
    type: string;
}

/** A group of the list. */
export interface GroupEntry {
    id: number;
    name: string;
    type: string;
    type_label: string;
    device: string;
    ref: string;
}

/** A group as the editor reads it. */
export interface Group extends GroupEntry {
    members: Member[];
    assignable: Member[];
    leftover: Member[];
    devices_to_configure?: Member[];
}

/** A type the editor offers, with the devices a new group of it could take. */
export interface GroupType {
    id: string;
    label: string;
    assignable: Member[];
}

/** A type's name in the WebUI's words (its label is the WebUI's translation key). */
export function typeName(label: string, t: T): string {
    switch (label) {
        case 'Heating_Control':
            return t('Heating control');
        case 'HmIP-Heizungssteuerung':
            return t('HmIP heating control');
    }
    return label;
}

/** The device behind a member: the address before a channel's colon, on any interface. */
export function deviceOf(m: Member, devices: Device[]): Device | undefined {
    const address = m.id.split(':')[0];
    return devices.find((d) => d.address === address && !d.group);
}

/** How the page names a member: the device's name (the channel's index after it), else type and serial number. */
export function memberName(m: Member, devices: Device[]): string {
    const d = deviceOf(m, devices);
    const ch = m.id.includes(':') ? `:${m.id.split(':')[1]}` : '';
    return d ? displayName(d) + ch : [m.type, m.serial || m.id].filter(Boolean).join(' ');
}

/** The members after adding or removing one, in the order they were given. */
export function toggle(members: string[], id: string): string[] {
    return members.includes(id) ? members.filter((m) => m !== id) : [...members, id];
}

/** Whether a group name is one the system takes: 1 to 64 characters on one line. */
export const validName = (name: string): boolean => {
    const n = name.trim();
    return n.length > 0 && [...n].length <= 64 && !/[\r\n]/.test(n);
};
