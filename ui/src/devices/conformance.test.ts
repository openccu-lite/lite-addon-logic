// homematic-device-config's conformance corpus against the page's own data source: the
// FetchDataSource of src/hdc-source.ts, reading the files the build serves at hdc/ from the
// installed package, as the page fetches them. A case that answers differently here than in the
// package's CI means the page serves the data differently, or pins another version than it thinks
// (homematic-device-config fixtures/README.md).
//
// The devices area runs the MASTER simple views and the virtual channels here; the direct-link
// cases (links, apply, real-links) are held to the daemon's Go port (internal/links, internal/hdc).
import {readdirSync, readFileSync} from 'node:fs';
import {createRequire} from 'node:module';
import {dirname, join} from 'node:path';

import {conformanceResult, type ConformanceDescriptions, type ConformanceFile} from 'homematic-device-config/engine';
import {describe, expect, it, vi} from 'vitest';

import {FetchDataSource} from '../hdc-source.js';

const pkg = dirname(createRequire(import.meta.url).resolve('homematic-device-config/package.json'));
const read = (path: string): unknown => JSON.parse(readFileSync(join(pkg, path), 'utf8'));
const corpus = read('fixtures/descriptions.json') as ConformanceDescriptions;

const RUN = ['master.json', 'virtual.json'];
const LOGIC = ['links.json', 'apply.json', 'real-links.json']; // the daemon's Go tests

/** The page's fetch of hdc/<file>: the file as the build serves it, 404 for one it does not. */
const served: string[] = [];
const fetcher = vi.fn(async (url: string | URL | Request) => {
    const file = decodeURIComponent(new URL(String(url), 'http://x/').pathname).split('/hdc/')[1] ?? '';
    served.push(file);
    try {
        return new Response(readFileSync(join(pkg, 'data', 'dist', file)), {status: 200});
    } catch {
        return new Response('not found', {status: 404});
    }
}) as unknown as typeof fetch;

describe("homematic-device-config's conformance corpus", () => {
    it('has no case file that is run nowhere', () => {
        const files = readdirSync(join(pkg, 'fixtures', 'cases')).filter((f) => f.endsWith('.json'));
        expect(files.sort()).toEqual([...RUN, ...LOGIC].sort());
    });

    for (const name of RUN) {
        it(`answers every case of ${name} as the package does`, async () => {
            const source = new FetchDataSource('hdc/', fetcher);
            const {cases} = read(`fixtures/cases/${name}`) as ConformanceFile;
            expect(cases.length).toBeGreaterThan(50);
            const wrong: string[] = [];
            for (const entry of cases) {
                const got = await conformanceResult(entry, source, corpus);
                // the expected answer is JSON: compare as JSON (an undefined member is not there)
                if (JSON.stringify(got) !== JSON.stringify(entry.expect)) {
                    try {
                        expect(JSON.parse(JSON.stringify(got))).toEqual(entry.expect);
                    } catch {
                        wrong.push(entry.id);
                    }
                }
            }
            expect(wrong).toEqual([]);
        }, 120_000);
    }

    it('reads the files through the page', () => {
        expect(served.some((f) => f === 'master-metadata.json' || f.startsWith('translations/'))).toBe(true);
    });
});
