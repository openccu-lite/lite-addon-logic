import {readFileSync} from 'node:fs';

import {expect, test, type APIRequestContext, type Page} from '@playwright/test';

import {BASE, meta, scenario, unteach} from './devices-system.js';

test.use({baseURL: BASE});

// Configuration data waiting for a device, in homematic-device-config's shared notice (the same
// words as Logic's): on the device's page what to do for its kind - wait, press a key, or wait for
// the system to wake it - and once it has the data "transmitted" in the same box; in the list the
// compact pill "waiting for device" in the state pill's box, the guidance its tooltip. The
// simulator raises and clears the pending data (its config-pending control), the devices are the
// ones whose RX_MODE it answers as real devices do: an HmIP battery remote (RX_MODE 4, LOW_BAT), an
// HmIP dimmer on mains (0), and a Homematic wake-on-radio thermostat (14) added from its fixture.

const run = (name: string) => ['desktop-light', 'desktop-dark', 'phone-light', 'phone-dark'].indexOf(name) + 1;

interface Kind {
    name: string;
    sim: 'hmip' | 'rfd';
    iface: string;
    address: string;
    kind: string;
    en: RegExp[];
    de: RegExp[];
}

const REMOTE: Kind = {
    name: 'Wandtaster Diele',
    sim: 'hmip',
    iface: 'HmIP-RF',
    address: '00000000000009',
    kind: 'key',
    en: [/Press a key on the device/, /briefly press the system button/],
    de: [/Drücken Sie eine Taste am Gerät/, /kurz die Systemtaste am Gerät drücken/],
};
const DIMMER: Kind = {
    name: 'Dimmer Esstisch',
    sim: 'hmip',
    iface: 'HmIP-RF',
    address: '00000000000006',
    kind: 'always',
    en: [/takes the data by itself within a few seconds/, /check the power supply and the radio range/],
    de: [/übernimmt die Daten in wenigen Sekunden von selbst/, /prüfen Sie Stromversorgung und Funkreichweite/],
};
const thermostat = (n: number): Kind => ({
    name: `Heizkörper Gästebad ${n}`,
    sim: 'rfd',
    iface: 'BidCos-RF',
    address: `RTD000000${n}`,
    kind: 'burst',
    en: [/The system wakes the device by radio/, /Faster: briefly press the teach-in button/],
    de: [/Das System weckt das Gerät per Funk/, /Schneller: kurz die Anlerntaste am Gerät drücken/],
});

interface Description {
    ADDRESS: string;
    PARENT?: string;
    TYPE: string;
    FIRMWARE?: string;
    CHILDREN?: string[];
}

/** An HM-CC-RT-DN (firmware 1.4) of hm-simulator's device fixture, under the address given. */
async function addThermostat(request: APIRequestContext, k: Kind) {
    const file = JSON.parse(readFileSync('node_modules/hm-simulator/data/fixtures/devices.json', 'utf8')) as {
        devices: {rfd: {devices: Description[]}};
    };
    const all = file.devices.rfd.devices;
    const root = all.find((d) => d.TYPE === 'HM-CC-RT-DN' && d.FIRMWARE === '1.4' && !d.PARENT)!;
    const to = (a: string) => a.replace(root.ADDRESS, k.address);
    const d = [root, ...all.filter((c) => c.PARENT === root.ADDRESS)].map((x) => ({
        ...x,
        ADDRESS: to(x.ADDRESS),
        ...(x.PARENT ? {PARENT: k.address} : {CHILDREN: (x.CHILDREN ?? []).map(to)}),
    }));
    await scenario(request, 'addDevice', k.sim, ...d);
    await meta(request, `${k.iface}.${k.address}`, {name: k.name});
    await expect.poll(async () => (await request.get(`api/v1/devices/${k.iface}/${k.address}`)).status()).toBe(200);
}

const notice = (page: Page) => page.getByTestId('config-pending');
const listRow = (page: Page, name: string) =>
    page.getByTestId('device-row').filter({has: page.getByTestId('device-name').filter({hasText: name})});

