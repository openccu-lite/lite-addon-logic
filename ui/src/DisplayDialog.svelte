<script lang="ts">
    // The display composer: the lines of a display channel with what the kind of display offers -
    // a text or one the device keeps, an icon, on the HmIP-WRCD where the text stands and whether
    // the line is inverted, on the HM-Dis-WM55 the text's colour - an optional signal tone (and the
    // HM-Dis-EP-WM55's flash), and a preview that follows what is typed. The HB-DIS-EP-75BW takes
    // its command as the CCU writes it. Nothing changes before "Apply".
    import {Dialog} from 'occulite-ui';
    import {t} from 'occulite-ui/i18n';

    import HelpLink from './HelpLink.svelte';
    import {COLOR_SWATCHES, DISPLAY_KINDS, EP_FLASHES, displayFormAs, displayProblem, ICON_GLYPHS, previewText, SPECS, type DisplayForm, type DisplayKind} from './display.js';
    import type {Env} from './editor.js';

    let {channel, name, display, fixed = true, env, onsave, onclose}: {
        channel: string;
        /** The channel as the row shows it. */
        name: string;
        display: DisplayForm;
        /** The kind of display follows from the channel's device; false: the system does not know the device, the kind is chosen here. */
        fixed?: boolean;
        env: Env;
        onsave: (display: DisplayForm) => void;
        onclose: () => void;
    } = $props();

    // svelte-ignore state_referenced_locally
    let form = $state<DisplayForm>({...display, lines: display.lines.map((l) => ({...l}))});
    let tried = $state(false);
    const spec = $derived(SPECS[form.kind]);
    const problem = $derived(displayProblem(channel, form, env));
    const PLACEHOLDERS = ['{value}', '{var:…}', '{program}', '{trigger}', '{time}'];
    // the HM-Dis-WM55 is a coloured display on black, the others are black on white
    const dark = $derived(form.kind === 'HM-Dis-WM55');

    function invert(i: number, on: boolean) {
        Object.assign(form.lines[i]!, on ? {color: 'WHITE', background: 'BLACK'} : {color: 'BLACK', background: 'WHITE'});
    }

    function setKind(kind: DisplayKind) {
        form = displayFormAs(form, kind);
    }

    function save() {
        tried = true;
        if (problem) return;
        onsave(form);
    }
</script>

