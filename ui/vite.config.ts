import {mkdirSync, readdirSync, readFileSync, writeFileSync} from 'node:fs';
import {createRequire} from 'node:module';
import {dirname, join, relative} from 'node:path';
import {gzipSync} from 'node:zlib';
import {svelte} from '@sveltejs/vite-plugin-svelte';
import type {Plugin} from 'vite';
import {defineConfig} from 'vitest/config';

/**
 * The device-configuration data of homematic-device-config (profiles, MASTER forms, translations)
 * goes into dist/hdc/ as one gzip file per JSON file: the daemon serves it gzipped at /hdc/<file>
 * and reads it itself (the direct links' read model), and the page fetches only what a view needs,
 * so none of it is in the page's bundle. The device icons and the Turkish texts are left out.
 */
function deviceData(): Plugin {
    let outDir = 'dist';
    return {
        name: 'hdc-data',
        apply: 'build',
        configResolved(config) {
            outDir = config.build.outDir;
        },
        closeBundle() {
            const root = join(dirname(createRequire(import.meta.url).resolve('homematic-device-config/package.json')), 'data', 'dist');
            const walk = (dir: string): string[] =>
                readdirSync(dir, {withFileTypes: true}).flatMap((e) => (e.isDirectory() ? walk(join(dir, e.name)) : [join(dir, e.name)]));
            for (const file of walk(root)) {
                const name = relative(root, file).split('\\').join('/');
                if (!name.endsWith('.json') || name.startsWith('icons/') || name === 'translations/tr.json') {
                    continue;
                }
                const target = join(outDir, 'hdc', `${name}.gz`);
                mkdirSync(dirname(target), {recursive: true});
                writeFileSync(target, gzipSync(readFileSync(file), {level: 9}));
            }
        },
    };
}

// The page is served by the addon's Go backend at /addons/logic/, so every asset URL is relative.
export default defineConfig({
    base: './',
    plugins: [svelte(), deviceData()],
    resolve: {dedupe: ['svelte']},
    build: {
        outDir: 'dist',
        emptyOutDir: true,
        target: 'es2022',
        sourcemap: false,
    },
    server: {
        // development against a backend started with -no-session-check -port 8301
        proxy: {'/addons/logic/api': 'http://127.0.0.1:8301'},
    },
    test: {
        environment: 'jsdom',
        include: ['src/**/*.test.ts'],
        // the page's logic lives in the .ts modules and is held to a floor here; the components are
        // covered by the Playwright specs
        coverage: {
            provider: 'v8',
            include: ['src/**/*.ts'],
            exclude: ['src/**/*.test.ts', 'src/main.ts', 'src/messages.ts'],
            thresholds: {lines: 90, functions: 90, branches: 85, statements: 90},
        },
    },
});
