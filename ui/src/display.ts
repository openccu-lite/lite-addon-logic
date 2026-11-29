// The display composer's own logic, for every kind of display the "Display" activity knows: the
// HmIP-WRCD (five lines with text, icon, alignment and colours, a signal tone; its CCU text in
// COMBINED_PARAMETER) and the displays that take the CCU's string of bytes in SUBMIT - the
// HM-Dis-WM55 (six lines with a colour), the HM-Dis-EP-WM55 (three lines, a signal tone and a
// flash), the HB-DIS-EP-42BW (ten lines) and the HB-DIS-EP-75BW (its command as it is). Here:
// which kind a channel is, the lines as the form edits them and as the file stores them, what is
// wrong with them, how the preview shows them, and how a CCU program's finished text for such a
// channel is read back into lines. internal/model/display.go is the same on the daemon's side.
import {t} from 'occulite-ui/i18n';

import type {Env, Param} from './editor.js';
import type {Display, DisplayLine} from './model.js';

/** A kind of display: '' is the HmIP-WRCD, the others are named after their device type. */
export type DisplayKind = '' | 'HM-Dis-WM55' | 'HM-Dis-EP-WM55' | 'HB-DIS-EP-42BW' | 'HB-DIS-EP-75BW';
export const DISPLAY_KINDS: DisplayKind[] = ['', 'HM-Dis-WM55', 'HM-Dis-EP-WM55', 'HB-DIS-EP-42BW', 'HB-DIS-EP-75BW'];

export const DISPLAY_LINES = 5;
/** How many characters of a line the HmIP-WRCD shows. */
export const DISPLAY_WIDTH = 16;
const MAX_STORED = 64;
const MAX_RAW = 4096;

/** The HmIP-WRCD's icons and signal tones, in the order of the device's own description. */
export const DISPLAY_ICONS = [
    'NO_ICON', 'LAMP_OFF', 'LAMP_ON', 'PADLOCK_OPEN', 'PADLOCK_CLOSED', 'ERROR', 'EVERYTHING_OKAY', 'INFORMATION', 'NEW_MESSAGE', 'SERVICE_MESSAGE',
    'SUN', 'MOON', 'WIND', 'CLOUD', 'THUNDERSTORM', 'DRIZZLE', 'CLOUD_AND_MOOON', 'RAIN', 'SNOW', 'CLOUD_AND_SUN', 'CLOUD_SUN_AND_RAIN', 'SNOWFLAKE', 'RAINDROP', 'FLAME',
    'WINDOW_OPEN', 'SHUTTERS', 'ECO', 'PROTECTION_DEACTIVATED', 'EXTERNAL_PROTECTION', 'INTERNAL_PROTECTION', 'BELL', 'CLOCK',
];
export const DISPLAY_SOUNDS = ['LOW_BATTERY', 'DISARMED', 'INTERNALLY_ARMED', 'EXTERNALLY_ARMED', 'DELAYED_INTERNALLY_ARMED', 'DELAYED_EXTERNALLY_ARMED', 'EVENT', 'ERROR'];
export const DISPLAY_INTERVALS = [5, 10, 15, 20, 25, 30, 35, 40, 45, 50, 55, 60, 65, 70, 75, 80];

// The lists of the displays that take SUBMIT, in the order of the CCU's own dialogs: an entry is
// sent as 0x80 plus its index. The first nine icons are the HmIP-WRCD's first nine pictures.
const SUBMIT_ICONS = DISPLAY_ICONS.slice(1, 10);
export const WM55_ICONS = [...SUBMIT_ICONS, 'SIGNAL_GREEN', 'SIGNAL_YELLOW', 'SIGNAL_RED'];
export const HB42_ICONS = [...SUBMIT_ICONS, 'GARAGE', 'SHUTTER', 'SHUTTER_UP', 'SHUTTER_DOWN', 'UP', 'DOWN', 'FROST', 'WARNING', 'FAULT',
    'BELL', 'CALENDAR', 'THERMOMETER', 'BATTERY', 'RADIATOR_HORIZONTAL', 'RADIATOR_VERTICAL', 'BATHTUB', 'WATER_TAP', 'SPRINKLER'];
