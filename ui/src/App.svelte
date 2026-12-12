<script lang="ts">
    // The page: the programs, the system variables, the import from a CCU. One answer of the
    // addon holds everything the tabs show; it is fetched again after every change and every
    // five seconds while the page is visible.
    import {onMount, untrack} from 'svelte';
    import {Icon, Notices, Sidebar, Tabs, ThemeSwitch, type NavAction, type NavItem} from 'occulite-ui';
    import {iconHelp} from 'occulite-ui/icons';
    import {i18n, t} from 'occulite-ui/i18n';
    import {NoticesStore} from 'occulite-ui/notices';
    import {cycleTheme, theme} from 'occulite-ui/theme';

    import AssistantPanel from './AssistantPanel.svelte';
    import {assistantUI, editorContext} from './ask.svelte.js';
    import ConfirmDialog from './ConfirmDialog.svelte';
    import HelpLink from './HelpLink.svelte';
    import HistoryTab from './HistoryTab.svelte';
    import LinksTab from './LinksTab.svelte';
    import ImportTab from './ImportTab.svelte';
    import ProgramsTab from './ProgramsTab.svelte';
    import ScheduleTab from './ScheduleTab.svelte';
    import SettingsTab from './SettingsTab.svelte';
    import TriggersTab from './TriggersTab.svelte';
    import VariablesTab from './VariablesTab.svelte';
    import DevicesArea from './devices/DevicesArea.svelte';
    import {ApiError, del, get, post, put, upload} from './api.js';
    import {docUrl} from './help.js';
    import {iconActivity, iconAssistant, iconDevices, iconGroups, iconLinks, iconPrograms, iconRooms, iconSettings, iconVariables} from './nav-icons.js';
    import {OWN_HASH, currentHash, parseRoute, routeHash, sameRoute, type Route} from './route.js';
    import {linksQueryString, parseLinksQuery, sameLinksQuery} from './links.js';
    import {loadPrefs} from './prefs.svelte.js';
    import {TABLE_COLUMNS, emptyTable, isTableTab, parseTable, sameTable, tableQuery, type TableState} from './tables.js';
    import type {Codes, Overview, Preview, Program, Report, Settings, Value, VariableDef} from './model.js';
    import {linkOpenItem, type AssistantConfig, type Proposal} from './assistant.js';

    const notices = new NoticesStore();
    // the tab ids, and where the address says the page opens (#/import: openccu-lite's link to
    // the import; #/programs/<key>: a program); an address the page does not know is the start
    const TAB_IDS = ['programs', 'links', 'variables', 'devices', 'rooms', 'groups', 'schedule', 'triggers', 'history', 'import', 'settings'];
    const START: Route = {tab: 'programs', item: ''};
    // (an address from before the rooms and the groups had places of their own is put right)
    const putRight = () => {
        const now = currentHash(location.hash);
        if (now !== location.hash) history.replaceState(history.state, '', now);
    };
    putRight();
    const first = parseRoute(location.hash, TAB_IDS) ?? START;
    let tab = $state(first.tab);
    // the lists of programs and variables: their sorting, search and column filters are in the
    // address after the route's `?` (task 64) - set from it, and written back when the user changes them
    const tableAt = (route: Route, hash: string): TableState => (isTableTab(route.tab) && !route.item ? parseTable(hash, TABLE_COLUMNS[route.tab]) : emptyTable());
    let tables = $state<{programs: TableState; variables: TableState}>({
        programs: first.tab === 'programs' ? tableAt(first, location.hash) : emptyTable(),
        variables: first.tab === 'variables' ? tableAt(first, location.hash) : emptyTable(),
    });
    // the direct links: the list's search, grouping and device (#/links?device=… is the device
    // page's way in), and the link or output open (#/links/<iface>/<sender>/<receiver>, #/outputs/…)
    let linksQuery = $state(parseLinksQuery(first.tab === 'links' && !first.item ? location.hash : ''));
    let linkOpen = $state(first.tab === 'links' ? first.item : '');
    // a variable's dialog open (#/variables/<key>: the device area's marks lead there)
    let variableOpen = $state(first.tab === 'variables' ? first.item : '');
    // the address as it stands, for an area that owns its part of it (route.ts OWN_HASH: the
    // device area reads #/devices/… itself and writes it with history.pushState/replaceState)
    let hash = $state(location.hash);
    let version = $state('');
    let loadError = $state('');
    // what this session may do (api/v1/session): administer sees every tab; configure and operate
    // see the direct links only - configure changes them, operate sees them (decided 2026-12-11)
    let access = $state<{tier: string; administer: boolean; can_change: boolean} | null>(null);
    const administer = $derived(access?.administer ?? false);
    let overview = $state<Overview | null>(null);

    // the import
    let system = $state(false);
    let preview = $state<Preview | null>(null);
    let applied = $state<Report | null>(null);
    let codes = $state<Codes>({});
    let importBusy = $state(false);
    let importError = $state('');

    const message = (e: unknown) => (e instanceof ApiError || e instanceof Error ? e.message : String(e));

    async function refresh() {
        if (!administer) return;
        try {
            overview = await get<Overview>('api/v1/overview');
            loadError = '';
        } catch (e) {
            loadError = message(e);
        }
    }

    async function refreshImport() {
        if (!administer) return;
        try {
            const st = await get<{system: boolean; pending?: Preview}>('api/v1/import');
            system = st.system;
            if (!applied) preview = st.pending ?? null;
        } catch {
            /* the banner already says the addon is not reachable */
        }
    }


    onMount(() => {
        // the account's settings (the expert view of the direct links)
        void loadPrefs();
        // back, forward, a link clicked in the same window, a hash typed into the address
        const onHash = () => {
            putRight();
            hash = location.hash;
            const to = parseRoute(location.hash, TAB_IDS) ?? START;
            // (not while the editor asks whether its changes may go: the page stays where it is)
            if (show(to) && isTableTab(to.tab) && !to.item) {
                const named = tableAt(to, location.hash);
                if (!sameTable(named, tables[to.tab])) tables[to.tab] = named;
            }
            if (to.tab === 'links' && !to.item && tab === 'links') {
                const named = parseLinksQuery(location.hash);
                if (!sameLinksQuery(named, linksQuery)) linksQuery = named;
            }
        };
        window.addEventListener('hashchange', onHash);
        window.addEventListener('popstate', onHash);
        get<{version: string}>('api/v1/health').then(
            (h) => (version = h.version),
            (e: Error) => (loadError = e.message),
        );
        // (a session that cannot be asked is taken as administer: the routes refuse what it may not)
        get<{tier: string; administer: boolean; can_change: boolean}>('api/v1/session').then(
            (a) => start(a),
            () => start({tier: 'administer', administer: true, can_change: true}),
        );
        const timer = setInterval(() => {
            if (document.visibilityState === 'visible') refresh();
        }, 5000);
        return () => {
            clearInterval(timer);
            window.removeEventListener('hashchange', onHash);
            window.removeEventListener('popstate', onHash);
        };
    });

    // the page as this session may see it: everything for administer, the direct links alone else
    function start(a: {tier: string; administer: boolean; can_change: boolean}) {
        access = a;
        if (!a.administer) {
            if (tab !== 'links') {
                inPlace = true;
                openProgram = '';
                historyProgram = '';
                linkOpen = '';
                tab = 'links';
            }
            return;
        }
        get<Codes>('api/v1/import/codes').then(
            (c) => (codes = c),
            () => {},
        );
        refresh();
        refreshImport();
        get<AssistantConfig>('api/v1/assistant/config').then(
            (c) => (assistantUI.ready = c.ready),
            () => {},
        );
    }

    // an action: do it, say what went wrong, show the new state
    async function act(f: () => Promise<unknown>): Promise<boolean> {
        try {
            await f();
            await refresh();
            return true;
        } catch (e) {
            notices.push('error', message(e));
            await refresh();
            return false;
        }
    }

    const setActive = (key: string, active: boolean) => act(() => post(`api/v1/programs/${key}/active`, {active}));
    const run = async (key: string, mode: string) => {
        if (await act(() => post(`api/v1/programs/${key}/run`, {mode}))) notices.push('info', mode === 'then' ? t('The first "Then" was run.') : t('The program was evaluated.'));
    };
    const setValue = (key: string, value: Value) => act(() => post(`api/v1/variables/${key}/value`, {value}));
    const acknowledge = (key: string) => act(() => post(`api/v1/variables/${key}/acknowledge`));
    const acknowledgeAll = () => act(() => post('api/v1/alarms/acknowledge'));
    const remove = (key: string) => act(() => del(`api/v1/variables/${key}`));
    const removeHelper = (key: string) => act(() => del(`api/v1/helpers/${key}`));

    async function save(key: string, body: {variable: VariableDef; renames: Record<string, string>; value?: Value}): Promise<string> {
        try {
            if (key) await put(`api/v1/variables/${key}`, {variable: body.variable, renames: body.renames});
            else await post('api/v1/variables', {variable: body.variable, value: body.value});
            await refresh();
            return '';
        } catch (e) {
            return message(e);
        }
    }

    // a program from the editor: created (key '') or replaced
    async function saveProgram(key: string, program: Program): Promise<{key?: string; error?: string}> {
        try {
            const out = key ? await put<{program: Program}>(`api/v1/programs/${key}`, {program}) : await post<{program: Program}>('api/v1/programs', {program});
            await refresh();
            return {key: out.program.key};
        } catch (e) {
            return {error: message(e)};
        }
    }
    const runPending = async (id: number) => {
        if (await act(() => post(`api/v1/pending/${id}/run`))) notices.push('info', t('The delayed activity was carried out.'));
    };
    const cancelPending = async (id: number) => {
        if (await act(() => del(`api/v1/pending/${id}`))) notices.push('info', t('The delayed activity was cancelled.'));
    };
    // the program the Programs tab shows (from another tab: its name was clicked there)
    let openProgram = $state(first.tab === 'programs' ? first.item : '');
    // the search of the Triggers tab (kept while the page is open)
    let triggerQuery = $state('');
    // the History tab's program and search (kept while the page is open)
    let historyProgram = $state(first.tab === 'history' ? first.item : '');
    let historyQuery = $state('');
    const deleteProgram = (key: string) => act(() => del(`api/v1/programs/${key}`));

    // while the editor holds changes that are not saved, another tab is asked for first
    let editorDirty = $state(false);
    let wanted = $state<Route | null>(null);
    function go(to: string) {
        if (!administer && to !== 'links') return;
        if (to !== tab) show({tab: to, item: to === 'history' ? historyProgram : ''});
        // (the links tab's button shows its list, also from a link or an output)
        else if (to === 'links' && linkOpen) show({tab: to, item: ''});
        // (an area's place shows its start again: the area follows the address)
        else if (OWN_HASH.includes(to) && location.hash !== '#/' + to) {
            history.pushState(history.state, '', '#/' + to);
            hash = location.hash;
        }
    }
    // shows what a route names: a tab, and the program it has open (the Programs tab shows its
    // list again when it is come back to; the History keeps its program)
    function show(to: Route): boolean {
        if (sameRoute(to, route)) return true;
        if (editorDirty) {
            wanted = to;
            // (asked for by the address - back, forward: it says where the page still is)
            if (location.hash !== address) history.pushState(history.state, '', address);
            return false;
        }
        openProgram = to.tab === 'programs' ? to.item : '';
        if (to.tab === 'history') historyProgram = to.item;
        if (to.tab === 'links') linkOpen = to.item;
        if (to.tab === 'variables') variableOpen = to.item;
        if (OWN_HASH.includes(to.tab)) areaItem = to.item;
        tab = to.tab;
        return true;
    }
    const openIn = (key: string) => show({tab: 'programs', item: key});
    // an assistant's proposal for a program, opened in the editor (after the question about
    // changes in the editor, as every move of the page)
    let proposalEdit = $state<{key: string; program: Program} | null>(null);
    function openProposal(p: Proposal) {
        if (p.kind === 'links') {
            // a link proposal: the link editor on its one link, or its output
            const item = linkOpenItem(p);
            if (item && show({tab: 'links', item}) && window.matchMedia('(max-width: 48rem)').matches) assistantOpen = false;
            return;
        }
        const key = p.key ?? '';
        if (!show({tab: 'programs', item: key})) return;
        proposalEdit = {key, program: p.item as Program};
        // on a phone the panel covers the window: it makes room for the editor
        if (window.matchMedia('(max-width: 48rem)').matches) assistantOpen = false;
    }

    // The address follows the page: every step is an entry of the browser's history, so back and
    // forward walk through them and a reload stays. A page opened without a hash keeps its clean
    // address until the first step; an address the page does not know, or a program that is not
    // there (any more), is put right in place.
    // (an area's item is what its part of the address was when the page came to it: it writes the
    // rest itself, and the effect below leaves an address inside it alone)
    let areaItem = $state(OWN_HASH.includes(first.tab) ? first.item : '');
    const route = $derived<Route>({tab, item: tab === 'programs' ? openProgram : tab === 'history' ? historyProgram : tab === 'links' ? linkOpen : tab === 'variables' ? variableOpen : OWN_HASH.includes(tab) ? areaItem : ''});
    // the whole hash: the route, and behind it what the list of that tab shows
    const address = $derived(routeHash(route) + (isTableTab(route.tab) && !route.item ? tableQuery(tables[route.tab]) : route.tab === 'links' && !route.item ? linksQueryString(linksQuery) : ''));
    let inPlace = !!location.hash && parseRoute(location.hash, TAB_IDS) === null;
    $effect(() => {
        // the area keeps its own part of the address: only the way into it is the page's step
        if (OWN_HASH.includes(route.tab) && parseRoute(location.hash, TAB_IDS)?.tab === route.tab) {
            inPlace = false;
            return;
        }
        const gone =
            route.tab === 'variables'
                ? !overview?.variables.some((v) => v.def.key === route.item)
                : route.tab !== 'links' && !OWN_HASH.includes(route.tab) && !overview?.programs.some((p) => p.program.key === route.item);
        if (overview && route.item && gone) {
            inPlace = true;
            if (tab === 'programs') openProgram = '';
            else if (tab === 'variables') variableOpen = '';
            else historyProgram = '';
            return;
        }
        const want = address;
        if (location.hash === want || (!location.hash && want === routeHash(START))) {
            inPlace = false;
            return;
        }
        const named = parseRoute(location.hash, TAB_IDS);
        // (in place too: another spelling of the same route, #import for #/import - and a list
        // sorted or filtered: every letter typed into a filter is not a step of the history)
        if (inPlace || (named !== null && sameRoute(named, route))) history.replaceState(history.state, '', want);
        else history.pushState(history.state, '', want);
        inPlace = false;
        // (the areas and the head's tabs read the address as the page keeps it)
        untrack(() => (hash = location.hash));
    });

    async function saveSettings(settings: Settings): Promise<string> {
        try {
            await put('api/v1/settings', settings);
            await refresh();
            return '';
        } catch (e) {
            return message(e);
        }
    }

    async function read(file: File | null, allInactive: boolean) {
        importBusy = true;
        importError = '';
        applied = null;
        const query = `lang=${i18n.language}${allInactive ? '&all_inactive=1' : ''}`;
        try {
            preview = file ? await upload<Preview>(`api/v1/import/preview?${query}`, file) : await post<Preview>(`api/v1/import/preview?from=system&${query}`);
        } catch (e) {
            importError = message(e);
        }
        importBusy = false;
    }

    async function apply() {
        if (!preview) return;
        importBusy = true;
        importError = '';
        try {
            const out = await post<{report: Report}>(`api/v1/import/${preview.id}/apply`);
            applied = out.report;
            preview = null;
            await refresh();
        } catch (e) {
            importError = message(e);
        }
        importBusy = false;
    }

    async function discard() {
        if (!preview) return;
        try {
            await del(`api/v1/import/${preview.id}`);
        } catch {
            /* gone already */
        }
        preview = null;
        importError = '';
    }

    // The places of the sidebar (tasks 104 and 109): five instead of eight tabs. Activity holds
    // what ran, what will run and what starts it (History, Schedule, Triggers), Settings holds the
    // import; their pages keep their own addresses (#/history, #/import …) and show the place's
    // second row of tabs. The alarms are a count on System variables, in the danger colour.
    const ACTIVITY = ['history', 'schedule', 'triggers'];
    const SETTINGS = ['settings', 'import'];
    const placeOf = (id: string) => (ACTIVITY.includes(id) ? 'activity' : SETTINGS.includes(id) ? 'settings' : id);
    // the page of a place that was open last, so the place opens where the user left it
    let lastActivity = $state(ACTIVITY.includes(first.tab) ? first.tab : 'history');
    let lastSettings = $state(SETTINGS.includes(first.tab) ? first.tab : 'settings');
    $effect(() => {
        if (ACTIVITY.includes(tab)) lastActivity = tab;
        else if (SETTINGS.includes(tab)) lastSettings = tab;
    });
    const alarms = $derived(overview?.alarms.length ?? 0);
    const places = $derived<NavItem[]>(
        access && !administer
            ? [{id: 'links', label: t('Direct links'), icon: iconLinks, href: '#/links'}]
            : [
                  {id: 'programs', label: t('Programs'), icon: iconPrograms, href: '#/programs'},
                  {id: 'variables', label: t('System variables'), icon: iconVariables, href: '#/variables', ...(alarms > 0 ? {badge: alarms, badgeTone: 'danger' as const} : {})},
                  // the devices (device management moved into Logic, D-129): between what Logic
                  // decides and what the devices do among themselves
                  {id: 'devices', label: t('Devices'), icon: iconDevices, href: '#/devices', separated: true},
                  {id: 'rooms', label: t('Rooms and functions'), icon: iconRooms, href: '#/rooms'},
                  {id: 'groups', label: t('Groups'), icon: iconGroups, href: '#/groups'},
                  {id: 'links', label: t('Direct links'), icon: iconLinks, href: '#/links'},
                  {id: 'activity', label: t('Activity'), icon: iconActivity, href: '#/' + lastActivity, separated: true},
                  {id: 'settings', label: t('Settings'), icon: iconSettings, href: '#/' + lastSettings},
              ],
    );
    const subTabs = $derived(
        ACTIVITY.includes(tab)
            ? [
                  {id: 'history', label: t('History')},
                  {id: 'schedule', label: t('Schedule')},
                  {id: 'triggers', label: t('Triggers')},
              ]
            : SETTINGS.includes(tab)
              ? [
                    {id: 'settings', label: t('General')},
                    {id: 'import', label: t('Import')},
                ]
              : tab === 'devices'
                ? [
                      {id: 'devices', label: t('All devices')},
                      {id: 'firmware', label: t('Firmware')},
                  ]
                : [],
    );
    // the devices' second row: the list (and a device's page), and the device firmware - a page
    // of the area, so its tab follows the address
    const FIRMWARE = '#/devices/firmware';
    const subActive = $derived(tab === 'devices' ? (hash.startsWith(FIRMWARE) ? 'firmware' : 'devices') : tab);
    function goSub(id: string) {
        if (tab !== 'devices') return go(id);
        const to = id === 'firmware' ? FIRMWARE : '#/devices';
        if (location.hash === to) return;
        history.pushState(history.state, '', to);
        hash = location.hash;
    }
    // every place has the same head: its name, and its second row of tabs where it has one
    // (and the "?" that explains the place; the pages of Activity and Settings have their own)
    const HEAD_HELP: Record<string, string> = {programs: 'program-list', variables: 'variable-page', devices: 'devices', rooms: 'device-rooms', groups: 'device-groups', links: 'links'};
    const headHelp = $derived(tab === 'devices' && subActive === 'firmware' ? 'device-firmware' : (HEAD_HELP[tab] ?? ''));
    const placeTitle = $derived(places.find((p) => p.id === placeOf(tab))?.label ?? '');
    function goPlace(id: string) {
        go(id === 'activity' ? lastActivity : id === 'settings' ? lastSettings : id);
    }
    // the group at the sidebar's foot: the version and the guide; the assistant and the theme
    // follow in the foot's own row
    const footItems = $derived<NavAction[]>([
        {id: 'help', label: t('Open the guide'), icon: iconHelp, href: docUrl(i18n.language, 'overview'), target: '_blank'},
        ...(version ? [{id: 'version', label: t('Version {v}', {v: version})}] : []),
    ]);
    // folded to a rail of icons: the browser keeps the choice
    const FOLD_KEY = 'lite-addon-logic.sidebar-folded';
    let folded = $state(readFolded());
    function readFolded(): boolean {
        try {
            return localStorage.getItem(FOLD_KEY) === '1';
        } catch {
            return false;
        }
    }
    function keepFolded(f: boolean) {
        try {
            localStorage.setItem(FOLD_KEY, f ? '1' : '0');
        } catch {
            /* a browser without storage folds for this visit only */
        }
    }

    // the AI assistant: its button in the bar only once a provider is set up (until then it is
    // in the settings alone), its panel beside the page
    let assistantOpen = $state(false);
    // a context button asked: the panel opens and takes the request
    $effect(() => {
        if (assistantUI.request && assistantUI.ready) untrack(() => (assistantOpen = true));
    });
    function assistantChanged(c: AssistantConfig) {
        assistantUI.ready = c.ready;
        if (!c.ready) assistantOpen = false;
    }
