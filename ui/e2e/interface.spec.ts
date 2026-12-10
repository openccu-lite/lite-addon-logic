import {execFileSync} from 'node:child_process';
import {copyFileSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync} from 'node:fs';
import {createServer, type Server} from 'node:http';
import type {AddressInfo} from 'node:net';
import {tmpdir} from 'node:os';
import {dirname, join} from 'node:path';
import {fileURLToPath} from 'node:url';

import {expect, test} from '@playwright/test';

// The interface process "Logic" end to end: the daemon started by scripts/dev-serve.sh answers
// XML-RPC on 127.0.0.1:31311 as rfd and hmipserver do, and writes its devices' names into the
// (fake) system's metadata. What lite-rpc does with it on a real system is the lab check.
const RPC = 'http://127.0.0.1:31311/';
const SYSTEM = 'http://127.0.0.1:18081';

const H = {'X-CCU-Addon-Request': '1'};
const fixture = join(dirname(fileURLToPath(import.meta.url)), '../../internal/regadom/testdata/fixture.regadom');
// the serial number the backup's CCU went by: the SGTIN of its HmIP radio module
const SGTIN = '3014F711A0001F58A9B2C3D4';

// backup makes a CCU's system backup around the fixture database: a tar holding usr_local.tar.gz,
// in it the database, rfd's ids file and the HmIP server's files of its access point.
function backup(): Buffer {
    const dir = mkdtempSync(join(tmpdir(), 'logic-sbk-'));
    try {
        const config = join(dir, 'usr/local/etc/config');
        mkdirSync(join(config, 'crRFD/data'), {recursive: true});
        copyFileSync(fixture, join(config, 'homematic.regadom'));
        writeFileSync(join(config, 'ids'), `BidCoS-Address=0x123456\nSerialNumber=${SGTIN.slice(-10)}\n`);
        writeFileSync(join(config, `crRFD/data/${SGTIN}.ap`), 'x');
        writeFileSync(join(dir, 'firmware_version'), 'VERSION=3.89.8.20260719\n');
        execFileSync('tar', ['-czf', 'usr_local.tar.gz', 'usr'], {cwd: dir});
        execFileSync('tar', ['-cf', 'backup.sbk', 'firmware_version', 'usr_local.tar.gz'], {cwd: dir});
        return readFileSync(join(dir, 'backup.sbk'));
    } finally {
        rmSync(dir, {recursive: true, force: true});
    }
}

function call(method: string, ...params: string[]): string {
    const ps = params.map(p => `<param><value><string>${p}</string></value></param>`).join('');
    return `<?xml version="1.0"?><methodCall><methodName>${method}</methodName><params>${ps}</params></methodCall>`;
}

// subscriber is a client of the interface on the loopback: an XML-RPC server that answers every
// call with an empty list (it knows no devices) and keeps the events it is sent, as
// "ADDRESS PARAM=value" (a boolean as true/false, a number as its digits).
async function subscriber(): Promise<{url: string; events: () => string[]; close: () => Promise<void>}> {
    const events: string[] = [];
    const server: Server = createServer((req, res) => {
        let body = '';
        req.setEncoding('utf8');
        req.on('data', (chunk: string) => (body += chunk));
        req.on('end', () => {
            const value = /<value>(?:<(string|boolean|i4|int|double)>([^<]*)<\/\1>|([^<]*))<\/value>/g;
            for (const call of body.split('<name>params</name>').slice(1)) {
                const vs = [...call.matchAll(value)].slice(0, 4).map(m => (m[1] === 'boolean' ? (m[2] === '1' ? 'true' : 'false') : (m[2] ?? m[3])));
                if (vs.length === 4) events.push(`${vs[1]} ${vs[2]}=${vs[3]}`);
            }
            res.setHeader('Content-Type', 'text/xml');
            res.end('<?xml version="1.0"?><methodResponse><params><param><value><array><data></data></array></value></param></params></methodResponse>');
        });
    });
    await new Promise<void>(resolve => server.listen(0, '127.0.0.1', resolve));
    const url = `http://127.0.0.1:${(server.address() as AddressInfo).port}`;
    return {url, events: () => [...events], close: () => new Promise<void>(resolve => server.close(() => resolve()))};
}