export const WM55_COLORS = ['WHITE', 'RED', 'ORANGE', 'YELLOW', 'GREEN', 'BLUE'];
/** The HM-Dis-EP-WM55's signal tones with the byte each is sent as (none: 0xC0), and its flashes (from 0xF1; none: 0xF0). */
export const EP_SOUNDS = ['LONG', 'LONG_LONG', 'LONG_SHORT', 'LONG_SHORT_SHORT', 'SHORT', 'SHORT_SHORT'];
const EP_SOUND_BYTES: Record<string, number> = {LONG: 0xc6, LONG_LONG: 0xc1, LONG_SHORT: 0xc2, LONG_SHORT_SHORT: 0xc3, SHORT: 0xc4, SHORT_SHORT: 0xc5};
export const EP_FLASHES = ['RED', 'GREEN', 'ORANGE'];

/** What a kind of display offers, as the CCU's dialog for it does. */
export interface DisplaySpec {
    lines: number;
    /** How many characters of a line it shows. */
    width: number;
    /** How many texts the device keeps in its settings (a line shows one by number). */
    presets: number;
    icons: string[];
    /** A line's text colours; the HmIP-WRCD's are black and white with a background and an alignment. */
    colors: string[];
    wrcd: boolean;
    sounds: string[];
    intervals: number[];
    flash: boolean;
    /** The command is typed as the CCU's string of bytes. */
    raw: boolean;
    /** The datapoint the command goes to. */
    param: string;
    /** The byte that stands for ß. */
    sz: number;
}

const steps = (from: number, to: number, by: number) => Array.from({length: (to - from) / by + 1}, (_, i) => from + i * by);
const submit = {colors: [] as string[], wrcd: false, sounds: [] as string[], intervals: [] as number[], flash: false, raw: false, param: 'SUBMIT', sz: 0x5f};

export const SPECS: Record<DisplayKind, DisplaySpec> = {
    '': {lines: 5, width: 16, presets: 0, icons: DISPLAY_ICONS.slice(1), colors: ['WHITE', 'BLACK'], wrcd: true, sounds: DISPLAY_SOUNDS, intervals: DISPLAY_INTERVALS, flash: false, raw: false, param: 'COMBINED_PARAMETER', sz: 0},
    'HM-Dis-WM55': {...submit, lines: 6, width: 12, presets: 20, icons: WM55_ICONS, colors: WM55_COLORS},
    'HM-Dis-EP-WM55': {...submit, lines: 3, width: 12, presets: 10, icons: SUBMIT_ICONS, sounds: EP_SOUNDS, intervals: steps(10, 160, 10), flash: true},
    'HB-DIS-EP-42BW': {...submit, lines: 10, width: 16, presets: 20, icons: HB42_ICONS, sz: 0x7e},
    'HB-DIS-EP-75BW': {...submit, lines: 0, width: 0, presets: 0, icons: [], raw: true},
};

const BY_DEVICE: Record<string, DisplayKind> = {
    'HM-Dis-WM55': 'HM-Dis-WM55',
    'HM-Dis-EP-WM55': 'HM-Dis-EP-WM55',
    'HB-DIS-EP-42BW': 'HB-DIS-EP-42BW',
    'HB-DIS-EP-42BW-MAINS': 'HB-DIS-EP-42BW',
    'HB-DIS-EP-75BW': 'HB-DIS-EP-75BW',
    'HB-DIS-EP-75BW-MAINS': 'HB-DIS-EP-75BW',
};

/**
 * The kind of display a channel is, by its device's type, its channel type and - when the system
 * described it - its datapoints: it must take the command's datapoint. undefined: no display.
 */
export function displayKind(deviceType: string | undefined, channelType: string | undefined, params: Param[] | undefined): DisplayKind | undefined {
    const kind = channelType === 'ACOUSTIC_DISPLAY_RECEIVER' ? '' : BY_DEVICE[deviceType ?? ''];
    if (kind === undefined) return undefined;
    if (!params) return kind === '' || channelType === 'KEY' ? kind : undefined;
    return params.some((p) => p.id === SPECS[kind].param && p.write) ? kind : undefined;
}

