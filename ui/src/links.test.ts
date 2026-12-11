import {addMessages, i18n} from 'occulite-ui/i18n';
import {beforeAll, beforeEach, describe, expect, it, vi} from 'vitest';

import {FetchDataSource} from './hdc-source.js';
import {
    durationText,
    emptyLinksQuery,
    endDevices,
    endName,
    endsDevices,
    feederText,
    formula,
    letterText,
    levelText,
    linkGroups,
    linkItem,
    linkLines,
    linkMarks,
    linksQueryString,
    outputDevices,
    outputItem,
    outputNames,
    pendingMark,
    parseLinksQuery,
    powerupText,
    programChannels,
    conditionChannels,
    virtualReads,
    reportTime,
    roleText,
    ruleWord,
    sameLinksQuery,
    weekEntryText,
    weekdaysText,
    type LinkEnd,
    type LinkRow,
    type Output,
} from './links.js';
import {MESSAGES} from './messages.js';

beforeAll(() => addMessages(MESSAGES));
beforeEach(() => (i18n.language = 'de'));

const end = (address: string, more: Partial<LinkEnd> = {}): LinkEnd => ({address, device: address.split(':')[0]!, type: 'X', ...more});
const row = (sender: LinkEnd, receiver: LinkEnd, more: Partial<LinkRow> = {}): LinkRow => ({
    interface: 'HmIP-RF',
    sender,
    receiver,
    flags: 0,
    custom: false,
    summary: 'Schalter ein / aus',
    summaryParts: {profile: 'Schalter ein / aus', values: []},
    ...more,
});

describe('the list query', () => {
    it('reads and writes the hash', () => {
        expect(parseLinksQuery('#/links')).toEqual(emptyLinksQuery());
        // (internal=1 of task 90 is gone: the expert view shows the internal links)
        const q = parseLinksQuery('#/links?device=HmIP-RF/0001&q=flur&group=room&internal=1');
        expect(q).toEqual({q: 'flur', group: 'room', device: 'HmIP-RF/0001'});
        expect(linksQueryString(q)).toBe('?device=HmIP-RF%2F0001&q=flur&group=room');
        expect(parseLinksQuery('#/links?group=nonsense').group).toBe('none');
        expect(linksQueryString({...emptyLinksQuery(), group: 'sender'})).toBe('?group=sender');
        expect(linksQueryString(emptyLinksQuery())).toBe('');
        expect(linksQueryString(emptyLinksQuery())).toBe('');
        expect(sameLinksQuery(q, parseLinksQuery('#/links' + linksQueryString(q)))).toBe(true);
    });
});

describe('names, items, letters', () => {
    it('names an end by its name, its device, its address', () => {
        expect(endName(end('A:1', {name: 'Licht'}))).toBe('Licht');
        expect(endName(end('A:1', {device_name: 'Aktor'}))).toBe('Aktor:1');
        expect(endName(end('A', {device_name: 'Aktor'}))).toBe('Aktor');
        expect(endName(end('A:1'))).toBe('A:1');
    });
    it('builds the route items', () => {
        expect(linkItem(row(end('A:1'), end('B:2')))).toBe('HmIP-RF/A:1/B:2');
        expect(outputItem('HmIP-RF', 'B:1')).toBe('outputs/HmIP-RF/B:1');
    });
    it('shows a letter with its role, not on a lone channel', () => {
        expect(letterText(end('B:2'))).toBe('');
        expect(letterText(end('B:2', {letter: 'A', single: true}))).toBe('');
        expect(letterText(end('B:3', {letter: 'B', role: 'cap'}))).toBe('B · Höchstwert');
        expect(letterText(end('B:3', {letter: 'C', role: 'nonsense'}))).toBe('C');
        // the expert view adds the channel number
        expect(letterText(end('B:3', {letter: 'B', role: 'cap'}), true)).toBe('B (3) · Höchstwert');
        for (const r of ['normal', 'minimum', 'base', 'cap', 'enable', 'block', 'range', 'keys', 'override']) expect(roleText(r)).not.toBe('');
    });
});

