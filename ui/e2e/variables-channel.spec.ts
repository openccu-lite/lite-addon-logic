import {expect, test} from '@playwright/test';

// A system variable assigned to a channel (task 65): chosen in the variable's dialog, named in
// the list, cleared again; the interface shows it as LOGIC_CHANNEL and the metadata gets it as
// meta.logic.channel on the variable's :1 object (the fake system keeps what it is sent).

const H = {'X-CCU-Addon-Request': '1'};
const FAKE = 'http://127.0.0.1:18081/';
const RPC = 'http://127.0.0.1:31311/';
const call = (method: string, ...params: string[]) =>
    `<?xml version="1.0"?><methodCall><methodName>${method}</methodName><params>${params.map((p) => `<param><value><string>${p}</string></value></param>`).join('')}</params></methodCall>`;

test('a variable assigned to a channel: picked, listed, on the interface and in the metadata, cleared', async ({page, request}, info) => {
    const p = info.project.name;
    const made = await request.post('api/v1/variables', {headers: H, data: {variable: {name: `Lampe gewechselt ${p}`, type: 'string', visible: true}, value: ''}});
    expect(made.status()).toBe(201);
    const key = (await made.json()).variable.key as string;
    const ref = `Logic.var-${key}:1`;
    const channels = async () => ((await (await request.get(FAKE + 'dev/channels')).json()) ?? {}) as Record<string, string>;
    try {
        await page.goto('./#/variables');
        const row = page.getByTestId(`variable-${key}`);
        // (a phone's card names the channel in its second line, where there is one)
        const phone = test.info().project.name.startsWith('phone');
        if (phone) await expect(row.getByTestId('variable-card-line')).not.toContainText('Stehlampe');
        else await expect(row.getByTestId('variable-channel')).toHaveText('–');
        await row.getByTestId('variable-edit').click();
        const dialog = page.getByTestId('variable-dialog');
        await expect(dialog.getByTestId('var-channel')).toHaveText('no channel');
        await expect(dialog.getByTestId('var-channel-clear')).toBeDisabled();
        await expect(dialog.getByTestId('help-var-channel')).toHaveAttribute('href', /docs\/en\/#var-channel$/);
        // the picker: the devices' channels, not their maintenance channel
        await dialog.getByTestId('var-channel').click();
        const picker = page.getByTestId('device-picker');
        await expect(picker.getByTestId('pick-BidCos-RF/NEQ0000001:0')).toHaveCount(0);
        await picker.getByTestId('pick-BidCos-RF/NEQ0000001:1').getByTestId('pick').click();
        await expect(picker).toHaveCount(0);
        await expect(dialog.getByTestId('var-channel')).toHaveText('Stehlampe');
        await expect(dialog.getByTestId('var-channel-help')).toContainText("Shown at this channel in the system's Control");
        await dialog.getByTestId('var-save').click();
        await expect(dialog).toHaveCount(0);
        if (phone) await expect(row.getByTestId('variable-card-line')).toContainText('Stehlampe');
        else await expect(row.getByTestId('variable-channel')).toHaveText('Stehlampe');

        // the interface and the metadata
        const desc = await (await request.post(RPC, {data: call('getDeviceDescription', `var-${key}`), headers: {'Content-Type': 'text/xml'}})).text();
        expect(desc).toContain('<name>LOGIC_CHANNEL</name><value><string>BidCos-RF.NEQ0000001:1</string>');
        await expect.poll(async () => (await channels())[ref]).toBe('BidCos-RF.NEQ0000001:1');

        // cleared: the column, the interface and the metadata lose it
        await row.getByTestId('variable-edit').click();
        await dialog.getByTestId('var-channel-clear').click();
        await expect(dialog.getByTestId('var-channel')).toHaveText('no channel');
        await dialog.getByTestId('var-save').click();
        if (phone) await expect(row.getByTestId('variable-card-line')).not.toContainText('Stehlampe');
        else await expect(row.getByTestId('variable-channel')).toHaveText('–');
        await expect.poll(async () => (await channels())[ref]).toBeUndefined();
        const after = await (await request.post(RPC, {data: call('getDeviceDescription', `var-${key}`), headers: {'Content-Type': 'text/xml'}})).text();
        expect(after).not.toContain('LOGIC_CHANNEL');

        // a channel of Logic itself is refused
        const own = await request.put(`api/v1/variables/${key}`, {headers: H, data: {variable: {key, name: `Lampe gewechselt ${p}`, type: 'string', visible: true, channel: 'Logic/var-x:1'}, renames: {}}});
        expect(own.status()).toBe(422);
    } finally {
        await request.delete(`api/v1/variables/${key}`, {headers: H});
    }
});
