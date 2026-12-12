<script lang="ts">
    // One program as the CCU shows it: "Bedingung: Wenn…", "Sonst, wenn…", "Sonst…", each with
    // its condition lines and its "Aktivität: Dann…". From here it is edited, copied or removed.
    import {i18n, t} from 'occulite-ui/i18n';

    import ConfirmDialog from './ConfirmDialog.svelte';
    import DryRunDialog from './DryRunDialog.svelte';
    import HelpLink from './HelpLink.svelte';
    import MenuButton, {type MenuEntry} from './MenuButton.svelte';
    import RunHistory from './RunHistory.svelte';
    import TriggerList from './TriggerList.svelte';
    import VersionsDialog from './VersionsDialog.svelte';
    import {get} from './api.js';
    import {conditionChannels, endName, linkItem, outputItem, programChannels, virtualReads, type LinkList, type LinkRow, type OutputRef} from './links.js';
    import {askAssistant, assistantUI} from './ask.svelte.js';
    import {valuesText} from './editor.js';
    import {channelLabels} from './labels.svelte.js';
    import {actionText, blockText, dateTime, edgeText, lineNumbers, lineText, programState, ruleHeading, runTrigger, wallTime, type Context, type Overview, type ProgramView, type TimeLine} from './model.js';

    let {
        view,
        ctx,
        overview,
        onback,
        onactive,
        onrun,
        onsettings,
        onedit,
        onsource,
        oncopy,
        ondelete,
        onrestored,
        onlink,
    }: {
        view: ProgramView;
        ctx: Context;
        overview: Overview;
        onback: () => void;
        onactive: (key: string, active: boolean) => void;
        onrun: (key: string, mode: string) => void;
        onsettings: () => void;
        onedit: () => void;
        /** Opens the program in the source editor. */
        onsource: () => void;
        oncopy: () => void;
        ondelete: () => void;
        /** A version was brought back: the page's data is asked again. */
        onrestored: () => void;
        /** Opens a direct link (its route item) in the links tab. */
        onlink?: (item: string) => void;
    } = $props();

    // the direct links into the channels this program writes: a quiet line under the activity
    // (the same channel switched two ways is often meant, but worth knowing)
    let links = $state<Record<string, LinkRow[]>>({});
    $effect(() => {
        const channels = programChannels(view.program);
        channelLabels.want(channels, i18n.language);
        if (channels.length === 0) {
            links = {};
            return;
        }
        const q = channels.map((c) => 'receiver=' + encodeURIComponent(c)).join('&');
        get<LinkList>(`api/v1/links?lang=${i18n.language === 'de' ? 'de' : 'en'}&${q}`).then(
            (l) => {
                const by: Record<string, LinkRow[]> = {};
                for (const r of l.links) (by[`${r.interface}/${r.receiver.address}`] ??= []).push(r);
                links = by;
            },
            () => (links = {}),
        );
    });
    // a condition on A, B or C of an output reads an input, not the output: the hint names the
    // channel that reports the output (links-plan §1.6)
    let virtual = $state<Record<string, OutputRef>>({});
    $effect(() => {
        const channels = conditionChannels(view.program);
        const devices = [...new Set(channels.map((c) => c.slice(0, c.indexOf(':') < 0 ? c.length : c.indexOf(':'))))];
        if (devices.length === 0) {
            virtual = {};
            return;
        }
        Promise.all(devices.map((d) => get<{outputs: OutputRef[]}>(`api/v1/outputs?device=${encodeURIComponent(d)}`).then((o) => o.outputs, () => [] as OutputRef[]))).then(
            (all) => (virtual = virtualReads(channels, all.flat())),
        );
    });
    const lineChannel = (line: {device?: {interface: string; address: string}}) => (line.device ? `${line.device.interface}/${line.device.address}` : '');

    const actionChannel = (a: (typeof view.program.rules)[number]['then'][number]) =>
        a.kind === 'set' && a.device ? `${a.device.interface}/${a.device.address}` : a.kind === 'channel' && a.channel ? a.channel : '';

    let asking = $state(false);
    let trying = $state(false);
    let versions = $state(false);

    const p = $derived(view.program);
    const st = $derived(programState(view));
    // the properties only where they differ from a new program's: visible, operable, not internal, not at start
    const deviations = $derived([!p.visible && t('not visible'), !p.operable && t('not operable'), p.internal && t('internal'), p.at_start && t('evaluated at system start')].filter((x): x is string => !!x));
    const numbers = $derived(lineNumbers(p));

    // the action row (task 99): Edit, Run ▾, Explain - More ▾; a faulty program says why it does not run
    const blocked = $derived(view.problems.length > 0 ? t('The program has a problem: fix it first.') : '');
    const runEntries = $derived<MenuEntry[]>([
        {id: 'check', label: t('Evaluate now'), testId: 'run-check', disabled: !!blocked, title: blocked || t('The program checks its condition now and runs what it says.')},
        {id: 'then', label: t('Run the first "Then"'), testId: 'run-then', disabled: !!blocked, title: blocked || t('The activities of the first "Then" run now, whatever the condition says.')},
        {id: 'dry', label: t('Dry run…'), testId: 'dry-run', disabled: !!blocked, title: blocked || t('What the program would do - nothing is sent or written.')},
    ]);
    const moreEntries = $derived<MenuEntry[]>([
        {id: 'source', label: t('source.button'), testId: 'program-source', title: t('Edit the program as the text of its file')},
        {id: 'copy', label: t('Copy'), testId: 'program-copy'},
        {id: 'versions', label: t('Versions…'), testId: 'program-versions'},
        {id: 'delete', label: t('Delete…'), testId: 'program-delete', danger: true, separator: true},
    ]);
    function runSelect(id: string) {
        if (id === 'dry') trying = true;
        else onrun(p.key, id);
    }
    function moreSelect(id: string) {
        if (id === 'source') onsource();
        else if (id === 'copy') oncopy();
        else if (id === 'versions') versions = true;
        else if (id === 'delete') asking = true;
    }

    // the time module lines as the engine sees them: asked again whenever the page's data is
    let times = $state<Record<number, TimeLine>>({});
    $effect(() => {
        const key = view.program.key;
        void view.state;
        if (!view.time) {
            times = {};
            return;
        }
        get<{lines: TimeLine[]}>(`api/v1/programs/${key}/times`).then(
            (r) => (times = Object.fromEntries(r.lines.map((l) => [l.line, l]))),
            () => {},
        );
    });