describe('the marks', () => {
    it('orders what needs attention first', () => {
        const r = row(end('A:1'), end('B:3', {letter: 'B', role: 'block'}), {
            error: 'down',
            programs: [{key: 'p', name: 'Flur'}],
            pending: true,
            custom: true,
            internal: true,
        });
        // the letter has a column of its own (task 106)
        expect(linkMarks(r).map((m) => m.id)).toEqual(['error', 'program', 'pending', 'expert', 'internal']);
        expect(linkMarks(row(end('Z:45', {central: true}), end('B:1'))).map((m) => m.id)).toEqual(['central']);
        expect(linkMarks(r)[1]!.label).toBe('auch: 1 Programm');
        expect(linkMarks({...r, programs: [{key: 'p', name: 'Flur'}, {key: 'q', name: 'Bad'}]})[1]!.label).toBe('auch: 2 Programme');
        expect(linkMarks(r)[1]!.title).toBe('Auch geschaltet von: Flur');
        expect(linkMarks(row(end('A:1'), end('B:1')))).toEqual([]);
    });
});

describe('config pending', () => {
    const sw = end('S:1', {device_name: 'Wandtaster'});
    const live = (pending: boolean) => ({
        'HmIP-RF/S': {interface: 'HmIP-RF', address: 'S', name: 'Taster Büro', pending, type: 'HMIP-WRC2', rx_mode: 4, channels: ['KEY_TRANSCEIVER'], maintenance_params: ['LOW_BAT', 'CONFIG_PENDING']},
    });
    it('names every device that waits, with what to do, and says when it took the data', () => {
        const r = row(sw, end('R:4'), {pending: true, pending_devices: ['S']});
        // before the devices were asked: what the list read
        expect(pendingMark(r)).toEqual({id: 'pending', label: 'wartet auf Gerät', kind: 'warn', title: 'Wandtaster: Das Gerät hat seine Konfiguration noch nicht übernommen.'});
        // asked: the battery key device wants a key pressed (the name the system gives wins)
        expect(pendingMark(r, live(true))!.title).toBe('Taster Büro: Drücken Sie eine Taste am Gerät; dann übernimmt es die Daten. Hilft das nicht, kurz die Systemtaste am Gerät drücken.');
        expect(pendingMark(r, live(false))).toEqual({id: 'pending', label: 'übertragen', kind: 'ok', title: 'Taster Büro: übertragen'});
        // a device without a name in the answer or the ends: its address
        expect(pendingMark(row(end('S:1'), end('R:4'), {pending_devices: ['S']}))!.title).toMatch(/^S: /);
        // a link only Logic waits for (its settings are not sent yet)
        expect(pendingMark(row(sw, end('R:4'), {pending: true}))!.label).toBe('wartet auf Gerät');
        expect(pendingMark(row(sw, end('R:4')))).toBeNull();
        expect(linkMarks(r, live(false)).map((m) => m.label)).toEqual(['übertragen']);
    });
    it('finds the devices of links and outputs', () => {
        expect(endDevices(row(sw, end('R:4')))).toEqual({S: 'Wandtaster'});
        expect(endsDevices([sw, end('S:2', {device_name: 'Wandtaster'}), end('R:4')])).toEqual({devices: ['S', 'R'], names: {S: 'Wandtaster'}});
        const o = {interface: 'HmIP-RF', id: 'A:1', device: 'A', device_name: 'Aktor', family: 'switch', combinable: true, channels: [
            {address: 'A:2', type: 'V', feeders: [{kind: 'link', sender: 'S:1'}, {kind: 'program', program: 'p'}, {kind: 'internal', sender: 'A:1'}]},
            {address: 'A:3', type: 'V', feeders: [{kind: 'link', sender: 'T:2'}, {kind: 'link', sender: 'S:2'}]},
        ]} as unknown as Output;
        expect(outputDevices(o)).toEqual(['A', 'S', 'T']);
        expect(outputNames(o)).toEqual({A: 'Aktor'});
        expect(outputNames({...o, device_name: undefined})).toEqual({});
    });
});