test.describe('the Logic interface', () => {
    test.beforeEach(({}, info) => {
        test.skip(info.project.name !== 'desktop-light', 'no page involved: once is enough');
    });

    test('lists the system values as devices and describes their datapoint', async ({request}) => {
        const list = await (await request.post(RPC, {data: call('listDevices'), headers: {'Content-Type': 'text/xml'}})).text();
        for (const address of ['var-alarm-messages', 'var-alarm-messages:0', 'var-alarm-messages:1', 'var-service-messages:1', 'var-duty-cycle:1']) {
            expect(list).toContain(`<string>${address}</string>`);
        }
        expect(list).toContain('<string>LOGIC-VARIABLE</string>');
        expect(list).toContain('<name>INTERFACE</name><value><string>Logic</string>');

        const desc = await (await request.post(RPC, {data: call('getParamsetDescription', 'var-alarm-messages:1', 'VALUES'), headers: {'Content-Type': 'text/xml'}})).text();
        expect(desc).toContain('<name>VALUE</name>');
        expect(desc).toContain('<name>TYPE</name><value><string>FLOAT</string>');
        // read and event, not write: a system value
        expect(desc).toContain('<name>OPERATIONS</name><value><i4>5</i4>');

        const value = await (await request.post(RPC, {data: call('getValue', 'var-alarm-messages:1', 'VALUE'), headers: {'Content-Type': 'text/xml'}})).text();
        expect(value).toContain('<double>0</double>');

        const refused = await (await request.post(RPC, {data: call('setValue', 'var-alarm-messages:1', 'VALUE', '5'), headers: {'Content-Type': 'text/xml'}})).text();
        expect(refused).toContain('<fault>');

        const unknown = await (await request.post(RPC, {data: call('getValue', 'var-nothing:1', 'VALUE'), headers: {'Content-Type': 'text/xml'}})).text();
        expect(unknown).toContain('<name>faultCode</name><value><i4>-2</i4>');
    });

    // Where an imported object came from, for software that knew it on the CCU (Home Assistant's
    // keys are made of the CCU's serial number and the object's ReGa id). The backup is the
    // fixture's CCU again: after e2e/import.spec.ts an update of the same files, alone the first import.
    test('an imported variable and program say their ReGa id, the CCU\'s serial number and their description; one made here does not', async ({request}) => {
        const preview = await request.post('api/v1/import/preview', {headers: {...H, 'Content-Type': 'application/octet-stream'}, data: backup()});
        expect(preview.status()).toBe(200);
        const dry = await preview.json();
        expect(dry.report.kind).toBe('sbk');
        expect((await request.post(`api/v1/import/${dry.id}/apply`, {headers: H})).status()).toBe(200);
        const made = await request.post('api/v1/variables', {headers: H, data: {variable: {name: 'Herkunft hier', note: 'HAHM', type: 'bool', visible: true}}});
        expect(made.status()).toBe(201);
        const here = (await made.json()).variable.key as string;
        try {
            const describe = async (address: string) => (await request.post(RPC, {data: call('getDeviceDescription', address), headers: {'Content-Type': 'text/xml'}})).text();
            const regen = await describe('var-regen');
            expect(regen).toContain('<name>LOGIC_REGA_ID</name><value><i4>1202</i4>');
            expect(regen).toContain(`<name>LOGIC_REGA_SERIAL</name><value><string>${SGTIN}</string>`);
            expect(regen).toContain('<name>LOGIC_DESCRIPTION</name><value><string>Regensensor Terrasse</string>');
            const markise = await describe('prg-markise-bei-regen-einfahren');
            expect(markise).toContain('<name>LOGIC_REGA_ID</name><value><i4>1233</i4>');
            expect(markise).toContain(`<name>LOGIC_REGA_SERIAL</name><value><string>${SGTIN}</string>`);
            expect(markise).toContain('<name>LOGIC_DESCRIPTION</name>');
            // the channels carry none of it, nor does a variable made on the page or a system value
            for (const address of ['var-regen:1', `var-${here}`, 'var-duty-cycle']) {
                const d = await describe(address);
                expect(d).toContain('<name>ADDRESS</name>');
                expect(d).not.toContain('LOGIC_');
            }
            // listDevices says the same as getDeviceDescription
            const list = await (await request.post(RPC, {data: call('listDevices'), headers: {'Content-Type': 'text/xml'}})).text();
            expect(list).toContain('<name>LOGIC_REGA_ID</name><value><i4>1202</i4>');
        } finally {
            expect((await request.delete(`api/v1/variables/${here}`, {headers: H})).status()).toBe(200);
        }
    });

    // A system value that is not known is 0 with VALUE_KNOWN false, so software can tell it from a
    // real 0 (#1): the sun's position is known with a location and not without one.
    test('a system value says whether its value is known: the sun without and with a location', async ({request}) => {
        const rpc = async (method: string, ...params: string[]) =>
            (await request.post(RPC, {data: call(method, ...params), headers: {'Content-Type': 'text/xml'}})).text();
        const desc = await rpc('getParamsetDescription', 'var-sun-azimuth:1', 'VALUES');
        expect(desc).toMatch(/<name>ID<\/name><value><string>VALUE_KNOWN<\/string>/);
        // the number of alarm messages is always known
        expect(await rpc('getValue', 'var-alarm-messages:1', 'VALUE_KNOWN')).toContain('<boolean>1</boolean>');

        const settings = async () => (await (await request.get('api/v1/overview')).json()).settings;
        const before = await settings();
        const put = async (location?: {latitude: number; longitude: number}) =>
            expect((await request.put('api/v1/settings', {headers: H, data: {...(await settings()), location}})).ok()).toBeTruthy();
        const sub = await subscriber();
        try {
            expect(await rpc('init', sub.url, 'e2e-known')).not.toContain('<fault>');
            await put(undefined);
            const unknown = await rpc('getParamset', 'var-sun-azimuth:1', 'VALUES');
            expect(unknown).toMatch(/<name>VALUE<\/name><value><double>0<\/double>/);
            expect(unknown).toMatch(/<name>VALUE_KNOWN<\/name><value><boolean>0<\/boolean>/);
            await put({latitude: 52.52, longitude: 13.405});
            await expect.poll(sub.events).toContain('var-sun-azimuth:1 VALUE_KNOWN=true');
            expect(await rpc('getValue', 'var-sun-elevation:1', 'VALUE_KNOWN')).toContain('<boolean>1</boolean>');
            await put(undefined);
            await expect.poll(sub.events).toContain('var-sun-azimuth:1 VALUE_KNOWN=false');
            // (each value has its own event: the elevation's comes a moment after the azimuth's)
            await expect.poll(sub.events).toContain('var-sun-elevation:1 VALUE_KNOWN=false');
        } finally {
            await rpc('init', sub.url, '');
            await sub.close();
            await put(before.location);
        }
    });

    // What a run did (#2): RUN_RESULT at every run - -1 when no block ran, which sends nothing else.
    test('a program tells what a run did: -1 without a block, the block when one ran', async ({request}) => {
        const rpc = async (method: string, ...params: string[]) =>
            (await request.post(RPC, {data: call(method, ...params), headers: {'Content-Type': 'text/xml'}})).text();
        const made = await request.post('api/v1/variables', {headers: H, data: {variable: {name: 'Laufprobe Stufe', type: 'number', visible: true}, value: 1}});
        expect(made.status()).toBe(201);
        const v = (await made.json()).variable.key as string;
        const prg = await request.post('api/v1/programs', {headers: H, data: {program: {name: 'Laufprobe', active: true, visible: true, operable: true, rules: [
            {when: {op: 'any', groups: [{op: 'all', lines: [{variable: v, op: 'gt', value: 5, trigger: 'check'}]}]}, then: [{kind: 'variable', variable: v, to: 9}]},
        ]}}});
        expect(prg.status()).toBe(201);
        const p = (await prg.json()).program.key as string;
        const sub = await subscriber();
        try {
            // a variable of one's own has no VALUE_KNOWN: it always has a value
            expect(await rpc('getParamsetDescription', `var-${v}:1`, 'VALUES')).not.toContain('VALUE_KNOWN');
            const desc = await rpc('getParamsetDescription', `prg-${p}:1`, 'VALUES');
            expect(desc).toMatch(/<name>ID<\/name><value><string>RUN_RESULT<\/string>/);
            // an event only: not read
            expect(await rpc('getParamset', `prg-${p}:1`, 'VALUES')).not.toContain('RUN_RESULT');
            expect(await rpc('init', sub.url, 'e2e-run')).not.toContain('<fault>');
            // the condition does not hold and there is no SONST: -1, and no LAST_RUN
            expect(await rpc('setValue', `prg-${p}:1`, 'RUN', '1')).not.toContain('<fault>');
            await expect.poll(sub.events).toContain(`prg-${p}:1 RUN_RESULT=-1`);
            expect(sub.events().filter(e => e.startsWith(`prg-${p}:1 LAST_RUN`))).toEqual([]);
            // RUN_THEN runs the first block: 1, and LAST_RUN with it
            expect(await rpc('setValue', `prg-${p}:1`, 'RUN_THEN', '1')).not.toContain('<fault>');
            await expect.poll(sub.events).toContain(`prg-${p}:1 RUN_RESULT=1`);
            expect(sub.events()).toContain(`prg-${p}:1 LAST_RUN=1`);
        } finally {
            await rpc('init', sub.url, '');
            await sub.close();
            expect((await request.delete(`api/v1/programs/${p}`, {headers: H})).status()).toBe(200);
            expect((await request.delete(`api/v1/variables/${v}`, {headers: H})).status()).toBe(200);
        }
    });

    test('writes the names of its devices into the system', async ({request}) => {
        await expect(async () => {
            const names = await (await request.get(`${SYSTEM}/dev/names`)).json();
            expect(names['Logic.var-alarm-messages']).toBe('Alarmmeldungen');
            expect(names['Logic.var-alarm-messages:1']).toBe('Alarmmeldungen');
            expect(names['Logic.var-duty-cycle']).toBe('DutyCycle');
        }).toPass({timeout: 10_000});
    });
});
