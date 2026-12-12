import {describe, expect, it} from 'vitest';
import {isIconData} from 'occulite-ui/icons';

import * as icons from './nav-icons.js';

// The sidebar's places draw these, and a folded sidebar draws nothing else: each one is a line
// drawing on the kit's 24 px grid, so it takes the entry's colour in both themes.
describe('the icons of the places', () => {
    it('are the kit\'s icon data, stroked on its grid', () => {
        const all = Object.entries(icons);
        expect(all.map(([name]) => name).sort()).toEqual(['iconActivity', 'iconAssistant', 'iconDevices', 'iconGroups', 'iconLinks', 'iconPrograms', 'iconRooms', 'iconSettings', 'iconVariables']);
        for (const [name, icon] of all) {
            expect(isIconData(icon), name).toBe(true);
            expect(icon.mode, name).toBe('stroke');
            expect(icon.viewBox, name).toBeUndefined();
            for (const d of icon.paths) expect(d, name).toMatch(/^M[\d.]/);
        }
    });
});
