// The automatic calibration run of an HmIP blind or shutter actuator on the settings page (the
// WebUI's "Auto Calibration" under the blind calibration): the sequence and the button are
// homematic-device-config's (startAutoCalibration, AutoCalibration); this is what the page hands
// them - the channel's two calls through the daemon, and after a finished run the reading of the
// measured running times. The daemon lets only SELF_CALIBRATION and its result through.

import {
    AUTO_DETECT_PARAM,
    CALIBRATION_PARAM,
    CALIBRATION_RESULT_PARAM,
    isRunningTimeParam,
    isSet,
    readMeasuredTimes,
    type CalibrationRpc,
    type MeasuredOutcome,
    type Paramset,
} from 'homematic-device-config/engine';

import {get, post} from '../api.js';
import type {DeviceSettings, Edits, Entry} from './settings.js';

/** The daemon's route of a channel's run. */
export const calibrationPath = (iface: string, device: string, index: number) =>
    `api/v1/devices/${encodeURIComponent(iface)}/${encodeURIComponent(device)}/channels/${index}/calibration`;

/**
 * Whether the page offers the run on a paramset: the daemon found the datapoint in the channel's
 * VALUES, its MASTER has the flag and the flag is on at the values shown (ticked but not written
 * yet counts: the button then waits for the write, see `unsaved`).
 */
export function offersRun(entry: Entry, values: Paramset): boolean {
    return (
        entry.calibration === true &&
        entry.description?.[AUTO_DETECT_PARAM] !== undefined &&
        isSet(values[AUTO_DETECT_PARAM])
    );
}

/** The flag is ticked in the form but the device does not hold it yet. */
export const unsavedFlag = (entry: Entry, values: Paramset) =>
    isSet(values[AUTO_DETECT_PARAM]) && !isSet(entry.values?.[AUTO_DETECT_PARAM]);

/** The channel's calls: the result is read, START and STOP are written; nothing else answers. */
export function calibrationCalls(path: string): CalibrationRpc {
    return {
        async getValue(parameter) {
            if (parameter !== CALIBRATION_RESULT_PARAM) return undefined;
            try {
                const r = await get<{result: boolean | null}>(path);
                return r.result ?? undefined;
            } catch {
                return undefined;
            }
        },
        async setValue(parameter, value) {
            if (parameter !== CALIBRATION_PARAM) return false;
            try {
                await post(path, {action: value});
                return true;
            } catch {
                return false;
            }
        },
    };
}

/**
 * After a finished run: reads the settings until the channel's running times move (the device
 * reports the result before the system holds the times it measured), handing every reading to
 * `onread`. `current` says whether the page still shows that channel.
 */
export function readMeasured(
    path: string,
    entry: Entry,
    onread: (values: Paramset) => void,
    current: () => boolean,
    schedule?: readonly number[],
): Promise<MeasuredOutcome> {
    return readMeasuredTimes({
        baseline: {...(entry.values ?? {})},
        read: async () => {
            try {
                const s = await get<DeviceSettings>(path);
                return s.paramsets.find((e) => e.address === entry.address)?.values;
            } catch {
                return undefined;
            }
        },
        onread,
        current,
        ...(schedule ? {schedule} : {}),
    });
}

/**
 * The page after a reading of the measured times: the channel's values are the device's now, and an
 * edit of a running time gives way to the measured one; the other edits stay.
 */
export function takeMeasured(
    settings: DeviceSettings,
    edits: Edits,
    address: string,
    values: Paramset,
): {settings: DeviceSettings; edits: Edits} {
    const paramsets = settings.paramsets.map((e) => (e.address === address ? {...e, values} : e));
    const next = {...edits};
    const own = Object.fromEntries(
        Object.entries(edits[address] ?? {}).filter(([param]) => !isRunningTimeParam(param)),
    );
    if (Object.keys(own).length > 0) next[address] = own;
    else delete next[address];
    return {settings: {...settings, paramsets}, edits: next};
}
