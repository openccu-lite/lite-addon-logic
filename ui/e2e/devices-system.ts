// The devices area's daemon and its fake system (scripts/dev-serve.sh with LOGIC_DEVICE_AREA=1):
// lite-rpc in front of hm-simulator, whose scenario API plays the devices, with the devices'
// names, rooms and functions in the metadata (cmd/fakesystem/devicearea.go).
import {expect, type APIRequestContext, type Page} from '@playwright/test';

/** The page of the daemon of the devices area. */
export const BASE = 'http://127.0.0.1:18307/addons/logic/';
export const SYSTEM = 'http://127.0.0.1:18087';

/** A call of the simulator's scenario API (/dev/scenario/<call>), its result. */
export async function scenario(request: APIRequestContext, call: string, ...args: unknown[]): Promise<unknown> {
    const res = await request.post(`${SYSTEM}/dev/scenario/${call}`, {data: args});
    if (!res.ok()) throw new Error(`scenario ${call}: ${res.status()} ${await res.text()}`);
    return ((await res.json()) as {result: unknown}).result;
}

/** A lite-rpc call to an interface process, its result. */
export async function call(
    request: APIRequestContext,
    iface: string,
    method: string,
    ...params: unknown[]
): Promise<unknown> {
    const res = await request.post(`${SYSTEM}/api/rpc/v1/json/${iface}`, {
        data: {jsonrpc: '2.0', id: 1, method, params},
    });
    const body = (await res.json()) as {result?: unknown; error?: {message: string}};
    if (body.error) throw new Error(`${method}: ${body.error.message}`);
    return body.result;
}

/** Changes an object of the system's metadata (name, rooms and functions as enum paths). */
export async function meta(
    request: APIRequestContext,
    ref: string,
    body: {name?: string; enums?: string[]},
): Promise<void> {
    const res = await request.patch(`${SYSTEM}/api/meta/v1/objects/${encodeURIComponent(ref)}`, {data: body});
    if (!res.ok() && res.status() !== 304) throw new Error(`meta ${ref}: ${res.status()} ${await res.text()}`);
}

/** An object of the system's metadata, or null when it has none. */
export async function object(
    request: APIRequestContext,
    ref: string,
): Promise<{name: string; enums?: string[]} | null> {
    const res = await request.get(`${SYSTEM}/api/meta/v1/objects/${encodeURIComponent(ref)}`);
    if (res.status() === 404) return null;
    if (!res.ok()) throw new Error(`object ${ref}: ${res.status()}`);
    return (await res.json()) as {name: string; enums?: string[]};
}

/** Removes an object from the system's metadata (a device without a name is new again). */
export async function forget(request: APIRequestContext, ref: string): Promise<void> {
    const res = await request.delete(`${SYSTEM}/api/meta/v1/objects/${encodeURIComponent(ref)}`);
    if (!res.ok() && res.status() !== 404) throw new Error(`forget ${ref}: ${res.status()}`);
}

interface Description {
    ADDRESS: string;
    PARENT?: string;
    CHILDREN?: string[];
    [k: string]: unknown;
}

/** A device of the simulator with its channels under another address: the descriptions a scripted teach-in brings. */
export async function copyOf(
    request: APIRequestContext,
    iface: string,
    address: string,
    to: string,
): Promise<Description[]> {
    const device = (await scenario(request, 'getDevice', iface, address)) as Description;
    const out: Description[] = [
        {...device, ADDRESS: to, CHILDREN: (device.CHILDREN ?? []).map((c) => c.replace(address, to))},
    ];
    for (const c of device.CHILDREN ?? []) {
        const ch = (await scenario(request, 'getDevice', iface, c)) as Description;
        out.push({...ch, ADDRESS: c.replace(address, to), PARENT: to});
    }
    return out;
}

/** Takes a device the test taught in away again: from the simulator and its names from the metadata. */
export async function unteach(
    request: APIRequestContext,
    iface: string,
    simIface: string,
    address: string,
): Promise<void> {
    const known = (await scenario(request, 'getDevice', simIface, address)) as Description | false;
    if (known) await scenario(request, 'removeDevice', simIface, address);
    for (const ref of [address, ...[0, 1, 2, 3, 4].map((n) => `${address}:${n}`)])
        await forget(request, `${iface}.${ref}`);
}

/**
 * Switches the expert view (its button above the device list; kept with the account, here the one
 * dev account) and comes back to the address the page showed.
 */
export async function expertMode(page: Page, on: boolean): Promise<void> {
    const back = page.url();
    await page.goto('./#/devices');
    const toggle = page.getByTestId('expert-toggle');
    await expect(toggle).toBeVisible();
    if ((await toggle.getAttribute('aria-pressed')) !== String(on)) await toggle.click();
    await expect(toggle).toHaveAttribute('aria-pressed', String(on));
    await page.goto(back);
}
