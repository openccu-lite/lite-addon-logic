import {expect, test} from '@playwright/test';

// The program list narrowed to a device (task 83): `#/programs?device=<interface>/<address>` is
// where lite-addon-devices' "Programs" button lands, and `listProgramsUsing` on the interface is
// what its delete dialog asks. Each project makes its own two programs: one that switches the
// floor lamp (BidCos-RF/NEQ0000001, "Stehlampe" in the fake system), one that does not.

const H = {'X-CCU-Addon-Request': '1'};
const RPC = 'http://127.0.0.1:31311/';
const LAMP = 'BidCos-RF/NEQ0000001';

const call = (method: string, ...params: string[]) =>
    `<?xml version="1.0"?><methodCall><methodName>${method}</methodName><params>${params.map((p) => `<param><value><string>${p}</string></value></param>`).join('')}</params></methodCall>`;

test('the programs that use a device: in the list, and through the interface', async ({page, request}, info) => {
    const p = info.project.name;
    const make = async (name: string, then: unknown[]) => {
        const res = await request.post('api/v1/programs', {headers: H, data: {program: {name, active: true, visible: true, operable: true, rules: [{when: {op: 'any', groups: []}, then}]}}});
        expect(res.status()).toBe(201);
        return (await res.json()).program.key as string;
    };
    const lamp = await make(`Lampe an ${p}`, [{kind: 'set', device: {interface: 'BidCos-RF', address: 'NEQ0000001:1', param: 'STATE'}, to: true}]);
    const other = await make(`Anderes ${p}`, []);
    try {
        await page.goto(`./#/programs?device=${LAMP}`);
        const list = page.getByTestId('program-list');
        await expect(page.getByTestId('device-filter')).toContainText('Device: Stehlampe');
        await expect(list.getByTestId('program-' + lamp)).toBeVisible();
        await expect(list.getByTestId('program-' + other)).toHaveCount(0);
        // the search works inside the device's programs; the address keeps both
        await page.getByRole('searchbox').first().fill(`Lampe an ${p}`);
        await expect(page).toHaveURL(new RegExp(`#/programs\\?device=${LAMP}&q=`));
        await expect(list.getByTestId('program-' + lamp)).toBeVisible();
        await page.getByRole('searchbox').first().fill('');

        // one channel: the lamp's channel 1 is used, channel 0 is not
        await page.goto(`./#/programs?device=${LAMP}:0`);
        await expect(page.getByTestId('device-filter')).toBeVisible();
        await expect(list).toContainText('No program uses this device.');
        await page.goto(`./#/programs?device=${LAMP}:1`);
        await expect(list.getByTestId('program-' + lamp)).toBeVisible();

        // ✕ shows all programs again, and the address no longer names the device
        await page.getByTestId('device-filter-clear').click();
        await expect(page.getByTestId('device-filter')).toHaveCount(0);
        await expect(list.getByTestId('program-' + other)).toBeVisible();
        await expect(page).not.toHaveURL(/device=/);

        // the same question through the interface: the program, its address, what it names
        const answer = await (await request.post(RPC, {data: call('listProgramsUsing', 'NEQ0000001'), headers: {'Content-Type': 'text/xml'}})).text();
        expect(answer).toContain(`<string>prg-${lamp}</string>`);
        expect(answer).toContain(`<string>${LAMP}:1/STATE</string>`);
        expect(answer).not.toContain(`prg-${other}<`);
        expect(answer).toMatch(/<name>NAME<\/name><value><string>Lampe an /);
        const refused = await (await request.post(RPC, {data: call('listProgramsUsing', 'a/b/c'), headers: {'Content-Type': 'text/xml'}})).text();
        expect(refused).toContain('<i4>-32600</i4>');
    } finally {
        for (const key of [lamp, other]) await request.delete(`api/v1/programs/${key}`, {headers: H});
    }
});
