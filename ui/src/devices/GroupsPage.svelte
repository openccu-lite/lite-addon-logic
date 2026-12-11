<script lang="ts">
    // Gruppen (D-10): the heating groups as the WebUI's "Gruppen" page has them - name, type and
    // the devices in it - created, edited (name and devices) and deleted in the page's own
    // dialogs. The system keeps them (hmipserver's groups behind occulited); a group's device is in
    // the device list, its settings are a device's settings page.
    import {onMount} from 'svelte';
    import Dialog from 'occulite-ui/components/Dialog';
    import {t} from 'occulite-ui/i18n';

    import {del, get, message, post, put} from '../api.js';
    import {
        memberName,
        toggle,
        typeName,
        validName,
        type Group,
        type GroupEntry,
        type GroupType,
        type Member,
    } from './groups.js';
    import HelpLink from '../HelpLink.svelte';
    import NoticeBar, {type Notice} from './NoticeBar.svelte';
    import {deviceHash} from './route.js';
    import type {View} from './model.js';

    let {view, backHref}: {view: View; backHref: string} = $props();

    let groups = $state<GroupEntry[] | null>(null);
    let types = $state<GroupType[]>([]);
    let loadError = $state('');
    let notice = $state<Notice | null>(null);
    let busy = $state(false);

    // the editor: a new group (id 0) or one of the list
    let editing = $state(false);
    let groupId = $state(0);
    let name = $state('');
    let type = $state('');
    let members = $state<string[]>([]);
    let known = $state<Member[]>([]);
    let assignable = $state<Member[]>([]);
    let editError = $state('');

    // the group whose deletion is asked for
    let doomed = $state<GroupEntry | null>(null);
    let asking = $state(false);

    async function load() {
        try {
            const [g, ty] = await Promise.all([
                get<{groups: GroupEntry[]}>('api/v1/groups'),
                get<{types: GroupType[]}>('api/v1/groups/types'),
            ]);
            groups = g.groups;
            types = ty.types;
            loadError = '';
        } catch (e) {
            loadError = message(e);
        }
    }
    onMount(() => void load());

    function create() {
        groupId = 0;
        name = '';
        type = types[0]?.id ?? '';
        members = [];
        known = [];
        assignable = types[0]?.assignable ?? [];
        editError = '';
        editing = true;
    }

    async function edit(g: GroupEntry) {
        try {
            const full = await get<Group>(`api/v1/groups/${g.id}`);
            groupId = full.id;
            name = full.name;
            type = full.type;
            members = full.members.map((m) => m.id);
            known = full.members;
            assignable = full.assignable;
            editError = '';
            editing = true;
        } catch (e) {
            notice = {text: t('The group could not be read: {error}', {error: message(e)}), error: true};
        }
    }

    function pickType(id: string) {
        type = id;
        members = [];
        assignable = types.find((ty) => ty.id === id)?.assignable ?? [];
    }

    // every device the editor can show: the group's own and the ones it could take
    const all = $derived([...known, ...assignable.filter((a) => !known.some((k) => k.id === a.id))]);
    const inGroup = $derived(all.filter((m) => members.includes(m.id)));
    const addable = $derived(all.filter((m) => !members.includes(m.id)));

    async function save() {
        if (busy || !validName(name)) return;
        busy = true;
        try {
            const body = {name: name.trim(), members};
            const g = groupId
                ? await put<Group>(`api/v1/groups/${groupId}`, body)
                : await post<Group>('api/v1/groups', {...body, type});
            const n = g.devices_to_configure?.length ?? 0;
            notice = {
                text:
                    (groupId
                        ? t('The group "{name}" has been saved.', {name: g.name})
                        : t('The group "{name}" has been created.', {name: g.name})) +
                    (n ? ' ' + t('Configuration data is being transmitted to {n} devices.', {n}) : ''),
            };
            editing = false;
            await load();
        } catch (e) {
            editError = message(e);
        } finally {
            busy = false;
        }
    }

    async function remove() {
        const g = doomed;
        asking = false;
        if (!g) return;
        busy = true;
        try {
            await del(`api/v1/groups/${g.id}`);
            notice = {text: t('The group "{name}" has been deleted.', {name: g.name})};
            await load();
        } catch (e) {
            notice = {text: t('The group could not be deleted: {error}', {error: message(e)}), error: true};
        } finally {
            busy = false;
            doomed = null;
        }
    }
</script>

