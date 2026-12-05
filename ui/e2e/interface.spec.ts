import {execFileSync} from 'node:child_process';
import {copyFileSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync} from 'node:fs';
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

    test('writes the names of its devices into the system', async ({request}) => {
        await expect(async () => {
            const names = await (await request.get(`${SYSTEM}/dev/names`)).json();
            expect(names['Logic.var-alarm-messages']).toBe('Alarmmeldungen');
            expect(names['Logic.var-alarm-messages:1']).toBe('Alarmmeldungen');
            expect(names['Logic.var-duty-cycle']).toBe('DutyCycle');
        }).toPass({timeout: 10_000});
    });
});