/** What the preview draws for an icon: a sign that comes close, not the device's own picture. */
export const ICON_GLYPHS: Record<string, string> = {
    LAMP_OFF: '○', LAMP_ON: '💡', PADLOCK_OPEN: '🔓', PADLOCK_CLOSED: '🔒', ERROR: '✖', EVERYTHING_OKAY: '✔', INFORMATION: 'ℹ', NEW_MESSAGE: '✉', SERVICE_MESSAGE: '🔧',
    SUN: '☀', MOON: '☾', WIND: '≋', CLOUD: '☁', THUNDERSTORM: '⛈', DRIZZLE: '🌦', CLOUD_AND_MOOON: '☁☾', RAIN: '🌧', SNOW: '🌨', CLOUD_AND_SUN: '⛅', CLOUD_SUN_AND_RAIN: '🌦',
    SNOWFLAKE: '❄', RAINDROP: '💧', FLAME: '🔥', WINDOW_OPEN: '🪟', SHUTTERS: '▤', ECO: '🍃', PROTECTION_DEACTIVATED: '⛨', EXTERNAL_PROTECTION: '🛡', INTERNAL_PROTECTION: '🏠', BELL: '🔔', CLOCK: '🕒',
    SIGNAL_GREEN: '🟢', SIGNAL_YELLOW: '🟡', SIGNAL_RED: '🔴',
    GARAGE: '🚗', SHUTTER: '▤', SHUTTER_UP: '⤒', SHUTTER_DOWN: '⤓', UP: '▲', DOWN: '▼', FROST: '❄', WARNING: '⚠', FAULT: '⛔',
    CALENDAR: '📅', THERMOMETER: '🌡', BATTERY: '🔋', RADIATOR_HORIZONTAL: '♨', RADIATOR_VERTICAL: '♨', BATHTUB: '🛁', WATER_TAP: '🚰', SPRINKLER: '💦',
};

/** What an HM-Dis-WM55's colour looks like in the preview. */
export const COLOR_SWATCHES: Record<string, string> = {WHITE: '#f4f4ee', RED: '#ff5a4f', ORANGE: '#ffa53d', YELLOW: '#ffe14d', GREEN: '#5ad16a', BLUE: '#5aa9ff'};

/** A line as the form has it: every field set, the defaults spelled out. */
export interface LineForm {
    text: string;
    /** A text the device keeps, by its number; 0: the line's own text. */
    preset: number;
    /** '' for none. */
    icon: string;
    align: string;
    color: string;
    background: string;
}

export interface DisplayForm {
    kind: DisplayKind;
    /** As many as the kind of display has. */
    lines: LineForm[];
    /** '' for none. */
    sound: string;
    repetitions: number;
    interval: number;
    /** '' for none. */
    flash: string;
    /** The HB-DIS-EP-75BW's command. */
    raw: string;
}

const kindOf = (k: string | undefined): DisplayKind => (DISPLAY_KINDS.includes(k as DisplayKind) ? (k as DisplayKind) : '');
const defaultColor = (s: DisplaySpec) => (s.wrcd ? 'BLACK' : (s.colors[0] ?? ''));
const newLine = (s: DisplaySpec): LineForm => ({text: '', preset: 0, icon: '', align: 'CENTER', color: defaultColor(s), background: 'WHITE'});

export function displayForm(d: Display | undefined, kind?: DisplayKind): DisplayForm {
    const k = kind ?? kindOf(d?.kind);
    const s = SPECS[k];
    const lines = Array.from({length: s.lines}, (_, i) => {
        const l = d?.lines?.[i];
        return l ? {text: l.text ?? '', preset: l.preset ?? 0, icon: l.icon ?? '', align: l.align || 'CENTER', color: l.color || defaultColor(s), background: l.background || 'WHITE'} : newLine(s);
    });
    return {kind: k, lines, sound: d?.sound ?? '', repetitions: d?.repetitions ?? 0, interval: d?.interval || (s.intervals[0] ?? 5), flash: d?.flash ?? '', raw: d?.raw ?? ''};
}

/** The form of another kind of display, with the texts, kept texts and icons it can take carried over. */
export function displayFormAs(f: DisplayForm, kind: DisplayKind): DisplayForm {
    if (f.kind === kind) return f;
    const s = SPECS[kind];
    const out = displayForm(undefined, kind);
    out.lines.forEach((l, i) => {
        const from = f.lines[i];
        if (!from) return;
        l.text = from.text;
        if (s.icons.includes(from.icon)) l.icon = from.icon;
        if (from.preset <= s.presets) l.preset = from.preset;
    });
    return out;
}