describe('the groups', () => {
    const rows = [
        row(end('S1:1', {name: 'Taster Flur', rooms: ['Flur']}), end('R:2', {name: 'Licht Flur', letter: 'A', output: 'R:1', rooms: ['Flur']})),
        row(end('S2:1', {name: 'Taster Bad'}), end('R:2', {name: 'Licht Flur', letter: 'A', output: 'R:1'})),
        row(end('R:5', {name: 'Taste'}), end('R:2', {name: 'Licht Flur', letter: 'A', output: 'R:1'}), {internal: true}),
        row(end('S3:1', {name: 'Kontakt'}), end('X:1', {name: 'Steckdose', output: 'X:1', single: true}), {interface: 'BidCos-RF'}),
        row(end('Z:45', {name: 'Zentrale 45', central: true}), end('X:1', {name: 'Steckdose', output: 'X:1', single: true}), {interface: 'BidCos-RF'}),
    ];
    const bySender = {...emptyLinksQuery(), group: 'sender' as const};
    it('groups by sender, hides the internal links and the central keys outside the expert view', () => {
        const g = linkGroups(rows, bySender, 'de');
        expect(g.map((x) => x.title)).toEqual(['Kontakt', 'Taster Bad', 'Taster Flur']);
        expect(linkGroups(rows, bySender, 'de', true)).toHaveLength(5);
    });
    it('is one group without a title when not grouped: by sender, then receiver', () => {
        const g = linkGroups(rows, emptyLinksQuery(), 'de', true);
        expect(g).toHaveLength(1);
        expect(g[0]!.title).toBe('');
        expect(g[0]!.rows.map((r) => endName(r.sender) + '>' + endName(r.receiver))).toEqual(['Kontakt>Steckdose', 'Taste>Licht Flur', 'Taster Bad>Licht Flur', 'Taster Flur>Licht Flur', 'Zentrale 45>Steckdose']);
    });
    it('makes the table lines: a heading per group with its links, or every link once', () => {
        const twoRooms = row(end('S1:1', {name: 'Taster', rooms: ['Flur', 'Bad']}), end('R:2', {name: 'Licht'}));
        const g = linkGroups([twoRooms], {...emptyLinksQuery(), group: 'room'}, 'de');
        const grouped = linkLines(g, true);
        expect(grouped.map((l) => [l.id, l.links?.length])).toEqual([['group:room:Bad', 1], ['group:room:Flur', 1]]);
        expect(grouped[0]!.links![0]!.id).toBe('room:Bad|HmIP-RF/S1:1/R:2');
        expect(linkLines(g, false).map((l) => l.id)).toEqual(['HmIP-RF/S1:1/R:2']);
    });
    it('groups by receiver, with the output of a combinable one', () => {
        const g = linkGroups(rows, {...emptyLinksQuery(), group: 'receiver'}, 'de');
        expect(g.map((x) => [x.title, x.rows.length, x.output?.id])).toEqual([
            ['Licht Flur', 2, 'R:1'],
            ['Steckdose', 1, undefined],
        ]);
        expect(g[0]!.rows.map((r) => r.sender.name)).toEqual(['Taster Bad', 'Taster Flur']);
    });
    it('groups by room, the ones without one last', () => {
        const g = linkGroups(rows, {...emptyLinksQuery(), group: 'room'}, 'de');
        expect(g.map((x) => x.title)).toEqual(['Flur', 'Ohne Raum']);
    });
    it('searches every word, narrows to a device and shows its own links there', () => {
        expect(linkGroups(rows, {...emptyLinksQuery(), q: 'taster bad'}, 'de').flatMap((g) => g.rows)).toHaveLength(1);
        expect(linkGroups(rows, {...emptyLinksQuery(), q: 'schalter'}, 'de').flatMap((g) => g.rows)).toHaveLength(3);
        expect(linkGroups(rows, {...emptyLinksQuery(), device: 'HmIP-RF/R'}, 'de').flatMap((g) => g.rows)).toHaveLength(3);
        expect(linkGroups(rows, {...emptyLinksQuery(), device: 'BidCos-RF/R'}, 'de')).toHaveLength(0);
        expect(linkGroups(rows, {...emptyLinksQuery(), device: 'S3'}, 'de').flatMap((g) => g.rows)).toHaveLength(1);
    });
});