/** The page and the list while the data waits, then after the device took it: same words, same boxes. */
async function check(page: Page, request: APIRequestContext, k: Kind, lang: 'en' | 'de') {
    const words = lang === 'de' ? k.de : k.en;
    const waiting = lang === 'de' ? 'wartet auf Gerät' : 'waiting for device';
    const title =
        lang === 'de' ? 'Konfigurationsdaten stehen zur Übertragung an' : 'Configuration data ready for transmission';
    const done = lang === 'de' ? 'Konfigurationsdaten übertragen' : 'Configuration data transmitted';

    await scenario(request, 'setConfigPending', k.sim, k.address, {sticky: true});
    try {
        // the list: the compact pill in the state pill's box, what to do as its tooltip
        await page.goto('./#/devices');
        const pill = listRow(page, k.name).getByTestId('state');
        await expect(pill).toContainText(waiting);
        const inner = pill.locator('[data-state]');
        await expect(inner).toHaveAttribute('data-state', 'pending');
        for (const w of words) await expect(inner).toHaveAttribute('title', w);
        const pillBox = await pill.boundingBox();

        // the device's page: the notice with the guidance of its kind
        await page.goto(`./#/devices/${k.iface}/${k.address}`);
        await expect(page.getByTestId('device-title')).toContainText(k.name);
        await expect(notice(page)).toHaveAttribute('data-state', 'pending');
        await expect(notice(page).locator('.hdc-pending-row')).toHaveAttribute('data-kind', k.kind);
        await expect(notice(page)).toContainText(title);
        for (const w of words) await expect(notice(page)).toContainText(w);
        const box = await notice(page).boundingBox();

        // the device takes the data: the notice says so in the same box
        await scenario(request, 'clearConfigPending', k.sim, k.address);
        await expect(notice(page)).toHaveAttribute('data-state', 'done');
        await expect(notice(page).locator('.hdc-pending')).toHaveAttribute('data-state', 'done');
        const after = await notice(page).boundingBox();
        expect(after?.width).toBe(box?.width);
        expect(after?.height).toBe(box?.height);

        // and the list row's state pill keeps its box
        await page.goto('./#/devices');
        await expect(listRow(page, k.name).getByTestId('state')).not.toContainText(waiting);
        const okBox = await listRow(page, k.name).getByTestId('state').boundingBox();
        expect(okBox?.width).toBe(pillBox?.width);
        expect(okBox?.height).toBe(pillBox?.height);
    } finally {
        await scenario(request, 'clearConfigPending', k.sim, k.address);
    }
}

for (const lang of ['en', 'de'] as const) {
    test(`${lang}: an HmIP battery remote, an HmIP dimmer on mains, a Homematic wake-on-radio thermostat`, async ({
        page,
        request,
    }, info) => {
        if (lang === 'de') await page.addInitScript(() => localStorage.setItem('logic.language', 'de'));
        const rtdn = thermostat(run(info.project.name) + (lang === 'de' ? 4 : 0));
        await addThermostat(request, rtdn);
        try {
            for (const k of [REMOTE, DIMMER, rtdn]) await check(page, request, k, lang);
        } finally {
            await unteach(request, rtdn.iface, rtdn.sim, rtdn.address);
        }
    });
}

test('the notice comes live on the open page and stays, saying "transmitted", until the page is left', async ({
    page,
    request,
}) => {
    await page.goto(`./#/devices/${DIMMER.iface}/${DIMMER.address}`);
    await expect(page.getByTestId('settings')).toHaveAttribute('data-loaded', '');
    await expect(notice(page)).toHaveCount(0);
    await scenario(request, 'setConfigPending', 'hmip', DIMMER.address, {sticky: true});
    try {
        await expect(notice(page)).toHaveAttribute('data-state', 'pending');
        await expect(page.getByTestId('state')).toContainText('waiting for device');
    } finally {
        await scenario(request, 'clearConfigPending', 'hmip', DIMMER.address);
    }
    await expect(notice(page)).toHaveAttribute('data-state', 'done');
    await expect(notice(page)).toContainText('Configuration data transmitted');
    await expect(page.getByTestId('state')).toHaveText('OK');
    // another device's page starts without it
    await page.goto(`./#/devices/${REMOTE.iface}/${REMOTE.address}`);
    await expect(page.getByTestId('device-title')).toContainText(REMOTE.name);
    await expect(notice(page)).toHaveCount(0);
});