const bare = (l: LineForm) => l.text === '' && l.icon === '' && !l.preset;

/** The display as the file stores it: the lines up to the last with something in it, what is the default left out. */
export function displayOf(f: DisplayForm): Display {
    const s = SPECS[f.kind];
    const out: Display = f.kind ? {kind: f.kind} : {};
    if (s.raw) return {...out, raw: f.raw.trim()};
    let last = Math.min(f.lines.length, s.lines);
    while (last > 0 && bare(f.lines[last - 1]!)) last--;
    const lines = f.lines.slice(0, last).map((l) => {
        const line: DisplayLine = {};
        if (bare(l)) return line;
        if (l.preset) line.preset = l.preset;
        else if (l.text) line.text = l.text;
        if (l.icon) line.icon = l.icon;
        if (s.wrcd && l.align !== 'CENTER') line.align = l.align;
        if (s.colors.length > 0 && l.color && l.color !== defaultColor(s)) line.color = l.color;
        if (s.wrcd && l.background !== 'WHITE') line.background = l.background;
        return line;
    });
    if (lines.length > 0) out.lines = lines;
    if (f.sound && s.sounds.length > 0) {
        out.sound = f.sound;
        if (f.repetitions) out.repetitions = f.repetitions;
        if (f.interval && f.interval !== s.intervals[0]) out.interval = f.interval;
    }
    if (f.flash && s.flash) out.flash = f.flash;
    return out;
}

const PLACEHOLDER = /\{(program|trigger|value|time|var:[a-z0-9-]+|secret:[a-z0-9-]+)\}/g;
/** What the HmIP-WRCD shows besides plain ASCII, and the characters that stand for it in the text the device takes. */
const SPECIAL: Record<string, string> = {Ä: '[', Ö: '#', Ü: '$', ä: '²', ö: '|', ü: '³', ß: '_', '&': ']', "'": 'µ'};
/** What the displays that take SUBMIT show besides plain ASCII, and the byte each is sent as (ß is the kind's own). */
const SUBMIT_CHARS: Record<string, number> = {Ä: 0x5b, Ö: 0x23, Ü: 0x24, ä: 0x7b, ö: 0x7c, ü: 0x7d, '&': 0x5d, '=': 0x27};
/** The ASCII characters whose bytes stand for another character on those displays. */
const SUBMIT_TAKEN = "[#${|}]'_~";

/** Whether a display of this kind shows a character in a line's text. */
export function shows(c: string, s: DisplaySpec = SPECS['']): boolean {
    if (s.wrcd) return c in SPECIAL || (c >= ' ' && c <= '~' && !',={}'.includes(c));
    return c in SUBMIT_CHARS || c === 'ß' || (c >= ' ' && c <= '~' && !SUBMIT_TAKEN.includes(c));
}

const RAW = /^0x02(,0x[0-9A-Fa-f]{1,2})*,0x03$/;

/** What is wrong with a display activity; '' when it can be saved. */
export function displayProblem(channel: string, f: DisplayForm, env: Env): string {
    if (!channel) return t('Choose a device.');
    const s = SPECS[f.kind];
    const known = env.params[channel];
    if (known && !known.some((p) => p.id === s.param && p.write)) return t('This channel is no display.');
    if (s.raw) return f.raw.length <= MAX_RAW && RAW.test(f.raw.trim()) ? '' : t('The command is the bytes the display takes, separated by commas: 0x02 first, 0x03 last.');
    for (const [i, l] of f.lines.slice(0, s.lines).entries()) {
        const n = i + 1;
        if (l.preset) continue;
        const names = [...l.text.matchAll(PLACEHOLDER)].map((m) => m[1]!);
        if (names.some((p) => p.startsWith('secret:'))) return t('Line {n}: a secret is not shown on a display.', {n});
        const missing = names.find((p) => p.startsWith('var:') && !env.ctx.variables[p.slice(4)]);
        if (missing) return t('Line {n}: the variable {key} does not exist.', {n, key: missing.slice(4)});
        const rest = l.text.replace(PLACEHOLDER, '');
        const odd = [...rest].find((c) => !shows(c, s));
        if (odd) return t('Line {n}: the display cannot show "{c}".', {n, c: odd});
        if ([...rest].length > s.width || [...l.text].length > MAX_STORED) return t('Line {n}: the display shows {max} characters of a line.', {n, max: s.width});
    }
    if (f.lines.slice(0, s.lines).every(bare) && !(f.sound && s.sounds.length > 0) && !(f.flash && s.flash)) return t('Enter a text, choose an icon or a signal tone.');
    return '';
}

