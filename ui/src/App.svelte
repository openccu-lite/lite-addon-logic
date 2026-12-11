<script lang="ts">
    // The page: the programs, the system variables, the import from a CCU. One answer of the
    // addon holds everything the tabs show; it is fetched again after every change and every
    // five seconds while the page is visible.
    import {onMount, untrack} from 'svelte';
    import {Header, Notices, ThemeSwitch} from 'occulite-ui';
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
    import {ApiError, del, get, post, put, upload} from './api.js';
    import {parseRoute, routeHash, sameRoute, type Route} from './route.js';
    import {linksQueryString, parseLinksQuery, sameLinksQuery} from './links.js';
    import {loadPrefs} from './prefs.svelte.js';
    import {TABLE_COLUMNS, emptyTable, isTableTab, parseTable, sameTable, tableQuery, type TableState} from './tables.js';
    import type {Codes, Overview, Preview, Program, Report, Settings, Value, VariableDef} from './model.js';
    import {linkOpenItem, type AssistantConfig, type Proposal} from './assistant.js';

    const notices = new NoticesStore();
    // the tab ids, and where the address says the page opens (#/import: openccu-lite's link to
    // the import; #/programs/<key>: a program); an address the page does not know is the start
    const TAB_IDS = ['programs', 'links', 'variables', 'schedule', 'triggers', 'history', 'import', 'settings'];
    const START: Route = {tab: 'programs', item: ''};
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
    const setAtStart = (key: string, at_start: boolean) => act(() => post(`api/v1/programs/${key}/at-start`, {at_start}));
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
    const route = $derived<Route>({tab, item: tab === 'programs' ? openProgram : tab === 'history' ? historyProgram : tab === 'links' ? linkOpen : ''});
    // the whole hash: the route, and behind it what the list of that tab shows
    const address = $derived(routeHash(route) + (isTableTab(route.tab) && !route.item ? tableQuery(tables[route.tab]) : route.tab === 'links' && !route.item ? linksQueryString(linksQuery) : ''));
    let inPlace = !!location.hash && parseRoute(location.hash, TAB_IDS) === null;
    $effect(() => {
        if (overview && route.item && route.tab !== 'links' && !overview.programs.some((p) => p.program.key === route.item)) {
            inPlace = true;
            if (tab === 'programs') openProgram = '';
            else historyProgram = '';
            return;
        }
        const hash = address;
        if (location.hash === hash || (!location.hash && hash === routeHash(START))) {
            inPlace = false;
            return;
        }
        const named = parseRoute(location.hash, TAB_IDS);
        // (in place too: another spelling of the same route, #import for #/import - and a list
        // sorted or filtered: every letter typed into a filter is not a step of the history)
        if (inPlace || (named !== null && sameRoute(named, route))) history.replaceState(history.state, '', hash);
        else history.pushState(history.state, '', hash);
        inPlace = false;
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

    const tabs = $derived(
        access && !administer
            ? [{id: 'links', label: t('Direct links')}]
            : [
                  {id: 'programs', label: t('Programs')},
                  {id: 'links', label: t('Direct links')},
                  {id: 'variables', label: t('System variables')},
                  {id: 'schedule', label: t('Schedule')},
                  {id: 'triggers', label: t('Triggers')},
                  {id: 'history', label: t('History')},
                  {id: 'import', label: t('Import')},
                  {id: 'settings', label: t('Settings')},
              ],
    );
    const alarms = $derived(overview?.alarms.length ?? 0);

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
    <!-- the bar is the kit's Header - homematic-manager's (task 60): one flat line of the kit's header height, the
         tabs as tall as the bar, everything else in the middle of it; the page's own items stand at the right -->
    <Header title="Logic" items={tabs} bind:active={() => tab, go} navLabel="Logic" testId="header">
        {#snippet actions()}
            {#if assistantUI.ready}
                <button class="hmm-button lgc-assistant-toggle" class:lgc-assistant-on={assistantOpen} onclick={() => (assistantOpen = !assistantOpen)} aria-pressed={assistantOpen} title={t('AI assistant')} data-testid="assistant-toggle">{t('Assistant')}</button>
            {/if}
            {#if administer}<button class="lgc-alarm-badge" class:lgc-alarm-none={alarms === 0} onclick={() => go('variables')} disabled={alarms === 0} title={t('Alarm messages')} data-testid="alarm-badge">
                {t('{n} alarms', {n: alarms}, alarms)}
            </button>{/if}
            {#if version}<span class="hmm-header-text" title={t('Version {v}', {v: version})} data-testid="version">{t('Version {v}', {v: version})}</span>{/if}
            <HelpLink topic="overview" />
            {#if !theme.followsShell}
                <ThemeSwitch theme={theme.choice} onclick={cycleTheme} />
            {/if}
        {/snippet}
    </Header>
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
            <ProgramsTab {overview} bind:open={openProgram} bind:proposal={proposalEdit} bind:table={tables.programs} onactive={setActive} onatstart={setAtStart} onrun={run} onimport={() => go('import')} onsettings={() => go('settings')}
                onsave={saveProgram} ondelete={deleteProgram} ondirty={(d) => (editorDirty = d)} onrefresh={refresh}
                onlink={(item) => show({tab: 'links', item})} />
        {:else if tab === 'schedule'}
            <ScheduleTab {overview} onopen={openIn} onrun={runPending} oncancel={cancelPending} />
        {:else if tab === 'triggers'}
            <TriggersTab {overview} bind:query={triggerQuery} onopen={openIn} />
        {:else if tab === 'history'}
            <HistoryTab {overview} bind:program={historyProgram} bind:query={historyQuery} onopen={openIn} />
        {:else if tab === 'settings'}
            <SettingsTab {overview} onsave={saveSettings} onchanged={refresh} onassistant={assistantChanged} />
        {:else}
            <VariablesTab {overview} bind:table={tables.variables} onsettings={() => go('settings')} onrefresh={refresh} onvalue={setValue} onacknowledge={acknowledge} onacknowledgeall={acknowledgeAll} onsave={save} ondelete={remove} ondeletehelper={removeHelper} />
        {/if}
    </main>
    {#if assistantUI.ready}
        <AssistantPanel bind:open={assistantOpen} context={() => ({program: tab === 'programs' && openProgram ? openProgram : undefined, ...(tab === 'programs' ? editorContext() : {})})} onopen={openProposal} onchanged={refresh} />
    {/if}
    </div>
    <ConfirmDialog open={wanted !== null} title={t('Discard the changes?')} message={t('The program was changed and is not saved yet.')} confirmLabel={t('Discard')} danger testId="confirm-leave"
        onconfirm={() => { const to = wanted; wanted = null; editorDirty = false; if (to) show(to); }} onclose={() => (wanted = null)} />
    <Notices notices={notices.visible} ondismiss={(id) => notices.dismiss(id)} />
</div>
