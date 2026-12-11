// homematic-device-config in the devices area: the settings' forms run on the same data as the
// direct links - the files the daemon serves gzipped at hdc/ (Logic's hdc-source.ts), each read
// the first time something asks for it - with one engine for the page.

import {SimpleViewEngine, type Language} from 'homematic-device-config/engine';

import {FetchDataSource} from '../hdc-source.js';

let engine: SimpleViewEngine | undefined;

/** The page's one engine for the device settings. */
export function simpleView(): SimpleViewEngine {
    return (engine ??= new SimpleViewEngine(new FetchDataSource()));
}

/** The page's language as the shared package names it. */
export const languageOf = (lang: string): Language => (lang === 'de' ? 'de' : 'en');
