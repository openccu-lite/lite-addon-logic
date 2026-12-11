<script lang="ts" module>
    import {SimpleViewEngine} from 'homematic-device-config/engine';

    import {FetchDataSource} from './hdc-source.js';

    // one engine for the page: its data files are fetched once
    const engine = new SimpleViewEngine(new FetchDataSource());
</script>

<script lang="ts">
    // A link's profile and values as the device-configuration engine shows them, read-only for
    // now (editing comes with the link editor). Loaded on demand: the engine and its data are not
    // in the page's bundle.
    import type {Language, LinkTypeQueries, SimpleLinkResult} from 'homematic-device-config/engine';
    import {ProfileForm} from 'homematic-device-config/svelte';
    import {i18n, t} from 'occulite-ui/i18n';

    import type {LinkDetail} from './links.js';

    let {detail}: {detail: LinkDetail} = $props();

    // the engine's reads, answered from what the daemon read with the link
    function queries(d: LinkDetail): LinkTypeQueries {
        return {
            master: async (a) => {
                const m = d.queries.master[a];
                return m ? {values: m.values, description: m.description} : undefined;
            },
            channelMode: async (a) => d.queries.channelMode[a] ?? '',
            linkParamsetId: async (a) => d.queries.linkParamsetId[a] ?? '',
            linked: async (s, r) => d.queries.linked.some(([a, b]) => a === s && b === r),
        };
    }

    let view = $state<SimpleLinkResult | null>(null);
    let error = $state('');
    $effect(() => {
        const d = detail;
        const language = (i18n.language === 'de' ? 'de' : 'en') as Language;
        engine
            .link({
                interfaceName: d.interface,
                sender: d.sender_end,
                receiver: d.receiver_end,
                description: d.receiver_paramset.description,
                values: d.receiver_paramset.values,
                language,
                queries: queries(d),
            })
            .then(
                (v) => {
                    view = v;
                    error = '';
                },
                (e: Error) => (error = e.message),
            );
    });
</script>

{#if error}
    <p class="lgc-error" data-testid="link-form-error">{error}</p>
{:else if !view}
    <p class="lgc-muted">{t('Loading…')}</p>
{:else}
    <div class="lgc-link-form" data-testid="link-form">
        <ProfileForm {view} description={detail.receiver_paramset.description} values={detail.receiver_paramset.values} disabled />
    </div>
{/if}
