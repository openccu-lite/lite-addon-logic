// The device-configuration data of homematic-device-config, fetched from the daemon on demand
// (`hdc/<file>`, served gzipped from dist/hdc): a link's profile file is read only when a link
// of that receiver type is opened, so none of the data is in the page's bundle.
import type {DataSource} from 'homematic-device-config/engine';

import {apiUrl} from './api.js';

/** A DataSource over `fetch`: every file once, `undefined` (or empty) where the daemon has none. */
export class FetchDataSource implements DataSource {
    readonly #files = new Map<string, Promise<unknown>>();

    constructor(
        readonly base = 'hdc/',
        readonly fetcher: typeof fetch = (...args) => fetch(...args),
    ) {}

    /** One file, parsed; `undefined` where it is missing or unreadable. */
    file<T>(name: string): Promise<T | undefined> {
        let p = this.#files.get(name);
        if (!p) {
            p = this.fetcher(apiUrl(this.base + name), {credentials: 'same-origin'}).then(
                (res) => (res.ok ? res.json() : undefined),
                () => undefined,
            );
            this.#files.set(name, p);
        }
        return p as Promise<T | undefined>;
    }

    async #or<T>(name: string, empty: T): Promise<T> {
        return (await this.file<T>(name)) ?? empty;
    }

    manifest = () => this.file<Awaited<ReturnType<DataSource['manifest']>>>('manifest.json');
    receiverProfiles = (receiverType: string) => this.file<Awaited<ReturnType<DataSource['receiverProfiles']>>>(`profiles/${receiverType}.json`);
    receiverTypeAliases = () => this.#or('receiver-type-aliases.json', {});
    masterMetadata = () => this.#or('master-metadata.json', {});
    optionPresets = () => this.#or('option-presets.json', {});
    crossValidations = () => this.#or('cross-validations.json', []);
    translations = (language: string) => this.file<Awaited<ReturnType<DataSource['translations']>>>(`translations/${language}.json`);
    deviceIcons = () => this.#or('device-icons.json', {} as Awaited<ReturnType<DataSource['deviceIcons']>>);
    timeSelectors = async () => (await this.file<{types?: Awaited<ReturnType<DataSource['timeSelectors']>>}>('easymode-time-selectors.json'))?.types ?? {};
    // (the forms are keyed by paramset id below byParamsetId)
    masterForms = async () =>
        (await this.file<{byParamsetId?: Awaited<ReturnType<DataSource['masterForms']>>}>('master-forms.json'))?.byParamsetId ?? {};
    overrides = () => this.#or('overrides.json', {});
}
