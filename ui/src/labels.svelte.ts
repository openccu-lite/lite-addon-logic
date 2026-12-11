// Words for the devices' datapoints in the read views (the program's page, the history, the
// dry run): the labels and value names of homematic-device-config's translations, and the
// editor's own summary of a channel's several values (forms.ts). What is not known yet, or not
// at all, is '' - the views then show the datapoint's own name, as they always did.
import {TranslationLookup, type Translations} from 'homematic-device-config/engine';
import {i18n} from 'occulite-ui/i18n';

import {get} from './api.js';
import {channelTypes, type DeviceList, type Param} from './editor.js';
import {formWords} from './forms.js';
import {FetchDataSource} from './hdc-source.js';
import type {Labels, Value} from './model.js';

/** The part after "Label: " in a value's text ("Schaltzustand: Ein"), and the part before it. */
function split(text: string): {label: string; value: string} {
    const i = text.indexOf(': ');
    return i > 0 ? {label: text.slice(0, i), value: text.slice(i + 2)} : {label: '', value: text};
}

export class ChannelLabels implements Labels {
    /** The channel types by "Interface/ADDRESS:CH", once the devices are listed. */
    types = $state<Record<string, string>>({});
    /** The datapoints of the channels asked for. */
    params = $state<Record<string, Param[]>>({});
    #lookup = $state.raw<{language: string; lookup: TranslationLookup} | null>(null);
    #asked = new Set<string>();
    #devices: Promise<void> | null = null;
    #language = '';

    constructor(
        readonly source = new FetchDataSource(),
        readonly fetchJSON: <T>(path: string) => Promise<T> = get,
    ) {}

    /** Asks for what the channels need, each once; the views redraw as the answers come. */
    want(channels: string[], language = i18n.language): void {
        this.#translations(language);
        if (!this.#devices) {
            this.#devices = this.fetchJSON<DeviceList>('api/v1/devices').then(
                (r) => void (this.types = channelTypes(r.devices)),
                () => undefined,
            );
        }
        const missing = [...new Set(channels)].filter((ch) => ch && !this.#asked.has(ch));
        if (missing.length === 0) return;
        for (const ch of missing) this.#asked.add(ch);
        this.fetchJSON<{channels: Record<string, Param[]>}>('api/v1/datapoints?' + missing.map((ch) => 'channel=' + encodeURIComponent(ch)).join('&')).then(
            (r) => void (this.params = {...this.params, ...r.channels}),
            () => undefined,
        );
    }

    #translations(language: string) {
        if (language === this.#language) return;
        this.#language = language;
        const other = language === 'de' ? 'en' : 'de';
        void Promise.all([this.source.translations(language), this.source.translations(other)]).then(([own, fallback]) => {
            if (this.#language !== language || (!own && !fallback)) return;
            this.#lookup = {language, lookup: new TranslationLookup(own as Translations | undefined, fallback as Translations | undefined)};
        });
    }

    #words(channel: string, param: string, value: string): string {
        const lookup = this.#lookup?.lookup;
        if (!lookup) return '';
        const text = lookup.parameterValue(param, value, this.types[channel]);
        return text === value ? '' : text;
    }

    param(channel: string, param: string): string {
        const lookup = this.#lookup?.lookup;
        if (!lookup) return '';
        const type = this.types[channel];
        const label = lookup.parameter(param, type);
        if (label && label !== param) return label;
        // the CCU names some datapoints only in their values: "Schaltzustand: Ein"
        return split(this.#words(channel, param, 'TRUE')).label;
    }

    /** A channel type's label ("MP3-Player" for ACOUSTIC_SIGNAL_VIRTUAL_RECEIVER), '' where there is none. */
    channelType(type: string): string {
        const label = this.#lookup?.lookup.channelType(type) ?? '';
        return label === type ? '' : label;
    }

    value(channel: string, param: string, value: Value): string {
        // a boolean's words only where they are "Label: value" - "Boost mode ON" says more than a value
        if (typeof value === 'boolean') {
            const words = split(this.#words(channel, param, value ? 'TRUE' : 'FALSE'));
            return words.label ? words.value : '';
        }
        if (typeof value !== 'string' || value === '') return '';
        return split(this.#words(channel, param, value)).value;
    }

    values(channel: string, values: {param: string; value: Value}[]): string {
        return formWords(this.types[channel], this.params[channel], values);
    }
}

/** The page's one set of labels. */
export const channelLabels = new ChannelLabels();
