<script lang="ts">
    // The programs that name a device on its page: Logic's own answer (GET api/v1/devices/using,
    // the same the program list narrowed to a device asks), each program a link into the
    // programs, and "Show in the programs" for that narrowed list. Nothing is shown for a device
    // no program uses; an error says so in one line.
    import {i18n, t} from 'occulite-ui/i18n';

    import {get, message} from '../api.js';
    import HelpLink from '../HelpLink.svelte';
    import {routeHash} from '../route.js';
    import type {Device} from './model.js';

    interface Using {
        programs: {key: string; name: string}[];
    }

    let {device}: {device: Device} = $props();

    let using = $state<Using | null>(null);
    let error = $state('');

    $effect(() => {
        const id = device.id;
        const ac = new AbortController();
        error = '';
        get<Using>(`api/v1/devices/using?device=${encodeURIComponent(id)}&lang=${i18n.language}`, ac.signal).then(
            (r) => (using = r),
            (e) => {
                if (!ac.signal.aborted) error = message(e);
            },
        );
        return () => ac.abort();
    });

    const listHash = $derived(`#/programs?device=${encodeURIComponent(device.id).replace(/%2F/g, '/').replace(/%3A/g, ':')}`);
</script>

{#if error}
    <p class="dev-muted" data-testid="device-programs-error">{t('The programs could not be read: {error}', {error})}</p>
{:else if using && using.programs.length > 0}
    <section class="dev-refs" data-testid="device-programs">
        <h2 class="dev-set-section">{t('Programs')} <HelpLink topic="program-list-device" /></h2>
        <ul class="dev-refs-list">
            {#each using.programs as p (p.key)}
                <li data-testid="device-program"><a href={routeHash({tab: 'programs', item: p.key})}>{p.name || p.key}</a></li>
            {/each}
        </ul>
        <p><a href={listHash} data-testid="device-programs-all">{t('Show in the programs')}</a></p>
    </section>
{/if}