</script>

<div class="lgc-app" lang={i18n.language}>
    <!-- the navigation is the kit's Sidebar (task 109): a drawer on the left, folded to a rail of
         icons on request and always below 48rem; the page stands beside it -->
    <Sidebar title="Logic" items={places} active={placeOf(tab)} onnavigate={goPlace} navLabel="Logic" actionItems={footItems} bind:folded onfoldchange={keepFolded} testId="sidebar">
        {#snippet foot({folded: rail})}
            <div class="lgc-foot" class:lgc-foot-rail={rail}>
            {#if assistantUI.ready}
                <button class="lgc-assistant-toggle" class:lgc-assistant-on={assistantOpen} class:lgc-assistant-rail={rail} onclick={() => (assistantOpen = !assistantOpen)} aria-pressed={assistantOpen} aria-label={t('AI assistant')} title={t('AI assistant')} data-testid="assistant-toggle">
                    <Icon icon={iconAssistant} size={18} />{#if !rail}<span>{t('Assistant')}</span>{/if}
                </button>
            {/if}
            {#if !theme.followsShell}
                <ThemeSwitch theme={theme.choice} onclick={cycleTheme} />
            {/if}
            </div>
        {/snippet}
    </Sidebar>
    <div class="lgc-main">
    {#if loadError}
        <div class="lgc-banner" role="alert">{t('The page could not reach the addon: {error}', {error: loadError})}</div>
    {/if}
    {#if overview?.notices.state}<div class="lgc-banner" role="alert">{overview.notices.state}</div>{/if}
    {#if overview?.notices.history}<div class="lgc-banner" role="alert">{overview.notices.history}</div>{/if}
    {#if overview?.notices.remote}<div class="lgc-banner" role="alert" data-testid="remote-notice">{t('The history could not be pushed to its remote. The Settings tab says why.')}</div>{/if}
    {#each overview?.notices.bad_files ?? [] as bad (bad.path)}
        <div class="lgc-banner" role="alert" data-testid="bad-file">{t('The file {path} is not used: {error}', {path: bad.path, error: bad.error})} <HelpLink topic="file-rules" /></div>
    {/each}
    <div class="lgc-beside">
    <div class="lgc-content">
    <!-- the head of every place, always of one height: the place's name, and beside it the place's
         tabs (Activity's History, Schedule and Triggers; Settings and the Import; the devices and
         their firmware). What a page shows begins on the same line in every place. -->
    <header class="lgc-pagehead" data-testid="page-head">
        <h1 class="lgc-pagehead-title" data-testid="page-title">{placeTitle}</h1>
        {#if headHelp && administer}<HelpLink topic={headHelp} />{/if}
        {#if subTabs.length > 0 && administer}
            <Tabs tabs={subTabs} active={subActive} onselect={goSub} label={placeTitle} testId="subtabs" />
        {/if}
    </header>
    <main class="lgc-page" data-testid="page-{tab}">
        {#if tab === 'links' && access}
            <LinksTab bind:query={linksQuery} bind:item={linkOpen} onprogram={administer ? openIn : undefined} />
        {:else if !administer}
            <p class="lgc-muted">{t('Loading…')}</p>
        {:else if tab === 'import'}
            <ImportTab {system} {preview} {applied} {codes} busy={importBusy} error={importError} onread={read} onapply={apply} ondiscard={discard}
                ondone={() => { applied = null; go('programs'); }} />
        {:else if !overview}
            <p class="lgc-muted">{t('Loading…')}</p>
        {:else if tab === 'programs'}
            <ProgramsTab {overview} bind:open={openProgram} bind:proposal={proposalEdit} bind:table={tables.programs} onactive={setActive} onrun={run} onimport={() => go('import')} onsettings={() => go('settings')}
                onsave={saveProgram} ondelete={deleteProgram} ondirty={(d) => (editorDirty = d)} onrefresh={refresh}
                onlink={(item) => show({tab: 'links', item})} />
        {:else if tab === 'schedule'}
            <ScheduleTab {overview} onopen={openIn} onrun={runPending} oncancel={cancelPending} />
        {:else if tab === 'triggers'}
            <TriggersTab {overview} bind:query={triggerQuery} onopen={openIn} />
        {:else if tab === 'history'}
            <HistoryTab {overview} bind:program={historyProgram} bind:query={historyQuery} onopen={openIn} />
        {:else if OWN_HASH.includes(tab)}
            <DevicesArea bind:hash place={tab} />
        {:else if tab === 'settings'}
            <SettingsTab {overview} onsave={saveSettings} onchanged={refresh} onassistant={assistantChanged} />
        {:else}
            <VariablesTab {overview} bind:table={tables.variables} bind:open={variableOpen} onsettings={() => go('settings')} onrefresh={refresh} onvalue={setValue} onacknowledge={acknowledge} onacknowledgeall={acknowledgeAll} onsave={save} ondelete={remove} ondeletehelper={removeHelper} />
        {/if}
    </main>
    </div>
    {#if assistantUI.ready}
        <AssistantPanel bind:open={assistantOpen} context={() => ({program: tab === 'programs' && openProgram ? openProgram : undefined, ...(tab === 'programs' ? editorContext() : {})})} onopen={openProposal} onchanged={refresh} />
    {/if}
    </div>
    </div>
    <ConfirmDialog open={wanted !== null} title={t('Discard the changes?')} message={t('The program was changed and is not saved yet.')} confirmLabel={t('Discard')} danger testId="confirm-leave"
        onconfirm={() => { const to = wanted; wanted = null; editorDirty = false; if (to) show(to); }} onclose={() => (wanted = null)} />
    <Notices notices={notices.visible} ondismiss={(id) => notices.dismiss(id)} />
</div>
