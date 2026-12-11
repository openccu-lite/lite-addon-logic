// The third-party notices of the page (build time only, vite.config.ts): every npm package one of
// whose files ended up in the bundle, with its name, version, licence and the licence and notice
// files it ships (LICENSE, NOTICE, THIRD_PARTY_NOTICES, ...), in one text file. homematic-device-
// config's NOTICE.md (beside the data in hdc/) covers the WebUI's data the page ships. scripts/build.sh puts
// the daemon's Go modules in front and ships the whole as THIRD_PARTY_NOTICES in the package.

import {existsSync, readdirSync, readFileSync} from 'node:fs';
import {join, sep} from 'node:path';

/** The package root of a bundled module's file: the directory after the last node_modules/ (with its @scope). */
export function packageRoot(file: string): string | undefined {
    const path = file.replace(/^\0/, '').split('?')[0]!.split('/').join(sep);
    const marker = `${sep}node_modules${sep}`;
    const i = path.lastIndexOf(marker);
    if (i < 0) return undefined;
    const rest = path.slice(i + marker.length).split(sep);
    const parts = rest[0]?.startsWith('@') ? rest.slice(0, 2) : rest.slice(0, 1);
    if (parts.length === 0 || parts.some((p) => !p)) return undefined;
    return path.slice(0, i + marker.length) + parts.join(sep);
}

const NOTICE_FILE = /^(licen[cs]e|copying|notice|third[_-]party[_-]notices)(\.(md|txt|markdown))?$/i;

interface Pkg {
    name: string;
    version: string;
    license: string;
    homepage: string;
    files: {name: string; text: string}[];
}

function readPackage(root: string): Pkg | undefined {
    const file = join(root, 'package.json');
    if (!existsSync(file)) return undefined;
    const p = JSON.parse(readFileSync(file, 'utf8')) as {
        name?: string;
        version?: string;
        license?: string;
        homepage?: string;
        repository?: string | {url?: string};
    };
    if (!p.name) return undefined;
    const repo = typeof p.repository === 'string' ? p.repository : (p.repository?.url ?? '');
    const files = readdirSync(root)
        .filter((f) => NOTICE_FILE.test(f))
        .sort()
        .map((f) => ({name: f, text: readFileSync(join(root, f), 'utf8').trim()}));
    return {
        name: p.name,
        version: p.version ?? '',
        license: p.license ?? 'UNKNOWN',
        homepage: p.homepage ?? repo.replace(/^git\+/, '').replace(/\.git$/, ''),
        files,
    };
}

/** The notices of the packages the bundled files belong to, sorted by name; `exclude` names packages to leave out (the page itself). */
export function notices(files: Iterable<string>, exclude: readonly string[] = []): string {
    const roots = new Set<string>();
    for (const f of files) {
        const root = packageRoot(f);
        if (root) roots.add(root);
    }
    const pkgs = new Map<string, Pkg>();
    for (const root of roots) {
        const p = readPackage(root);
        if (p && !exclude.includes(p.name)) pkgs.set(`${p.name}@${p.version}`, p);
    }
    const out: string[] = [];
    for (const key of [...pkgs.keys()].sort()) {
        const p = pkgs.get(key)!;
        out.push('='.repeat(78), `${p.name} ${p.version}`, `License: ${p.license}`);
        if (p.homepage) out.push(`Source: ${p.homepage}`);
        for (const f of p.files) out.push('', `--- ${f.name}`, '', f.text);
        if (p.files.length === 0) out.push('', '(the package ships no licence file; its licence is named above)');
        out.push('');
    }
    return out.join('\n');
}