describe('the output view', () => {
    it('writes rules and formula as the WebUI names them', () => {
        expect(ruleWord('LOGIC_ANDINVERS')).toBe('AND_INVERS');
        expect(ruleWord('LOGIC_INVERSMUL')).toBe('INVERS_MULTI');
        expect(ruleWord('LOGIC_INACTIVE')).toBe('inaktiv');
        expect(ruleWord(undefined)).toBe('?');
        expect(formula([{letter: 'A', rule: 'LOGIC_OR'}, {letter: 'B', rule: 'LOGIC_AND'}, {letter: 'C', rule: 'LOGIC_INACTIVE'}, {rule: 'LOGIC_OR'}])).toBe('(0 OR A) AND B');
    });
    it('says levels, times and durations', () => {
        expect(levelText(1, 'switch')).toBe('ein');
        expect(levelText(0, 'switch')).toBe('aus');
        expect(levelText(0.405, 'dimmer')).toBe('40.5 %');
        expect(levelText(undefined, 'dimmer')).toBe('–');
        expect(reportTime('2026-12-11T10:00:05Z', 'de')).toMatch(/^\d\d:00:05$/);
        expect(reportTime('nonsense', 'en')).toBe('');
        expect(reportTime(undefined, 'en')).toBe('');
        expect([durationText(90), durationText(1.5), durationText(300), durationText(7200), durationText(5400)]).toEqual(['90 s', '1.5 s', '5 min', '2 h', '90 min']);
    });
    it('says the week program entries', () => {
        expect(weekdaysText(127)).toBe('jeden Tag');
        expect(weekdaysText(62)).toBe('Mo–Fr');
        expect(weekdaysText(65)).toBe('Sa, So');
        expect(weekdaysText(2 + 8)).toBe('Mo, Mi');
        expect(weekEntryText({n: 1, weekdays: 62, hour: 6, minute: 30, level: 1, permanent: true, targets: 2}, 'switch')).toBe('Mo–Fr 06:30: ein');
        expect(weekEntryText({n: 2, weekdays: 65, condition: 'ASTRO', astro: 'SUNSET', astro_offset: 3, hour: 0, minute: 0, level: 0.4, duration: 300, targets: 1}, 'dimmer')).toBe('Sa, So Sonnenuntergang +30 min: 40 % für 5 min');
        expect(weekEntryText({n: 3, weekdays: 1, condition: 'EARLIEST_OF_FIXED_AND_ASTRO', astro: 'SUNRISE', astro_offset: -2, hour: 7, minute: 5, targets: 1}, 'dimmer')).toBe('So 07:05 / Sonnenaufgang −20 min: –');
    });
    it('says the feeders and the power-up action', () => {
        expect(feederText({kind: 'week'}, 'switch')).toBe('Wochenprogramm');
        expect(feederText({kind: 'week', week: {n: 1, weekdays: 127, hour: 23, minute: 0, level: 0, targets: 1}}, 'switch')).toBe('Wochenprogramm: jeden Tag 23:00: aus');
        expect(feederText({kind: 'program', program: 'p', name: 'Flur'}, 'switch')).toBe('Programm „Flur“');
        expect(feederText({kind: 'program', program: 'p'}, 'switch')).toBe('Programm „p“');
        expect(feederText({kind: 'link', sender: 'A:1', sender_name: 'Taster', summary: 'ein'}, 'switch')).toBe('Taster (ein)');
        expect(feederText({kind: 'internal', sender: 'A:1'}, 'switch')).toBe('A:1');
        expect(powerupText(undefined, 'switch')).toBe('–');
        expect(powerupText({jump: 'OFF'}, 'switch')).toBe('aus');
        expect(powerupText({jump: 'ON', on_level: 0.5}, 'dimmer')).toBe('ein 50 %');
        expect(powerupText({jump: 'ON', on_level: 1}, 'switch')).toBe('ein');
        expect(powerupText({jump: 'ONDELAY'}, 'switch')).toBe('Verzögerung');
        expect(powerupText({jump: 'RAMPON'}, 'dimmer')).toBe('RAMPON');
    });
});