<section class="dev-section" data-testid="groups" data-loaded={groups ? '' : undefined}>
    <nav class="dev-crumbs">
        <a href={backHref} data-testid="back">{t('Devices')}</a> <span aria-hidden="true">›</span>
        <span>{t('Groups')}</span>
    </nav>
    <div class="dev-bar">
        <h1 class="dev-title">{t('Groups')} <HelpLink topic="device-groups" /></h1>
        <button
            type="button"
            class="hmm-button hmm-button-primary dev-group-new"
            disabled={!groups || types.length === 0}
            onclick={create}
            data-testid="group-new">{t('New group')}</button
        >
    </div>
    <NoticeBar bind:notice />
    {#if loadError}
        <p class="dev-banner" role="alert" data-testid="groups-error">
            {t('The groups could not be read: {error}', {error: loadError})}
        </p>
    {/if}
    {#if groups && groups.length === 0}
        <p class="dev-muted" data-testid="groups-empty">{t('No group has been created yet.')}</p>
    {:else if groups}
        <table class="dev-table dev-groups-table" data-testid="groups-table">
            <thead>
                <tr>
                    <th class="dev-col-name">{t('Group name')}</th>
                    <th class="dev-col-gtype">{t('Group type')}</th>
                    <th class="dev-col-gdevice">{t('Virtual device')}</th>
                    <th class="dev-col-gactions"><span class="dev-sr">{t('Action')}</span></th>
                </tr>
            </thead>
            <tbody>
                {#each groups as g (g.id)}
                    <tr data-testid="group-row" data-id={g.id}>
                        <td class="dev-col-name" title={g.name}
                            ><span class="dev-name" data-testid="group-name">{g.name}</span><span class="dev-phone-sub"
                                >{typeName(g.type_label, t)} · {g.device}</span
                            ></td
                        >
                        <td class="dev-col-gtype" title={typeName(g.type_label, t)} data-testid="group-type"
                            >{typeName(g.type_label, t)}</td
                        >
                        <td class="dev-col-gdevice"
                            ><a href={deviceHash(`VirtualDevices/${g.device}`)} data-testid="group-device">{g.device}</a
                            ></td
                        >
                        <td class="dev-col-gactions">
                            <div class="dev-group-actions">
                                <button
                                    type="button"
                                    class="hmm-button dev-node-button"
                                    disabled={busy}
                                    onclick={() => edit(g)}
                                    data-testid="group-edit">{t('Edit')}</button
                                >
                                <button
                                    type="button"
                                    class="hmm-button dev-node-button"
                                    disabled={busy}
                                    onclick={() => ((doomed = g), (asking = true))}
                                    data-testid="group-delete">{t('Delete')}</button
                                >
                            </div>
                        </td>
                    </tr>
                {/each}
            </tbody>
        </table>
    {/if}
</section>

<Dialog bind:open={editing} title={groupId ? t('Edit group') : t('New group')} width="640px" testId="group-dialog">
    <div class="dev-group-form">
        <label class="dev-field">
            <span>{t('Group name')}</span>
            <input class="hmm-input" bind:value={name} maxlength="64" data-testid="group-input-name" />
        </label>
        <label class="dev-field">
            <span>{t('Group type')}</span>
            <select
                class="hmm-input"
                value={type}
                disabled={!!groupId}
                onchange={(e) => pickType((e.currentTarget as HTMLSelectElement).value)}
                data-testid="group-input-type"
            >
                {#each types as ty (ty.id)}<option value={ty.id}>{typeName(ty.label, t)}</option>{/each}
            </select>
        </label>
        <div class="dev-group-lists">
            <section data-testid="group-members">
                <h2 class="dev-group-title">{t('Group devices')}</h2>
                {#if inGroup.length === 0}<p class="dev-muted">{t('There are no devices in the group')}</p>{/if}
                <ul>
                    {#each inGroup as m (m.id)}
                        <li class="dev-group-member" data-testid="group-member" data-id={m.id}>
                            <span title={memberName(m, view.devices)}>{memberName(m, view.devices)}</span>
                            <button
                                type="button"
                                class="hmm-button dev-node-button"
                                onclick={() => (members = toggle(members, m.id))}
                                data-testid="group-member-remove">{t('Remove')}</button
                            >
                        </li>
                    {/each}
                </ul>
            </section>
            <section data-testid="group-addable">
                <h2 class="dev-group-title">{t('Devices that can be added')}</h2>
                {#if addable.length === 0}<p class="dev-muted">{t('There are no further devices')}</p>{/if}
                <ul>
                    {#each addable as m (m.id)}
                        <li class="dev-group-member" data-testid="group-candidate" data-id={m.id}>
                            <span title={memberName(m, view.devices)}>{memberName(m, view.devices)}</span>
                            <button
                                type="button"
                                class="hmm-button dev-node-button"
                                onclick={() => (members = toggle(members, m.id))}
                                data-testid="group-member-add">{t('Add')}</button
                            >
                        </li>
                    {/each}
                </ul>
            </section>
        </div>
        {#if editError}<p class="dev-banner" role="alert" data-testid="group-error">
                {t('The group could not be saved: {error}', {error: editError})}
            </p>{/if}
    </div>
    {#snippet buttons()}
        <button type="button" class="hmm-button" onclick={() => (editing = false)} data-testid="group-cancel"
            >{t('Cancel')}</button
        >
        <button
            type="button"
            class="hmm-button hmm-button-primary"
            disabled={busy || !validName(name)}
            onclick={save}
            data-testid="group-save">{t('Save')}</button
        >
    {/snippet}
</Dialog>

<Dialog
    bind:open={asking}
    title={doomed ? t('Delete "{name}"?', {name: doomed.name}) : ''}
    width="440px"
    testId="group-delete-dialog"
>
    <p>{t("The group's virtual device is deleted with it; its devices are controlled on their own again.")}</p>
    {#snippet buttons()}
        <button type="button" class="hmm-button" onclick={() => (asking = false)} data-testid="group-delete-cancel"
            >{t('Cancel')}</button
        >
        <button type="button" class="hmm-button hmm-button-danger" onclick={remove} data-testid="group-delete-confirm"
            >{t('Delete')}</button
        >
    {/snippet}
</Dialog>
