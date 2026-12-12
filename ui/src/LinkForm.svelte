<script lang="ts" module>
    import {SimpleViewEngine} from 'homematic-device-config/engine';

    import {FetchDataSource} from './hdc-source.js';

    // one engine for the page: its data files are fetched once
    const engine = new SimpleViewEngine(new FetchDataSource());
</script>

<script lang="ts">
    // A link's profile and values as the device-configuration engine shows them: the profile
    // cards and the chosen profile's few values; in the expert view also every value of both
    // sides. Both are views of one edited state - the link's values with what was changed and is
    // not applied yet: a change in the profile's fields shows among the expert view's values at
    // once, marked as changed, and a value changed there shows in the profile's fields where the
    // profile has it. A value the profile cannot have makes the link an own setting: the page
    // says so, and nothing is put back.
    //
    // The profile's fields keep their room whichever profile is chosen: every offered profile's
    // fields are laid out in the same place, the chosen one's shown and the others' only taking
    // their room - so the block is as tall as the tallest profile, and what follows it (the expert
    // view's values, the buttons) does not move when another profile is chosen. Choosing a profile applies it (the engine's applyProfile: the profile's values and
    // UI_HINT, so the CCU's WebUI recognises it too), a field's change is kept; what is to be
    // written goes to the host as `onedit` - nothing is written here. Loaded on demand: the
    // engine and its data are not in the page's bundle.
    import type {Language, LinkTypeQueries, SimpleLinkResult, Writes} from 'homematic-device-config/engine';
    import ParameterForm from 'homematic-device-config/svelte/ParameterForm';
    import ProfilePicker from 'homematic-device-config/svelte/ProfilePicker';
    import {i18n, t} from 'occulite-ui/i18n';

    import {changedWrites, type Edit, type Values} from './link-edit.js';
    import type {LinkDetail} from './links.js';

    let {
        detail,
        disabled = false,
        expert = false,
        profile,
        onedit = () => {},
    }: {
        detail: LinkDetail;
        disabled?: boolean;
        expert?: boolean;
        /** The profile a new link starts with (the route's ?profile=); the first offered one otherwise. */
        profile?: number;
        /** What the edit writes now: a new link everything the profile sets, a link what changed. */
        onedit?: (edit: Edit, view: SimpleLinkResult | null) => void;
    } = $props();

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

    const language = $derived((i18n.language === 'de' ? 'de' : 'en') as Language);
    const base = $derived(detail.receiver_paramset.values as Values);
    const senderBase = $derived((detail.sender_paramset?.values ?? {}) as Values);
    const description = $derived(detail.receiver_paramset.description);

    let edited = $state<Values>({});
    let senderEdited = $state<Values>({});
    let chosen = $state<number | undefined>(undefined);
    let view = $state<SimpleLinkResult | null>(null);
    let error = $state('');
    let started = '';

    const values = $derived({...base, ...edited});
    const senderValues = $derived({...senderBase, ...senderEdited});
    // what differs from the device's values and is not applied yet: marked in both views (a new
    // link has nothing to differ from)
    const changed = $derived(detail.new ? undefined : Object.keys(changedWrites(base, edited)));
    const senderChanged = $derived(detail.new ? undefined : Object.keys(changedWrites(senderBase, senderEdited)));

    function request(profileId?: number) {
        return {
            interfaceName: detail.interface,
            sender: detail.sender_end,
            receiver: detail.receiver_end,
            description,
            values,
            language,
            queries: queries(detail),
            ...(profileId === undefined ? {} : {profileId}),
        };
    }

    function emit() {
        const edit: Edit = detail.new
            ? {receiver: {...edited}, sender: {...senderEdited}}
            : {receiver: changedWrites(base, edited), sender: changedWrites(senderBase, senderEdited)};
        onedit(edit, view);
    }

    /** A profile chosen: its values applied to the link, UI_HINT set (the WebUI's way: the profile the link follows keeps its own values, every other one starts from its presets). */
    async function choose(id: number) {
        const types = view?.types;
        if (!types) return;
        const profiles = await engine.easy.profilesFor(types.receiverType, types.senderType);
        const p = profiles.find((x) => x.id === id);
        if (!p) return;
        const own = !detail.new && id === view?.detected?.id;
        const applied = engine.easy.applyProfile(p, own ? base : values, description, {keepCurrent: own});
        const changes: Values = {};
        for (const param of [...Object.keys(p.params), 'UI_HINT']) {
            const v = applied.values[param];
            if (v !== undefined && param in description) changes[param] = v as Values[string];
        }
        edited = {...edited, ...changes};
        chosen = id;
        view = await engine.link(request(id));
        emit();
    }

    // a link opened anew starts from its own values (a new one from the profile asked for)
    $effect(() => {
        const key = `${detail.interface}/${detail.sender_end.address}/${detail.receiver_end.address}/${detail.links_revision}/${detail.new ? 'new' : ''}/${language}`;
        if (key === started) return;
        const fresh = !started.startsWith(key.slice(0, key.lastIndexOf('/')));
        started = key;
        if (fresh) {
            edited = {};
            senderEdited = {};
            chosen = undefined;
        }
        engine.link(request(chosen)).then(
            async (v) => {
                view = v;
                error = '';
                if (fresh && detail.new) {
                    const first = profile !== undefined && v.offered.some((p) => p.id === profile) ? profile : v.offered[0]?.id;
                    if (first !== undefined) await choose(first);
                    else emit();
                } else if (fresh) emit();
            },
            (e: Error) => (error = e.message),
        );
    });

    // the fields of every offered profile, for the room they take (asked once per link: which
    // fields a profile has does not follow the values typed)
    let rooms = $state<SimpleLinkResult[]>([]);
    let roomsFor = '';
    $effect(() => {
        const v = view;
        if (!v) return;
        const key = `${started}/${v.offered.map((p) => p.id).join(',')}`;
        if (key === roomsFor) return;
        roomsFor = key;
        void Promise.all(v.offered.map((p) => engine.link(request(p.id)))).then(
            (all) => {
                if (roomsFor === key) rooms = all;
            },
            () => {},
        );
    });

    async function change(writes: Writes) {
        edited = {...edited, ...(writes as Values)};
        view = await engine.link(request(chosen ?? view?.profile?.id));
        emit();
    }

    /** A value changed among the expert view's: the profile is asked again - the values may have left it. */
    async function changeAny(writes: Writes) {
        edited = {...edited, ...(writes as Values)};
        const current = chosen ?? view?.profile?.id;
        const found = await engine.link(request());
        if (found.profile?.id === current) view = current === undefined ? found : await engine.link(request(current));
        else {
            // (another profile fits now, or none: the fields follow the values, nothing is put back)
            chosen = undefined;
            view = found;
        }
        emit();
    }

    function changeSender(writes: Writes) {
        senderEdited = {...senderEdited, ...(writes as Values)};
        emit();
    }

    /** The expert profile: the link says "own setting" (UI_HINT 0), its values stay as they are. */
    async function ownSetting() {
        edited = {...edited, UI_HINT: '0'};
        chosen = undefined;
        view = await engine.link(request());
        emit();
    }
