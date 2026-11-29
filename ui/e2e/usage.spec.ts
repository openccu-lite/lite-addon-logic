import {expect, test} from '@playwright/test';

// The keys a program uses are told to the system (reportValueUsage): an HmIP key's presses are
// reported only then. A program with a key condition sets the key's count in
// the fake system one up, its deletion one down; a BidCos key is not told. The projects run one
// after the other, so each looks at the count it found.

const FAKE = 'http://127.0.0.1:18081/';
const H = {'X-CCU-Addon-Request': '1'};
const KEY = 'HmIP-RF/000A1B2C3D4E05:1/PRESS_SHORT';

const usage = async (request: import('@playwright/test').APIRequestContext) => ((await (await request.get(FAKE + 'dev/usage')).json()) ?? {}) as Record<string, number>;

test('a key in a program is told to the system as used, and no longer once the program is gone', async ({request}, info) => {
    const p = info.project.name;
    const before = (await usage(request))[KEY] ?? 0;
    const line = (iface: string, address: string) => ({device: {interface: iface, address, param: 'PRESS_SHORT'}, op: 'eq', value: true, trigger: 'update'});
    const res = await request.post('api/v1/programs', {
        headers: H,
        data: {program: {name: `Taste ${p}`, active: true, visible: true, operable: true, rules: [{when: {op: 'any', groups: [{op: 'all', lines: [
            line('HmIP-RF', '000A1B2C3D4E05:1'),
            line('BidCos-RF', 'NEQ0000002:1'),
        ]}]}, then: []}]}},
    });
    expect(res.status()).toBe(201);
    const key = (await res.json()).program.key as string;
    await expect.poll(async () => (await usage(request))[KEY] ?? 0).toBe(before + 1);
    expect(Object.keys(await usage(request)).some((k) => k.startsWith('BidCos-RF/'))).toBeFalsy();

    expect((await request.delete(`api/v1/programs/${key}`, {headers: H})).status()).toBe(200);
    await expect.poll(async () => (await usage(request))[KEY] ?? 0).toBe(before);
});