describe('programChannels', () => {
    it('lists the channels a program writes', () => {
        expect(
            programChannels({
                rules: [
                    {then: [{kind: 'set', device: {interface: 'HmIP-RF', address: 'B:1', param: 'STATE'}}, {kind: 'variable', variable: 'x'}]},
                    {then: [{kind: 'channel', channel: 'HmIP-RF/A:1'}, {kind: 'set', device: {interface: 'HmIP-RF', address: 'B:1', param: 'ON_TIME'}}, {kind: 'channel'}]},
                ],
            }),
        ).toEqual(['HmIP-RF/A:1', 'HmIP-RF/B:1']);
    });
});

describe('conditions on a virtual channel', () => {
    it('lists the channels a program reads, and finds those that are A, B or C of an output', () => {
        const line = (address: string) => ({device: {interface: 'HmIP-RF', address, param: 'STATE'}, trigger: 'change'});
        const channels = conditionChannels({
            rules: [
                {when: {op: 'all', groups: [{op: 'all', lines: [line('X:3'), {variable: 'v', trigger: 'change'}]}]}, then: []},
                {when: {op: 'any', groups: [{op: 'any', lines: [line('X:1'), line('Y:1')]}]}, then: []},
                {then: []},
            ],
        } as never);
        expect(channels).toEqual(['HmIP-RF/X:1', 'HmIP-RF/X:3', 'HmIP-RF/Y:1']);
        const outputs = [
            {interface: 'HmIP-RF', id: 'X:1', family: 'switch', combinable: true, channels: ['X:2', 'X:3', 'X:4'], transmitter: 'X:1'},
            {interface: 'HmIP-RF', id: 'Y:2', family: 'switch', combinable: false, channels: ['Y:1'], transmitter: 'Y:0'},
        ];
        expect(Object.keys(virtualReads(channels, outputs))).toEqual(['HmIP-RF/X:3']);
        expect(virtualReads(channels, outputs)['HmIP-RF/X:3']!.transmitter).toBe('X:1');
        expect(virtualReads(['BidCos-RF/X:3'], outputs)).toEqual({});
    });
});

describe('FetchDataSource', () => {
    it('fetches each file once, from hdc/, and answers empty where there is none', async () => {
        const calls: string[] = [];
        const fetcher = vi.fn(async (url: string | URL | Request) => {
            const u = String(url);
            calls.push(u.slice(u.indexOf('hdc/')));
            if (u.endsWith('manifest.json')) return new Response('{"version":1}');
            if (u.endsWith('easymode-time-selectors.json')) return new Response('{"types":{"T":[]}}');
            if (u.endsWith('master-forms.json')) return new Response('{"byParamsetId":{"x":{"form":"f"}}}');
            if (u.endsWith('broken.json')) throw new Error('offline');
            return new Response('', {status: 404});
        }) as unknown as typeof fetch;
        const d = new FetchDataSource('hdc/', fetcher);
        expect(await d.manifest()).toEqual({version: 1});
        expect(await d.manifest()).toEqual({version: 1});
        expect(await d.receiverProfiles('SWITCH')).toBeUndefined();
        expect(await d.receiverTypeAliases()).toEqual({});
        expect(await d.masterMetadata()).toEqual({});
        expect(await d.optionPresets()).toEqual({});
        expect(await d.crossValidations()).toEqual([]);
        expect(await d.translations('de')).toBeUndefined();
        expect(await d.deviceIcons()).toEqual({});
        expect(await d.timeSelectors()).toEqual({T: []});
        expect(await d.masterForms()).toEqual({x: {form: 'f'}});
        expect(await d.overrides()).toEqual({});
        expect(await d.file('broken.json')).toBeUndefined();
        expect(calls.filter((c) => c === 'hdc/manifest.json')).toHaveLength(1);
        expect(calls).toContain('hdc/profiles/SWITCH.json');
        // the default fetch is the browser's
        expect(new FetchDataSource().base).toBe('hdc/');
    });
});
