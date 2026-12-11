import {mkdirSync, mkdtempSync, writeFileSync} from 'node:fs';
import {tmpdir} from 'node:os';
import {join} from 'node:path';

import {describe, expect, it} from 'vitest';

import {notices, packageRoot} from './notices.js';

describe('the third-party notices', () => {
    it("finds a module's package, scoped or not, nested or not", () => {
        expect(packageRoot('/a/node_modules/svelte/src/internal/client/index.js')).toBe('/a/node_modules/svelte');
        expect(packageRoot('/a/node_modules/@scope/pkg/dist/x.js')).toBe('/a/node_modules/@scope/pkg');
        expect(packageRoot('/a/node_modules/x/node_modules/y/i.js?commonjs')).toBe('/a/node_modules/x/node_modules/y');
        expect(packageRoot('\0/a/node_modules/z/i.js')).toBe('/a/node_modules/z');
        expect(packageRoot('/a/src/App.svelte')).toBeUndefined();
        expect(packageRoot('/a/node_modules/')).toBeUndefined();
    });

    it('names each bundled package once with its licence files, sorted, without the page itself', () => {
        const dir = mkdtempSync(join(tmpdir(), 'notices-'));
        const pkg = (name: string, json: object, files: Record<string, string> = {}) => {
            const root = join(dir, 'node_modules', name);
            mkdirSync(join(root, 'dist'), {recursive: true});
            writeFileSync(join(root, 'package.json'), JSON.stringify({name, ...json}));
            for (const [f, text] of Object.entries(files)) writeFileSync(join(root, f), text);
            return join(root, 'dist', 'index.js');
        };
        const jsqr = pkg(
            'jsqr',
            {version: '1.4.0', license: 'Apache-2.0', repository: {url: 'git+https://github.com/cozmo/jsQR.git'}},
            {
                LICENSE: 'Apache License\nVersion 2.0',
                'README.md': 'not a notice',
            },
        );
        const hdc = pkg(
            'homematic-device-config',
            {version: '0.1.0', license: 'SEE LICENSE IN NOTICE.md'},
            {
                LICENSE: 'MIT (code)',
                'NOTICE.md': 'HMSL 2.0 (data)',
            },
        );
        const bare = pkg('@x/bare', {version: '2.0.0', homepage: 'https://example.org'});
        const self = pkg('lite-addon-logic-ui', {version: '0.0.0'}, {LICENSE: 'own'});
        mkdirSync(join(dir, 'node_modules', 'nameless'));
        writeFileSync(join(dir, 'node_modules', 'nameless', 'package.json'), '{}');
        const text = notices(
            [
                jsqr,
                jsqr,
                hdc,
                bare,
                self,
                join(dir, 'node_modules', 'nameless', 'i.js'),
                join(dir, 'node_modules', 'gone', 'i.js'),
                '/src/x.ts',
            ],
            ['lite-addon-logic-ui'],
        );
        const heads = [...text.matchAll(/^={78}\n(\S+) /gm)].map((m) => m[1]);
        expect(heads).toEqual(['@x/bare', 'homematic-device-config', 'jsqr']);
        expect(text).toContain('License: Apache-2.0\nSource: https://github.com/cozmo/jsQR');
        expect(text).toContain('--- LICENSE\n\nApache License\nVersion 2.0');
        expect(text).toContain('--- NOTICE.md\n\nHMSL 2.0 (data)');
        expect(text).not.toContain('not a notice');
        expect(text).not.toContain('own');
        expect(text).toContain(
            '@x/bare 2.0.0\nLicense: UNKNOWN\nSource: https://example.org\n\n(the package ships no licence file',
        );
    });
});