</script>

{#if error}
    <p class="lgc-error" data-testid="link-form-error">{error}</p>
{:else if !view}
    <p class="lgc-muted">{t('Loading…')}</p>
{:else}
    <div class="lgc-link-form" data-testid="link-form">
        <div class="lgc-profile" data-testid="link-profile">
            <ProfilePicker offered={view.offered} selected={view.profile?.id} custom={view.custom && view.profile === undefined} customLabel={view.summaryParts.profile} {disabled} onselect={(id) => void choose(id)} />
            <div class="lgc-profile-fields" data-testid="link-profile-fields">
                {#if view.profile}
                    <div class="lgc-profile-shown">
                        <ParameterForm groups={view.groups} {description} {values} {disabled} {changed} onchange={(w) => void change(w)} idPrefix="lgc-link" />
                    </div>
                {/if}
                {#each rooms as room (room.profile?.id)}
                    {#if room.profile && room.profile.id !== view.profile?.id}
                        <div class="lgc-profile-room" aria-hidden="true" inert>
                            <ParameterForm groups={room.groups} {description} {values} disabled idPrefix={`lgc-link-room-${room.profile.id}`} />
                        </div>
                    {/if}
                {/each}
            </div>
        </div>
        {#if view.custom && !view.profile && view.offered.length > 0}
            <p class="lgc-notice lgc-small" role="status" data-testid="link-custom">{t('These values fit no profile: an own setting. Choosing a profile sets its values again.')}</p>
        {/if}
        {#if expert}
            <div class="lgc-expert-block" data-testid="link-expert">
                {#if 'UI_HINT' in description}
                    <div class="lgc-row">
                        <button class="hmm-button" type="button" onclick={() => void ownSetting()} {disabled} data-testid="link-own-setting">{t('Own setting (expert)')}</button>
                    </div>
                {/if}
                <ParameterForm mode="all" {description} {values} {disabled} {changed} onchange={(w) => void changeAny(w)} idPrefix="lgc-link-all" title={t('Receiver: every value')} />
                {#if detail.sender_paramset}
                    <ParameterForm mode="all" description={detail.sender_paramset.description} values={senderValues} {disabled} changed={senderChanged} onchange={changeSender} idPrefix="lgc-link-sender" title={t('Sender: every value')} />
                {/if}
            </div>
        {/if}
    </div>
{/if}
