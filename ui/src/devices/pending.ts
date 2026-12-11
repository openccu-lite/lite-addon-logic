// What the page passes to homematic-device-config's shared config-pending notice: a device's
// live CONFIG_PENDING and what kind of device it is, so the notice says whether to wait or what
// to press - the same words as Logic's. hmipserver's RX_MODE does not tell a battery device from
// a mains one, so the maintenance channel's power parameters (LOW_BAT) and an active low-battery
// message go with it; the guidance trusts them over the bits.
import {pendingGuidance, type PendingGuidance} from 'homematic-device-config/engine';
import type {ConfigPendingDevice} from 'homematic-device-config/svelte';

import {displayName, type Device} from './model.js';

/** Whether the device has configuration data waiting for it. */
export const configPending = (d: Device): boolean => d.messages.includes('CONFIG_PENDING');

/** A low-battery message is active: the device runs on batteries, whatever its description says. */
const lowBattery = (d: Device): boolean => d.messages.some((m) => m === 'LOW_BAT' || m === 'LOWBAT');

/** What the device is as far as taking configuration data goes, and what to do about it. */
export function guidanceOf(d: Device): PendingGuidance {
    return pendingGuidance(
        {ADDRESS: d.address, TYPE: d.type, ...(d.rx_mode === undefined ? {} : {RX_MODE: d.rx_mode})},
        {
            interfaceName: d.interface,
            channels: d.channel_types ?? [],
            maintenanceParams: d.power_params ?? undefined,
            battery: lowBattery(d) ? true : undefined,
        },
    );
}

/** The device as the notice takes it. */
export function pendingDevice(d: Device): ConfigPendingDevice {
    return {address: d.id, name: displayName(d), pending: configPending(d), guidance: guidanceOf(d)};
}
