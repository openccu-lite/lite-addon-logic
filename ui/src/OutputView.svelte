<script lang="ts">
    // "What drives this output?": an actuator output with its virtual channels A, B and C - each
    // with its level, its rule and what feeds it (links, the device's own keys, its week program,
    // Logic programs) - the formula and the result the output reports. Read-only; the rules and
    // levels are set here in a later version, the power-up action on the device page.
    import {i18n, t} from 'occulite-ui/i18n';

    import HelpLink from './HelpLink.svelte';
    import PendingNotice from './PendingNotice.svelte';
    import {ApiError, get} from './api.js';
    import {feederText, formula, levelText, outputDevices, outputNames, powerupText, reportTime, roleText, ruleWord, type Output} from './links.js';

    let {
        iface,
        id,
        onback,
        onlink,
        onprogram,
    }: {iface: string; id: string; onback: () => void; onlink: (item: string) => void; onprogram?: (key: string) => void} = $props();

    let out = $state<Output | null>(null);
    let error = $state('');
    $effect(() => {
        const url = `api/v1/outputs/${encodeURIComponent(iface)}/${encodeURIComponent(id)}?lang=${i18n.language === 'de' ? 'de' : 'en'}`;
        get<Output>(url).then(
            (o) => {
                out = o;
                error = '';
            },
            (e: unknown) => (error = e instanceof ApiError && e.status === 404 ? t('This output is not there (any more).') : e instanceof Error ? e.message : String(e)),
        );
    });

    const title = $derived(out ? out.transmitter_name || out.channels.find((c) => c.letter === 'A')?.name || out.device_name || out.id : '');
    const ruleTitle = (c: Output['channels'][number]) => [c.rule_label && c.rule_text ? `${c.rule_label}: ${c.rule_text}` : (c.rule_text ?? ''), c.rule_2_text ? `${c.rule_2_label ?? ''}: ${c.rule_2_text}` : ''].filter(Boolean).join('\n');
</script>

<section class="lgc-section lgc-section-wide" data-testid="output-view">
    <div class="lgc-section-head">
        <button class="hmm-button" onclick={onback} data-testid="output-back">← {t('Direct links')}</button>
        <HelpLink topic="outputs" />
    </div>
    {#if error}
        <p class="lgc-error" role="alert" data-testid="output-error">{error}</p>
    {:else if !out}
        <p class="lgc-muted">{t('Loading…')}</p>
    {:else}
        <h2 class="lgc-link-title" data-testid="output-title">
            {title} <span class="lgc-muted lgc-small lgc-mono">{out.device_type ?? ''}{out.transmitter ? ' · ' + out.transmitter : ''}</span>
        </h2>
        <p class="lgc-row" data-testid="output-result">
            <strong>{t('Output')}: {levelText(out.result?.value, out.family)}</strong>
            {#if out.result?.at}<span class="lgc-muted lgc-small">({t('reported {time}', {time: reportTime(out.result.at, i18n.language)})})</span>{/if}
        </p>
        {#key out.interface + '/' + out.id}<PendingNotice iface={out.interface} devices={outputDevices(out)} names={outputNames(out)} testId="output-pending" />{/key}
        <div class="lgc-tablewrap">
            <table class="lgc-output-table" data-testid="output-channels">
                <thead>
                    <tr><th>{t('Channel')}</th><th>{t('Level')}</th><th>{t('Rule')}</th><th>{t('Fed by')}</th><th>{t('Role')}</th></tr>
                </thead>
                <tbody>
                    {#each out.channels as c (c.address)}
                        <tr data-testid="output-channel" data-letter={c.letter}>
                            <td><strong>{c.letter ?? ''}</strong> <span class="lgc-muted lgc-small" title={c.address}>{c.name ?? ''}</span></td>
                            <td data-label={t('Level')} data-testid="output-level">{levelText(c.level?.value, out.family)}{#if c.level_2} / {levelText(c.level_2.value, out.family)}{/if}</td>
                            <td data-label={t('Rule')} data-testid="output-rule" title={ruleTitle(c)}>
                                <div>
                                    <span class="lgc-mono">{ruleWord(c.rule)}</span>{#if c.rule_2} / <span class="lgc-mono">{ruleWord(c.rule_2)}</span>{/if}
                                    {#if c.rule_text}<div class="lgc-muted lgc-small lgc-cut">{c.rule_text}</div>{/if}
                                </div>
                            </td>
                            <td data-label={t('Fed by')} data-testid="output-feeders">
                                <div>
                                {#each c.feeders as f, i (i)}
                                    <div class="lgc-cut" data-testid="output-feeder" data-kind={f.kind}>
                                        {#if f.kind === 'program' && f.program && onprogram}
                                            <button class="lgc-linklike" onclick={() => onprogram?.(f.program!)}>{feederText(f, out.family)}</button>
                                        {:else if (f.kind === 'link' || f.kind === 'internal') && f.sender}
                                            <button class="lgc-linklike" onclick={() => onlink(`${out!.interface}/${f.sender}/${c.address}`)}>{feederText(f, out.family)}</button>
                                            {#if f.kind === 'internal'}<span class="lgc-muted lgc-small">({t('device key')})</span>{/if}
                                        {:else}
                                            {feederText(f, out.family)}
                                        {/if}
                                    </div>
                                {:else}
                                    <span class="lgc-muted">{t('nothing')}</span>
                                {/each}
                                </div>
                            </td>
                            <td data-label={t('Role')} data-testid="output-role">{c.role ? roleText(c.role) : ''}</td>
                        </tr>
                    {/each}
                </tbody>
            </table>
        </div>
        {#if out.combinable}
            <p data-testid="output-formula">
                {t('Result')}: <span class="lgc-mono">{formula(out.channels)}</span>
                {#if out.computed !== undefined} = <strong>{levelText(out.computed, out.family)}</strong>{/if}
            </p>
            <p class="lgc-muted lgc-small">{t('The output combines A, B and C by their rules, in this order. A changed rule takes effect at the next level change of one of the three channels.')}</p>
        {/if}
        <p data-testid="output-powerup">
            {t('When the device gets power')}:
            {out.channels.map((c) => `${c.letter ?? ''} ${powerupText(c.powerup, out!.family)}`).join(', ')}
            <span class="lgc-muted lgc-small">({t('set in the device')})</span>
        </p>
        {#each out.errors ?? [] as e (e)}<p class="lgc-error lgc-small" data-testid="output-read-error">{e}</p>{/each}
    {/if}
</section>
