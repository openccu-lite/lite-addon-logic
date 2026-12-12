// The marks of the places in the sidebar: line drawings on the kit's 24 px grid, drawn by its
// `Icon` in `currentColor` - a folded sidebar shows nothing else, so each place needs one.
import type {IconData} from 'occulite-ui/icons';

/** Programs: a branch - if this, then that. */
export const iconPrograms: IconData = {
    paths: ['M6 3v12', 'M18 9a3 3 0 1 0 0-6 3 3 0 0 0 0 6Z', 'M6 21a3 3 0 1 0 0-6 3 3 0 0 0 0 6Z', 'M18 9a9 9 0 0 1-9 9'],
    mode: 'stroke',
};

/** Devices: a device with its antenna. */
export const iconDevices: IconData = {
    paths: ['M7 9h10a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2v-8a2 2 0 0 1 2-2Z', 'M12 9V3', 'M9 15h.01', 'M15 15h.01'],
    mode: 'stroke',
};

/** Rooms and functions: a floor plan - a house's rooms. */
export const iconRooms: IconData = {
    paths: ['M4 4h16v16H4Z', 'M4 12h8', 'M12 4v5', 'M12 15v5', 'M12 12h2', 'M18 12h2'],
    mode: 'stroke',
};

/** Groups: devices that act as one - three boxes joined. */
export const iconGroups: IconData = {
    paths: ['M8 3h8v6H8Z', 'M3 15h8v6H3Z', 'M13 15h8v6h-8Z', 'M12 9v3', 'M7 15v-3h10v3'],
    mode: 'stroke',
};

/** Direct links: two chain links. */
export const iconLinks: IconData = {
    paths: ['M10 13a5 5 0 0 0 7.5.5l3-3a5 5 0 0 0-7-7l-1.7 1.7', 'M14 11a5 5 0 0 0-7.5-.5l-3 3a5 5 0 0 0 7 7l1.7-1.7'],
    mode: 'stroke',
};

/** System variables: a value in braces. */
export const iconVariables: IconData = {
    paths: ['M8 3H7a2 2 0 0 0-2 2v5a2 2 0 0 1-2 2 2 2 0 0 1 2 2v5a2 2 0 0 0 2 2h1', 'M16 21h1a2 2 0 0 0 2-2v-5a2 2 0 0 1 2-2 2 2 0 0 1-2-2V5a2 2 0 0 0-2-2h-1'],
    mode: 'stroke',
};

/** Activity - what ran, what will run, what starts it: a clock. */
export const iconActivity: IconData = {
    paths: ['M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18Z', 'M12 7v5l3 2'],
    mode: 'stroke',
};

/** Settings: a gear. */
export const iconSettings: IconData = {
    paths: [
        'M12 15a3 3 0 1 0 0-6 3 3 0 0 0 0 6Z',
        'M19.4 15a1.7 1.7 0 0 0 .3 1.8l.1.1a2 2 0 1 1-2.8 2.8l-.1-.1a1.7 1.7 0 0 0-1.8-.3 1.7 1.7 0 0 0-1 1.5V21a2 2 0 1 1-4 0v-.1a1.7 1.7 0 0 0-1.1-1.5 1.7 1.7 0 0 0-1.8.3l-.1.1a2 2 0 1 1-2.8-2.8l.1-.1a1.7 1.7 0 0 0 .3-1.8 1.7 1.7 0 0 0-1.5-1H3a2 2 0 1 1 0-4h.1a1.7 1.7 0 0 0 1.5-1.1 1.7 1.7 0 0 0-.3-1.8l-.1-.1a2 2 0 1 1 2.8-2.8l.1.1a1.7 1.7 0 0 0 1.8.3H9a1.7 1.7 0 0 0 1-1.5V3a2 2 0 1 1 4 0v.1a1.7 1.7 0 0 0 1 1.5 1.7 1.7 0 0 0 1.8-.3l.1-.1a2 2 0 1 1 2.8 2.8l-.1.1a1.7 1.7 0 0 0-.3 1.8V9a1.7 1.7 0 0 0 1.5 1H21a2 2 0 1 1 0 4h-.1a1.7 1.7 0 0 0-1.5 1Z',
    ],
    mode: 'stroke',
};

/** The AI assistant: a speech bubble with a spark. */
export const iconAssistant: IconData = {
    paths: ['M21 15a2 2 0 0 1-2 2H7l-4 4V5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2Z', 'M12 7l1 2.5L15.5 10 13 11l-1 2.5-1-2.5L8.5 10 11 9.5Z'],
    mode: 'stroke',
};