<Dialog open title={t('Display {channel}', {channel: name})} width="48rem" {onclose} testId="display-dialog">
    <form class="lgc-dsp" onsubmit={(e) => { e.preventDefault(); save(); }}>
        {#if !fixed}
            <div class="lgc-dsp-sound lgc-dsp-kindrow">
                <label class="lgc-dsp-label" for="lgc-dsp-kind">{t('Kind of display')}</label>
                <select id="lgc-dsp-kind" class="hmm-select" value={form.kind} onchange={(e) => setKind(e.currentTarget.value as DisplayKind)} data-testid="display-kind">
                    {#each DISPLAY_KINDS as kind (kind)}<option value={kind}>{kind || 'HmIP-WRCD'}</option>{/each}
                </select>
            </div>
        {/if}
        <p class="lgc-small lgc-muted lgc-vals-intro" data-testid="display-intro">
            {#if spec.raw}
                {t('This display takes its command as the CCU writes it: the bytes, separated by commas, 0x02 first and 0x03 last.')}
            {:else if spec.wrcd}
                {t('Up to five lines, each with a text, an icon or both. A line with neither is left as the display has it.')}
            {:else}
                {t('Up to {n} lines, each with a text (its own or one the device keeps), an icon or both. A line with neither stays empty.', {n: spec.lines})}
            {/if}
            <HelpLink topic={spec.wrcd ? 'display' : 'display-submit'} />
        </p>
        {#if spec.raw}
            <textarea class="hmm-input lgc-dsp-raw lgc-mono" rows="4" spellcheck="false" autocomplete="off" aria-label={t('Command')} placeholder="0x02,…,0x03" bind:value={form.raw} data-testid="display-raw"></textarea>
        {:else}
            <div class="lgc-dsp-body">
                <div class="lgc-dsp-lines">
                    {#each form.lines as line, i (i)}
                        <div class="lgc-dsp-row" class:lgc-dsp-sub={!spec.wrcd} class:lgc-dsp-colored={!spec.wrcd && spec.colors.length > 0} data-testid="display-line-{i + 1}">
                            <span class="lgc-ed-mark">{i + 1}</span>
                            {#if spec.presets > 0}
                                <select class="hmm-select" aria-label={t('What line {n} shows', {n: i + 1})} bind:value={line.preset} data-testid="display-preset">
                                    <option value={0}>{t('own text')}</option>
                                    {#each Array.from({length: spec.presets}, (_, j) => j + 1) as n (n)}<option value={n}>{t('text {n}', {n})}</option>{/each}
                                </select>
                            {/if}
                            <input class="hmm-input lgc-dsp-text" type="text" spellcheck="false" autocomplete="off" placeholder={line.preset ? t('text {n} of the device', {n: line.preset}) : t('Text')} aria-label={t('Text of line {n}', {n: i + 1})}
                                disabled={line.preset > 0} bind:value={line.text} data-testid="display-text" />
                            <select class="hmm-select lgc-dsp-icon" aria-label={t('Icon of line {n}', {n: i + 1})} bind:value={line.icon} data-testid="display-icon">
                                <option value="">{t('no icon')}</option>
                                {#if line.icon && !spec.icons.includes(line.icon)}<option value={line.icon}>{line.icon}</option>{/if}
                                {#each spec.icons as icon (icon)}<option value={icon} title={icon}>{t('icon.' + icon)}</option>{/each}
                            </select>
                            {#if spec.wrcd}
                                <select class="hmm-select lgc-dsp-align" aria-label={t('Alignment of line {n}', {n: i + 1})} bind:value={line.align} data-testid="display-align">
                                    <option value="LEFT">{t('left')}</option>
                                    <option value="CENTER">{t('centred')}</option>
                                    <option value="RIGHT">{t('right')}</option>
                                </select>
                                <label class="lgc-check lgc-dsp-invert" title={t('White on black instead of black on white')}><input type="checkbox" checked={line.background === 'BLACK'} onchange={(e) => invert(i, e.currentTarget.checked)} data-testid="display-invert" /> <span>{t('inverted')}</span></label>
                            {:else if spec.colors.length > 0}
                                <select class="hmm-select" aria-label={t('Colour of line {n}', {n: i + 1})} bind:value={line.color} data-testid="display-color">
                                    {#each spec.colors as color (color)}<option value={color}>{t('colour.' + color)}</option>{/each}
                                </select>
                            {/if}
                        </div>
                    {/each}
                </div>
                <div class="lgc-dsp-side">
                    <div class="lgc-dsp-preview" class:lgc-dsp-dark={dark} aria-label={t('Preview')} data-testid="display-preview">
                        {#each form.lines as line, i (i)}
                            <div class="lgc-dsp-shown" style:background={line.background === 'BLACK' || dark ? '#111' : '#f4f4ee'}
                                style:color={dark ? COLOR_SWATCHES[line.color] : line.color === 'WHITE' ? '#f4f4ee' : '#111'}
                                style:justify-content={line.align === 'LEFT' ? 'flex-start' : line.align === 'RIGHT' ? 'flex-end' : 'center'} data-testid="display-shown-{i + 1}">
                                {#if line.icon}<span class="lgc-dsp-glyph" title={line.icon}>{ICON_GLYPHS[line.icon] ?? '▫'}</span>{/if}<span class="lgc-dsp-chars">{line.preset ? '‹' + t('text {n}', {n: line.preset}) + '›' : previewText(line.text, spec.width)}</span>
                            </div>
                        {/each}
                    </div>
                    <div class="lgc-small lgc-muted">{t('Preview: close to the display, not its exact picture.')}</div>
                </div>
            </div>
            {#if spec.sounds.length > 0}
                <div class="lgc-dsp-sound">
                    <label class="lgc-dsp-label" for="lgc-dsp-sound">{t('Signal tone')}</label>
                    <select id="lgc-dsp-sound" class="hmm-select" bind:value={form.sound} data-testid="display-sound">
                        <option value="">{t('none')}</option>
                        {#each spec.sounds as sound (sound)}<option value={sound} title={sound}>{spec.wrcd ? t('entry.' + sound) : t('tone.' + sound)}</option>{/each}
                    </select>
                    <select class="hmm-select" class:lgc-vals-off={!form.sound} aria-label={t('Repetitions')} bind:value={form.repetitions} disabled={!form.sound} data-testid="display-repetitions">
                        <option value={0}>{t('entry.NO_REPETITION')}</option>
                        {#each Array.from({length: 14}, (_, i) => i + 1) as n (n)}<option value={n}>{t('{n} repetitions', {n}, n)}</option>{/each}
                        <option value={15}>{t('entry.INFINITE_REPETITIONS')}</option>
                    </select>
                    <select class="hmm-select" class:lgc-vals-off={!form.sound} aria-label={t('Pause between two')} bind:value={form.interval} disabled={!form.sound} data-testid="display-interval">
                        {#each spec.intervals as n (n)}<option value={n}>{t('every {n} s', {n})}</option>{/each}
                    </select>
                </div>
            {/if}
            {#if spec.flash}
                <div class="lgc-dsp-sound">
                    <label class="lgc-dsp-label" for="lgc-dsp-flash">{t('Flash')}</label>
                    <select id="lgc-dsp-flash" class="hmm-select" bind:value={form.flash} data-testid="display-flash">
                        <option value="">{t('none')}</option>
                        {#each EP_FLASHES as flash (flash)}<option value={flash}>{t('flash.' + flash)}</option>{/each}
                    </select>
                </div>
            {/if}
            <p class="lgc-small lgc-muted" data-testid="display-placeholders">
                {t('In a text:')} {#each PLACEHOLDERS as p (p)}<code>{p}</code>{' '}{/each}
                <HelpLink topic="display-text" />
            </p>
        {/if}
        <div class="lgc-error-inline lgc-reserve" role="alert" data-testid="display-error">{tried ? problem : ''}</div>
    </form>
    {#snippet buttons()}
        <button class="hmm-button" onclick={onclose}>{t('Cancel')}</button>
        <button class="hmm-button lgc-primary" onclick={save} data-testid="display-save">{t('Apply')}</button>
    {/snippet}
</Dialog>