/** A line's text as the preview shows it: a placeholder as its name in angle marks, cut to the display's width. */
export function previewText(text: string, width = DISPLAY_WIDTH): string {
    const shown = text.replace(PLACEHOLDER, (_, name: string) => '‹' + name.replace(/^var:/, '') + '›');
    return [...shown].slice(0, width).join('');
}

/** A display activity in one line: its lines with a bar between them, then the signal tone and the flash. */
export function displayText(d: Display | undefined): string {
    if (d?.raw) return d.raw;
    const wrcd = !d?.kind;
    const parts = (d?.lines ?? []).map((l) => [l.icon ? t('icon.' + l.icon) : '', l.preset ? t('text {n}', {n: l.preset}) : (l.text ?? '')].filter(Boolean).join(' ') || '–');
    const lines = parts.join(' | ');
    const sound = d?.sound ? t('signal tone: {name}', {name: wrcd ? t('entry.' + d.sound) : t('tone.' + d.sound)}) : '';
    const flash = d?.flash ? t('flash: {name}', {name: t('flash.' + d.flash)}) : '';
    return [lines, sound, flash].filter(Boolean).join(' · ');
}

/**
 * The lines and the signal tone a CCU program's finished text for an HmIP-WRCD stands for
 * ("{DDBC=WHITE,DDTC=BLACK,DDI=0,DDA=CENTER,DDS=Text,DDID=1,DDC=true},{R=1,IN=10,ANS=6}");
 * undefined for a text that cannot be read whole.
 */
export function combinedDisplay(text: string): Display | undefined {
    const s = text.trim();
    if (!s.startsWith('{') || !s.endsWith('}')) return undefined;
    const form = displayForm(undefined, '');
    const seen = new Set<number>();
    const back = Object.fromEntries(Object.entries(SPECIAL).map(([shown, sent]) => [sent, shown]));
    for (const block of s.slice(1, -1).split('},{')) {
        const fields: Record<string, string> = {};
        for (const piece of block.split(',')) {
            const at = piece.indexOf('=');
            if (at < 1 || piece.slice(0, at) in fields) return undefined;
            fields[piece.slice(0, at)] = piece.slice(at + 1);
        }
        const keys = Object.keys(fields);
        if ('ANS' in fields) {
            const sound = DISPLAY_SOUNDS[Number(fields.ANS)];
            const repetitions = Number(fields.R ?? '0');
            const interval = Number(fields.IN ?? '5');
            if (!/^\d+$/.test(fields.ANS!) || !sound || form.sound || keys.some((k) => !['ANS', 'R', 'IN'].includes(k))) return undefined;
            if (!Number.isInteger(repetitions) || repetitions < 0 || repetitions > 15 || !DISPLAY_INTERVALS.includes(interval)) return undefined;
            Object.assign(form, {sound, repetitions, interval});
            continue;
        }
        // the CCU's "reset the display" is no line
        if (fields.DDS === 'XXX' && fields.DDBC === undefined) return undefined;
        const n = Number(fields.DDID);
        if (!Number.isInteger(n) || n < 1 || n > DISPLAY_LINES || seen.has(n) || keys.some((k) => !['DDBC', 'DDTC', 'DDI', 'DDA', 'DDS', 'DDID', 'DDC'].includes(k))) return undefined;
        seen.add(n);
        const icon = fields.DDI === undefined || fields.DDI === '0' ? '' : /^\d+$/.test(fields.DDI) ? DISPLAY_ICONS[Number(fields.DDI)] : undefined;
        const line: LineForm = {text: [...(fields.DDS ?? '')].map((c) => back[c] ?? c).join(''), preset: 0, icon: icon ?? '', align: fields.DDA ?? 'CENTER', color: fields.DDTC ?? 'BLACK', background: fields.DDBC ?? 'WHITE'};
        if (icon === undefined || !['LEFT', 'CENTER', 'RIGHT'].includes(line.align) || ![line.color, line.background].every((c) => c === 'BLACK' || c === 'WHITE')) return undefined;
        if ([...line.text].some((c) => !shows(c)) || [...line.text].length > DISPLAY_WIDTH || bare(line)) return undefined;
        form.lines[n - 1] = line;
    }
    return displayOf(form);
}

