import {describe, expect, it} from 'vitest';

import {languageOf, simpleView} from './hdc.js';

describe("the shared package's engine in the devices area", () => {
    it("has one engine and the package's languages", () => {
        expect(simpleView()).toBe(simpleView());
        expect(languageOf('de')).toBe('de');
        expect(languageOf('fr')).toBe('en');
    });
});