</script>

<section class="lgc-section lgc-section-wide lgc-program-read" data-testid="program-detail">
    <div class="lgc-section-head lgc-program-head">
        <button class="hmm-button" onclick={onback} data-testid="program-back">‹ {t('Programs')}</button>
        <input type="checkbox" class="lgc-toggle" role="switch" checked={p.active} aria-label={t('active')} title={p.active ? t('Active: click to switch it off') : t('Inactive: click to switch it on')} disabled={view.script || view.problems.length > 0} onchange={(e) => onactive(p.key, e.currentTarget.checked)} data-testid="detail-active" />
        <h2 data-testid="program-name">{p.name}</h2>
        {#if st.kind !== 'ok'}<span class={'lgc-pill ' + st.kind} data-testid="detail-state">{st.label}</span>{/if}
        <HelpLink topic="programs" />
    </div>
    {#if p.note}<p class="lgc-muted" data-testid="program-note">{p.note}</p>{/if}

    <div class="lgc-kv lgc-kv-compact">
        <span>{t('Last run')}</span>
        <span data-testid="detail-last-run">
            {#if view.state.last_run}{dateTime(view.state.last_run.time, i18n.language)} · {blockText(view.state.last_run.block)} · <span data-testid="detail-last-trigger">{runTrigger(view.state.last_run.trigger, ctx)}</span>{:else}–{/if}
        </span>
        {#if view.time}
            <span>{t('Next time')} <HelpLink topic="time-next" /></span>
            <span data-testid="detail-next-time">{wallTime(view.state.next_time, i18n.language)}</span>
        {/if}
        {#if deviations.length > 0}
            <span>{t('Properties')}</span>
            <span data-testid="detail-properties" title={p.at_start ? t('Once after every start of the system the program is checked with its conditions, as a CCU does.') : undefined}>{deviations.join(' · ')}</span>
        {/if}
    </div>

    {#each view.problems as problem (problem)}
        <div class="lgc-error" class:lgc-problem-ask={assistantUI.ready} role="alert" data-testid="program-problem">
            <span>{problem}</span>
            {#if assistantUI.ready}
                <button class="lgc-linklike lgc-small" onclick={() => askAssistant(t('What does this problem mean, and how do I fix it?'), {program: p.key, problem})} data-testid="problem-explain">{t('Explain')}</button>
            {/if}
        </div>
    {/each}
    {#if view.state.failures}
        <div class="lgc-warning">{t('{n} writes refused', {n: view.state.failures}, view.state.failures)}: {view.state.last_failure}</div>
    {/if}
    {#if view.script}
        <div class="lgc-warning" data-testid="script-pointer">
            {t('This program holds a script. Scripts do not run here, so the program stays inactive; the script is kept as text. For such tasks Node-RED (RedMatic), Home Assistant or ioBroker are the right tools.')}
            <HelpLink topic="import-what" />
        </div>
    {/if}
    {#if view.state.no_position}
        <div class="lgc-warning" data-testid="no-location">
            {t('Sunrise and sunset need the location of the system: without it this time module never triggers.')}
            <button class="lgc-linklike" onclick={onsettings} data-testid="go-settings">{t('Set the location')}</button>
            <HelpLink topic="time-location" />
        </div>
    {/if}
    {#if view.state.no_clock}
        <div class="lgc-warning" data-testid="no-clock">
            {t('The clock of the system is not set yet: time modules wait until it is.')}
            <HelpLink topic="time-clock" />
        </div>
    {/if}

    <div class="lgc-actions lgc-program-actions" data-testid="program-actions">
        <button class="hmm-button lgc-primary" onclick={onedit} data-testid="program-edit">{t('Edit')}</button>
        <MenuButton label={t('Run')} testId="program-run-menu" entries={runEntries} onselect={runSelect} />
        {#if assistantUI.ready}
            <button class="hmm-button" onclick={() => askAssistant(t('What does this program do, and when?'), {program: p.key})} title={t('The assistant explains this program.')} data-testid="program-explain">{t('Explain')}</button>
            <HelpLink topic="assistant-context" />
        {/if}
        <!-- (in the row with the other actions: alone at the window's far end it is overlooked) -->
        <MenuButton label={t('More')} testId="program-more-menu" entries={moreEntries} onselect={moreSelect} />
    </div>

    <!-- the program's rules, and beside them on a wide window what it looks at and what it did -->
    <div class="lgc-program-layout">
    <div class="lgc-program-main">
    {#each p.rules as rule, ri (ri)}
        <div class="lgc-rule" data-testid="rule-{ri}">
            <h3>{ruleHeading(rule, ri)} {#if ri === 0}<HelpLink topic="triggers" />{/if}{#if rule.else}<HelpLink topic="else" />{/if}</h3>
            {#if rule.when}
                {#if rule.when.groups.length === 0}
                    <p class="lgc-muted lgc-indent">{t('No condition: always true.')}</p>
                {/if}
                {#each rule.when.groups as group, gi (gi)}
                    {#if gi > 0}<div class="lgc-junction lgc-junction-outer">{rule.when.op === 'all' ? t('AND') : t('OR')}</div>{/if}
                    <div class="lgc-group">
                        {#each group.lines as line, li (li)}
                            {@const lt = lineText(line, ctx)}
                            {#if li > 0}<div class="lgc-junction">{group.op === 'all' ? t('AND') : t('OR')}</div>{/if}
                            <div class="lgc-line" class:lgc-line-unknown={lt.unknown} data-testid="line">
                                <span class="lgc-line-mark" title={lt.timeCheck ? t('A time module triggers the program at its times whatever its mode says - as on the CCU.') : lt.triggers ? t('This line triggers the program.') : ''} data-testid="line-mark">{lt.triggers ? '⚡' : ''}</span>
                                <span class="lgc-line-kind">{lt.kind}</span>
                                <span class="lgc-line-subject">{lt.subject}{#if lt.paramRaw}{' '}<span class="lgc-param" title={lt.paramRaw} data-testid="detail-line-param">{lt.param}</span>{:else if lt.param}{' '}<span class="lgc-mono lgc-small" data-testid="detail-line-param">{lt.param}</span>{/if}</span>
                                <span class="lgc-line-comparison">{#if lt.not}<strong>{t('not')}</strong> {/if}{lt.comparison}</span>
                                <span class="lgc-line-mode">{lt.mode}</span>
                            </div>
                            {@const read = virtual[lineChannel(line)]}
                            {#if read}
                                <p class="lgc-muted lgc-small lgc-indent" data-testid="line-virtual">
                                    ⚠ {t('This channel is an input of an output (A, B or C), not the output itself: its state is reported by channel {channel}.', {channel: read.transmitter ?? ''})}
                                    {#if onlink}<button class="lgc-linklike" onclick={() => onlink(outputItem(read.interface, read.id))} data-testid="line-virtual-output">{t('Show the output')}</button>{/if}
                                </p>
                            {/if}
                            {#if line.time}
                                {@const tl = times[numbers[ri]?.[gi]?.[li] ?? 0]}
                                <div class="lgc-timeline lgc-small" data-testid="time-line">
                                    <span class="lgc-timeline-state">{#if tl?.active}<span class="lgc-flag" data-testid="time-active">{t('true now')}</span>{/if}</span>
                                    <span class="lgc-timeline-next" data-testid="time-next">
                                        {t('next')}:
                                        {#each tl?.next ?? [] as edge, ei (ei)}{ei > 0 ? ' · ' : ''}<span class="lgc-nowrap">{wallTime(edge.at, i18n.language)}{edge.kind === 'point' ? '' : ' (' + edgeText(edge.kind) + ')'}</span>{:else} –{/each}
                                    </span>
                                    <span class="lgc-timeline-last" data-testid="time-last">{t('last')}: {#if tl?.last}{wallTime(tl.last.at, i18n.language)}{tl.last.kind === 'point' ? '' : ' (' + edgeText(tl.last.kind) + ')'}{:else}–{/if}</span>
                                    <HelpLink topic="time" />
                                </div>
                            {/if}
                        {/each}
                    </div>
                {/each}
            {/if}
            <h4>
                {rule.else ? t('Activity:') : t('Activity: Then…')}
                {#if rule.cancel_pending}<span class="lgc-flag" title={t('Before it runs, running delays for the targets of this block are ended - other programs\' too.')} data-testid="cancel-pending">{t('ends running delays')}</span>{/if}
                {#if ri === 0}<HelpLink topic="delays" />{/if}
            </h4>
            {#if rule.then.length === 0}
                <p class="lgc-muted lgc-indent">{t('(no activity)')}</p>
            {/if}
            {#each rule.then as action, ai (ai)}
                {@const at = actionText(action, ctx)}
                <div class="lgc-line" class:lgc-line-unknown={at.unknown} class:lgc-line-skipped={at.skipped} data-testid="action">
                    <span class="lgc-line-mark">{ai + 1}</span>
                    <span class="lgc-line-kind">{at.kind}</span>
                    <span class="lgc-line-subject">{at.subject}{#if at.paramRaw}{' '}<span class="lgc-param" title={at.paramRaw} data-testid="detail-action-param">{at.param}</span>{:else if at.param}{' '}<span class="lgc-mono lgc-small" data-testid="detail-action-param">{at.param}</span>{/if}</span>
                    <span class="lgc-line-comparison" title={action.kind === 'channel' ? valuesText(action.values ?? []) : undefined}>{at.what}</span>
                    <span class="lgc-line-mode">{at.timing}</span>
                </div>
                {#if at.script}<pre class="lgc-code lgc-script" data-testid="script-text">{at.script}</pre>{/if}
                {@const linked = links[actionChannel(action)] ?? []}
                {#if linked.length}
                    <p class="lgc-muted lgc-small lgc-indent" data-testid="action-links">
                        {t('Also controlled by a direct link:')}
                        {#each linked as l, li (linkItem(l))}{li ? ', ' : ' '}{#if onlink}<button class="lgc-linklike" onclick={() => onlink(linkItem(l))}>{endName(l.sender)} → {endName(l.receiver)}</button>{:else}{endName(l.sender)} → {endName(l.receiver)}{/if}{/each}
                    </p>
                {/if}
            {/each}
        </div>
    {/each}
    </div>

    <div class="lgc-program-side">
    <div class="lgc-rule" data-testid="program-triggers">
        <h3>{t('What this program looks at')} <HelpLink topic="triggers-page" /></h3>
        <TriggerList {overview} program={p.key} />
    </div>

    <div class="lgc-rule" data-testid="program-history">
        <h3>{t('History')} <HelpLink topic="trace" /></h3>
        <RunHistory {overview} program={p.key} />
    </div>
    </div>
    </div>
</section>
<ConfirmDialog open={asking} title={t('Delete the program?')} message={t('{name} is removed. Its earlier versions stay in the history.', {name: p.name})} confirmLabel={t('Delete')} danger testId="confirm-program-delete"
    onconfirm={() => { asking = false; ondelete(); }} onclose={() => (asking = false)} />
{#if trying}<DryRunDialog program={p} {ctx} onclose={() => (trying = false)} />{/if}
{#if versions}<VersionsDialog kind="programs" key={p.key} name={p.name} onclose={() => (versions = false)} onrestored={onrestored} />{/if}