/**
 * The lines, tone and flash a CCU program's string of bytes for a display that takes SUBMIT
 * stands for ("0x02,0x12,0x48,0x69,0x11,0x80,0x0A,…,0x03", as the CCU's dialogs write it);
 * undefined for a string that cannot be read whole or shows nothing.
 */
export function submitDisplay(kind: DisplayKind, text: string): Display | undefined {
    const s = SPECS[kind];
    if (s.wrcd) return undefined;
    const trimmed = text.trim();
    if (s.raw) return RAW.test(trimmed) ? {kind, raw: trimmed} : undefined;
    const raw = trimmed.split(',').map((x) => x.trim());
    if (raw.some((x) => !/^0x[0-9a-fA-F]{1,2}$/.test(x))) return undefined;
    const bytes = raw.map((x) => parseInt(x, 16));
    let at = 0;
    const take = (b: number) => (bytes[at] === b ? (at++, true) : false);
    const next = () => bytes[at++] ?? -1;
    const back: Record<number, string> = {...Object.fromEntries(Object.entries(SUBMIT_CHARS).map(([c, b]) => [b, c])), [s.sz]: 'ß'};
    const form = displayForm(undefined, kind);
    if (!take(0x02) || (kind === 'HM-Dis-EP-WM55' && !take(0x0a))) return undefined;
    for (const line of form.lines) {
        // a string that ends before the last line (node-red-contrib-ccu's may) leaves the rest empty
        if (bytes[at] === 0x03) break;
        if (take(0x0a)) continue;
        if (!take(0x12)) return undefined;
        const chars: number[] = [];
        while (at < bytes.length && ![0x11, 0x13, 0x0a].includes(bytes[at]!)) chars.push(next());
        if (chars.length === 1 && chars[0]! >= 0x80) {
            line.preset = chars[0]! - 0x80 + 1;
            if (line.preset > s.presets) return undefined;
        } else {
            const text = chars.map((b) => back[b] ?? (b >= 0x20 && b <= 0x7e && !SUBMIT_TAKEN.includes(String.fromCharCode(b)) ? String.fromCharCode(b) : undefined));
            if (chars.length === 0 || chars.length > s.width || text.some((c) => c === undefined)) return undefined;
            line.text = text.join('');
        }
        if (s.colors.length > 0 && take(0x11)) {
            const color = s.colors[next() - 0x80];
            if (!color) return undefined;
            line.color = color;
        }
        if (take(0x13)) {
            const icon = s.icons[next() - 0x80];
            if (!icon) return undefined;
            line.icon = icon;
        }
        if (!take(0x0a)) return undefined;
    }
    if (kind === 'HM-Dis-EP-WM55') {
        // the device's fifth line, then tone, repetitions, pause and flash - each may be left out
        take(0x0a);
        if (take(0x14)) {
            const b = next();
            const sound = Object.entries(EP_SOUND_BYTES).find(([, v]) => v === b)?.[0];
            if (b !== 0xc0 && !sound) return undefined;
            form.sound = sound ?? '';
        }
        if (take(0x1c)) {
            const b = next();
            if (b < 0xd0 || b > 0xdf) return undefined;
            form.repetitions = b - 0xd0;
        }
        if (take(0x1d)) {
            const b = next();
            if (b < 0xe0 || b > 0xef) return undefined;
            form.interval = (b - 0xe0 + 1) * 10;
        }
        if (take(0x16)) {
            const b = next();
            if (b < 0xf0 || b > 0xf3) return undefined;
            form.flash = EP_FLASHES[b - 0xf1] ?? '';
        }
    }
    if (!take(0x03) || at !== bytes.length) return undefined;
    const out = displayOf(form);
    return out.lines || out.sound || out.flash ? out : undefined;
}
