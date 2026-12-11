import {afterEach, describe, expect, it} from 'vitest';

import {isSaveKey, isSearchKey, overlayOpen, typing} from './keys.js';

const key = (k: string, target: EventTarget | null, mods: KeyboardEventInit = {}) => {
    const e = new KeyboardEvent('keydown', {key: k, ...mods});
    Object.defineProperty(e, 'target', {value: target});
    return e;
};

afterEach(() => {
    document.body.innerHTML = '';
});

describe('the keyboard', () => {
    it('knows when the user types into a field', () => {
        document.body.innerHTML =
            '<input id="i"><textarea id="t"></textarea><select id="s"></select><div contenteditable="true"><b id="b">x</b></div><a id="a" href="#">a</a>';
        for (const id of ['i', 't', 's', 'b']) expect(typing(document.getElementById(id)), id).toBe(true);
        expect(typing(document.getElementById('a'))).toBe(false);
        expect(typing(document.body)).toBe(false);
        expect(typing(null)).toBe(false);
        expect(typing(window)).toBe(false);
        const editable = document.createElement('div');
        Object.defineProperty(editable, 'isContentEditable', {value: true});
        expect(typing(editable)).toBe(true);
    });

    it('knows when a dialog or a menu is open', () => {
        expect(overlayOpen()).toBe(false);
        document.body.innerHTML = '<dialog open></dialog>';
        expect(overlayOpen()).toBe(true);
        document.body.innerHTML = '<dialog></dialog><div role="menu"></div>';
        expect(overlayOpen()).toBe(true);
        document.body.innerHTML = '<dialog></dialog>';
        expect(overlayOpen()).toBe(false);
    });

    it('takes "/" for the search only outside a field and with nothing open', () => {
        document.body.innerHTML = '<input id="i"><a id="a" href="#">a</a>';
        const a = document.getElementById('a');
        expect(isSearchKey(key('/', a))).toBe(true);
        expect(isSearchKey(key('/', document.getElementById('i')))).toBe(false);
        expect(isSearchKey(key('/', a, {ctrlKey: true}))).toBe(false);
        expect(isSearchKey(key('/', a, {metaKey: true}))).toBe(false);
        expect(isSearchKey(key('/', a, {altKey: true}))).toBe(false);
        expect(isSearchKey(key('7', a))).toBe(false);
        document.body.insertAdjacentHTML('beforeend', '<div role="dialog"></div>');
        expect(isSearchKey(key('/', a))).toBe(false);
    });

    it('takes Ctrl+S and Cmd+S for "Übernehmen"', () => {
        expect(isSaveKey(key('s', null, {ctrlKey: true}))).toBe(true);
        expect(isSaveKey(key('S', null, {metaKey: true}))).toBe(true);
        expect(isSaveKey(key('s', null))).toBe(false);
        expect(isSaveKey(key('s', null, {ctrlKey: true, altKey: true}))).toBe(false);
        expect(isSaveKey(key('d', null, {ctrlKey: true}))).toBe(false);
    });
});
