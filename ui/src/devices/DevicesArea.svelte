<script lang="ts">
    // The devices area of Logic's page (decision D-129, ported from lite-addon-devices): the
    // device list, a device's page, the editor of the rooms and functions - each an address of
    // its own below `#/devices`. The device model comes from the daemon in one request and is
    // loaded again whenever the daemon says it changed (its event stream); Logic's own references
    // to the devices (helpers, the channels' variables) with it. The expert mode is the account's
    // one switch (prefs.svelte.ts), the same as the direct links'.
    import {onMount} from 'svelte';
    import {t} from 'occulite-ui/i18n';

    import {apiUrl, get, message} from '../api.js';
    import {userPrefs} from '../prefs.svelte.js';
    import DeviceList from './DeviceList.svelte';
    import DevicePage from './DevicePage.svelte';
    import FirmwarePage from './FirmwarePage.svelte';
    import GroupsPage from './GroupsPage.svelte';
    import type {Notice} from './NoticeBar.svelte';
    import TaxonomyPage from './TaxonomyPage.svelte';
    import type {View} from './model.js';
    import type {Refs} from './refs.js';
    import {format, listHash, parse, type Route} from './route.js';

    // the address as the page keeps it (App: it follows back and forward); the area writes its
    // own part of it and says so through the binding
    // `place` is the sidebar's place that shows the area: the devices (with their firmware), the
    // rooms and functions, the groups - each an address of its own
    let {hash = $bindable(), place = 'devices'}: {hash: string; place?: string} = $props();

    // the area's route: from the address while it shows the area (the step into it may not have
    // reached the address yet: then the list); the search's typing replaces the history's entry
    // instead of adding one
    let route = $state<Route>(parse(''));
    $effect(() => {
        const start = '#/' + place;
        route = parse(hash.startsWith(start) ? hash : start);
    });
    function navigate(next: Route, push = true) {
        route = next;
        const h = format(next);
        if (h === location.hash) return;
        if (push) history.pushState(history.state, '', h);
        else history.replaceState(history.state, '', h);
        hash = h;
    }

    let view = $state<View | null>(null);
    let refs = $state<Refs | null>(null);
    let loadError = $state('');
    // the list's notice: a device page that is left by a delete says it there
    let listNotice = $state<Notice | null>(null);
    let loading = false;
    let again = false;

    // loads the model and Logic's references; a change announced while a load runs loads once more
    async function load() {
        if (loading) {
            again = true;
            return;
        }
        loading = true;
        try {
            const [v, r] = await Promise.all([get<View>('api/v1/devices/view'), get<Refs>('api/v1/devices/refs').catch(() => null)]);
            view = v;
            refs = r;
            loadError = '';
        } catch (e) {
            loadError = message(e);
        } finally {
            loading = false;
        }
        if (again) {
            again = false;
            await load();
        }
    }

    onMount(() => {
        void load();
        // the daemon's event stream: a "devices" message after every change of the model
        const events = new EventSource(apiUrl('api/v1/devices/events'));
        events.addEventListener('devices', (e) => {
            const rev = (JSON.parse((e as MessageEvent<string>).data) as {revision: number}).revision;
            if (rev !== view?.revision) void load();
        });
        // Logic's own references change with its variables, not with the devices: read them again
        // when the page comes back into view
        const onVisible = () => {
            if (document.visibilityState === 'visible') void load();
        };
        document.addEventListener('visibilitychange', onVisible);
        return () => {
            events.close();
            document.removeEventListener('visibilitychange', onVisible);
        };
    });
</script>

<div class="dev-page" data-testid="page-devices" data-loaded={view ? '' : undefined}>
    {#if loadError}
        <div class="dev-banner" role="alert" data-testid="load-error">
            {t('The page could not reach the addon: {error}', {error: loadError})}
        </div>
    {/if}
    {#if !view}
        {#if !loadError}<p class="dev-muted">{t('Loading…')}</p>{/if}
    {:else if route.groups}
        <GroupsPage {view} />
    {:else if route.firmware}
        <FirmwarePage {view} />
    {:else if route.taxonomy}
        <TaxonomyPage {view} />
    {:else if route.device}
        <DevicePage
            {view}
            id={route.device}
            backHref={listHash(route)}
            expert={userPrefs.expert}
            {refs}
            onleave={(n) => (listNotice = n)}
        />
    {:else}
        <DeviceList {view} {route} {navigate} expert={userPrefs.expert} {refs} bind:notice={listNotice} />
    {/if}
</div>
