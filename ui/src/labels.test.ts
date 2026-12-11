import {readFileSync} from 'node:fs';
import {addMessages, i18n} from 'occulite-ui/i18n';
import {beforeAll, describe, expect, it, vi} from 'vitest';

import type {Param} from './editor.js';
import {FetchDataSource} from './hdc-source.js';
import {ChannelLabels, channelLabels} from './labels.svelte.js';
import {MESSAGES} from './messages.js';

beforeAll(() => {
    addMessages(MESSAGES);
    i18n.language = 'en';
});

// homematic-device-config's own translations, as the daemon serves them (hdc/translations/<lang>.json)
const translation = (language: string) => JSON.parse(readFileSync(process.cwd() + `/node_modules/homematic-device-config/data/dist/translations/${language}.json`, 'utf8')) as unknown;
const blind: Param[] = [
    {id: 'LEVEL', type: 'FLOAT', read: true, write: true, min: 0, max: 1},
    {id: 'LEVEL_2', type: 'FLOAT', read: true, write: true, min: 0, max: 1},
    {id: 'STOP', type: 'ACTION', read: false, write: true},
];

function labels(missing = false) {
    const fetcher = vi.fn(async (url: RequestInfo | URL) => {
        const name = String(url).replace(/^.*hdc\//, '').replace(/\.json$/, '');
        return missing ? new Response('', {status: 404}) : new Response(JSON.stringify(translation(name.replace('translations/', ''))), {status: 200});
    });
    const asked: string[] = [];
    const fetchJSON = async <T,>(path: string): Promise<T> => {
        asked.push(decodeURIComponent(path));
        if (path.startsWith('api/v1/devices')) {
            return {devices: [
                {interface: 'HmIP-RF', address: 'S', type: 'HmIP-PS', channels: [{address: 'S:3', type: 'SWITCH_VIRTUAL_RECEIVER'}]},
                {interface: 'HmIP-RF', address: 'B', type: 'HmIP-BBL', channels: [{address: 'B:4', type: 'BLIND_VIRTUAL_RECEIVER'}]},
                {interface: 'HmIP-RF', address: 'T', type: 'HmIP-eTRV', channels: [{address: 'T:1', type: 'HEATING_CLIMATECONTROL_TRANSCEIVER'}]},
            ]} as T;
        }
        return {channels: {'HmIP-RF/B:4': blind}} as T;
    };
    return {l: new ChannelLabels(new FetchDataSource('hdc/', fetcher as typeof fetch), fetchJSON), asked, fetcher};
}

const settle = () => new Promise((r) => setTimeout(r, 0));

describe('the datapoints in words', () => {
    it('are empty until the answers are in, then say the labels', async () => {
        const {l, asked, fetcher} = labels();
        expect(l.param('HmIP-RF/S:3', 'STATE')).toBe('');
        l.want(['HmIP-RF/B:4', 'HmIP-RF/B:4', ''], 'en');
        l.want(['HmIP-RF/B:4'], 'en');
        await settle();
        await settle();
        expect(asked).toEqual(['api/v1/devices', 'api/v1/datapoints?channel=HmIP-RF/B:4']);
        expect(fetcher).toHaveBeenCalledTimes(2);
        expect(l.param('HmIP-RF/T:1', 'SET_POINT_TEMPERATURE')).toBe('Setpoint temperature');
        // the CCU names STATE only in its values ("Switching status: On")
        expect(l.param('HmIP-RF/S:3', 'STATE')).toBe('Switching status');
        expect(l.value('HmIP-RF/S:3', 'STATE', true)).toBe('On');
        expect(l.param('HmIP-RF/S:3', 'NO_SUCH_THING')).toBe('');
        expect(l.value('HmIP-RF/S:3', 'NO_SUCH_THING', 'X')).toBe('');
        expect(l.value('HmIP-RF/S:3', 'LEVEL', 0.5)).toBe('');
        // "Boost mode ON" is no value's word: the value stays as it is
        expect(l.value('HmIP-RF/T:1', 'BOOST_MODE', true)).toBe('');
        expect(l.param('HmIP-RF/T:1', 'BOOST_MODE')).toBe('Boost function');
        expect(l.value('HmIP-RF/T:1', 'WINDOW_STATE', 'OPEN')).toBe('Window opened');
        expect(l.value('HmIP-RF/S:3', 'LEVEL', '')).toBe('');
        expect(l.channelType('SWITCH_VIRTUAL_RECEIVER')).toBe('Switch actuator');
        expect(l.channelType('NO_SUCH_TYPE')).toBe('');
        expect(l.values('HmIP-RF/B:4', [{param: 'LEVEL', value: 0.5}, {param: 'LEVEL_2', value: 0.25}])).toBe('Height 50 %, Slats 25 %');
        expect(l.values('HmIP-RF/S:3', [{param: 'STATE', value: true}])).toBe('');
    });
    it('in German, and again in the language the page switches to', async () => {
        const {l, fetcher} = labels();
        l.want([], 'de');
        await settle();
        expect(l.param('HmIP-RF/T:1', 'SET_POINT_TEMPERATURE')).toBe('Solltemperatur');
        expect(l.value('HmIP-RF/S:3', 'STATE', false)).toBe('Aus');
        l.want([], 'de');
        expect(fetcher).toHaveBeenCalledTimes(2);
        l.want([], 'en');
        await settle();
        expect(l.param('HmIP-RF/T:1', 'SET_POINT_TEMPERATURE')).toBe('Setpoint temperature');
    });
    it('a language switched again before its answer came keeps the newer one', async () => {
        const {l} = labels();
        l.want([], 'de');
        l.want([], 'en');
        await settle();
        await settle();
        expect(l.param('HmIP-RF/T:1', 'SET_POINT_TEMPERATURE')).toBe('Setpoint temperature');
    });
    it('without the data: the names stay as they are', async () => {
        const {l} = labels(true);
        l.want(['HmIP-RF/B:4']);
        await settle();
        expect(l.param('HmIP-RF/T:1', 'SET_POINT_TEMPERATURE')).toBe('');
        expect(l.value('HmIP-RF/S:3', 'STATE', true)).toBe('');
        expect(l.channelType('SWITCH_VIRTUAL_RECEIVER')).toBe('');
    });
    it('the page has one set', () => {
        expect(channelLabels).toBeInstanceOf(ChannelLabels);
    });
});

describe('the datapoints in words, when the system does not answer', () => {
    it('stay names', async () => {
        const l = new ChannelLabels(new FetchDataSource('hdc/', (async () => new Response('', {status: 500})) as typeof fetch), () => Promise.reject(new Error('down')));
        l.want(['HmIP-RF/B:4'], 'en');
        await settle();
        expect(l.values('HmIP-RF/B:4', [{param: 'LEVEL', value: 0.5}])).toBe('');
        expect(l.types).toEqual({});
    });
});
