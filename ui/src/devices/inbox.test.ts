import {describe, expect, it} from 'vitest';

import {channelPlaceholder, inboxOf, itemOf, LIKE_DEVICE, nameOf, overwritable, shownPath} from './inbox.js';
import type {Device} from './model.js';

const dev = (over: Partial<Device>): Device => ({
    id: 'HmIP-RF/W1',
    interface: 'HmIP-RF',
    address: 'W1',
    type: 'HMIP-WRC2',
    name: '',
    new: true,
    firmware: '1.0',
    update: false,
    rooms: [],
    functions: [],
    messages: [],
    channels: 3,
    channel_list: [
        {address: 'W1:1', index: 1, name: '', rooms: [], functions: []},
        {address: 'W1:2', index: 2, name: 'Mein Taster', rooms: ['room/flur'], functions: []},
    ],
    ...over,
});

describe('the Posteingang', () => {
    it('holds the new devices of the normal list', () => {
        const list = [
            dev({}),
            dev({id: 'x', name: 'Named'}),
            dev({id: 'g', group: true}),
            dev({id: 'f', foreign: true}),
            dev({id: 's', stale: true}),
            // (there when the addon was installed: no name, and still not the inbox's)
            dev({id: 'old', new: false}),
        ];
        expect(inboxOf(list).map((d) => d.id)).toEqual(['HmIP-RF/W1']);
    });

    it('names a device by what was typed, else by the name it shows', () => {
        expect(nameOf(dev({}), undefined)).toBe('HMIP-WRC2 W1');
        expect(nameOf(dev({}), {name: '  '})).toBe('HMIP-WRC2 W1');
        expect(nameOf(dev({}), {name: ' Taster '})).toBe('Taster');
    });

    it('shows a picked room, else the one room a device has', () => {
        expect(shownPath(undefined, ['room/a'])).toBe('room/a');
        expect(shownPath(undefined, ['room/a', 'room/b'])).toBe('');
        expect(shownPath(undefined, [])).toBe('');
        expect(shownPath('', ['room/a'])).toBe('');
    });

    it('shows the name a channel will get', () => {
        const d = dev({});
        expect(channelPlaceholder(d, undefined, 1)).toBe('HMIP-WRC2 W1:1');
        expect(channelPlaceholder(d, {name: 'Taster'}, 1)).toBe('Taster:1');
        // a channel with a name of its own keeps it
        expect(channelPlaceholder(d, {name: 'Taster'}, 2)).toBe('Mein Taster');
        // without inheritance: its own name, else the WebUI's default
        expect(channelPlaceholder(d, {name: 'Taster', inherit: false}, 1)).toBe('HMIP-WRC2 W1:1');
        expect(channelPlaceholder(d, {inherit: false}, 2)).toBe('Mein Taster');
        expect(channelPlaceholder(d, {inherit: false}, 9)).toBe('HMIP-WRC2 W1:9');
    });

    it('knows which channel names inheritance replaces', () => {
        const d = dev({name: 'Alt'});
        expect(overwritable(d, '', 1)).toBe(true);
        expect(overwritable(d, 'HMIP-WRC2 W1:1', 1)).toBe(true);
        expect(overwritable(d, 'W1:1', 1)).toBe(true);
        expect(overwritable(d, 'Alt:1', 1)).toBe(true);
        expect(overwritable(d, 'Alt:2', 1)).toBe(false);
        expect(overwritable(dev({}), ':1', 1)).toBe(false);
    });

    it('writes the request of a device', () => {
        expect(itemOf(dev({}), undefined)).toEqual({
            id: 'HmIP-RF/W1',
            name: '',
            room: null,
            function: null,
            inherit: true,
            channels: {},
        });
        expect(
            itemOf(dev({}), {
                name: ' Taster ',
                room: 'room/bad',
                func: '',
                inherit: false,
                channels: {
                    1: {name: ' Oben ', room: LIKE_DEVICE},
                    2: {func: 'function/licht'},
                    3: {name: ' ', room: LIKE_DEVICE},
                },
            }),
        ).toEqual({
            id: 'HmIP-RF/W1',
            name: 'Taster',
            room: 'room/bad',
            function: '',
            inherit: false,
            channels: {
                1: {name: 'Oben', room: null, function: null},
                2: {name: '', room: null, function: 'function/licht'},
            },
        });
    });
});
