<script>
  import { onMount } from 'svelte'

  // A dialog with a fixed header and footer and a scrolling body. When the body can scroll,
  // a soft shadow appears on that edge so it's obvious there is more.
  let { title, subtitle = '', onclose, busy = false, width = 920, children, footer } = $props()

  let body
  let canUp = $state(false)
  let canDown = $state(false)

  function measure() {
    if (!body) return
    canUp = body.scrollTop > 1
    canDown = body.scrollTop + body.clientHeight < body.scrollHeight - 1
  }

  onMount(() => {
    const onKey = (e) => { if (e.key === 'Escape' && !busy) onclose() }
    window.addEventListener('keydown', onKey)
    // Content changes size (files checked, sections expanding), so re-measure whenever it does.
    const ro = new ResizeObserver(measure)
    ro.observe(body)
    for (const child of body.children) ro.observe(child)
    const mo = new MutationObserver(() => {
      for (const child of body.children) ro.observe(child)
      measure()
    })
    mo.observe(body, { childList: true, subtree: true })
    measure()
    return () => {
      window.removeEventListener('keydown', onKey)
      ro.disconnect()
      mo.disconnect()
    }
  })
</script>

<div class="backdrop" role="presentation" onclick={(e) => e.target === e.currentTarget && !busy && onclose()}>
  <div class="modal" role="dialog" aria-modal="true" aria-label={title} style="--w:{width}px">
    <div class="head">
      <div>
        <h2>{title}</h2>
        {#if subtitle}<p class="muted">{subtitle}</p>{/if}
      </div>
      <button class="x" onclick={onclose} aria-label="Close" disabled={busy}>×</button>
    </div>

    <div class="scroll-wrap" class:up={canUp} class:down={canDown}>
      <div class="body" bind:this={body} onscroll={measure}>
        {@render children()}
      </div>
    </div>

    {#if footer}
      <div class="foot">{@render footer()}</div>
    {/if}
  </div>
</div>

<style>
  .backdrop { position: fixed; inset: 0; background: rgb(0 0 0 / 0.35); display: grid; place-items: center; z-index: 40; }
  .modal {
    background: var(--surface); border-radius: 14px; width: min(var(--w), calc(100vw - 48px)); max-height: calc(100vh - 48px);
    display: flex; flex-direction: column; box-shadow: 0 20px 50px rgb(0 0 0 / 0.25); overflow: hidden;
  }
  .head { display: flex; justify-content: space-between; align-items: flex-start; padding: 20px 24px 12px; }
  h2 { margin: 0; font-size: 20px; }
  .head p { margin: 4px 0 0; }
  .muted { color: var(--muted); }
  .x { border: none; background: none; font-size: 24px; line-height: 1; padding: 0 4px; color: var(--muted); }

  .scroll-wrap { position: relative; min-height: 0; flex: 1; display: flex; flex-direction: column; }
  .body { overflow: auto; padding: 4px 24px 16px; min-height: 0; flex: 1; }
  /* Edge shadows: a fade from the surface colour plus a thin shadow line, shown only when there's more to scroll. */
  .scroll-wrap::before, .scroll-wrap::after {
    content: ''; position: absolute; left: 0; right: 0; height: 36px; pointer-events: none; z-index: 1;
    opacity: 0; transition: opacity 0.15s;
  }
  .scroll-wrap::before {
    top: 0;
    background: linear-gradient(to bottom, var(--surface), color-mix(in srgb, var(--surface) 0%, transparent));
    box-shadow: inset 0 10px 10px -10px rgb(0 0 0 / 0.35);
  }
  .scroll-wrap::after {
    bottom: 0;
    background: linear-gradient(to top, var(--surface), color-mix(in srgb, var(--surface) 0%, transparent));
    box-shadow: inset 0 -10px 10px -10px rgb(0 0 0 / 0.35);
  }
  .scroll-wrap.up::before, .scroll-wrap.down::after { opacity: 1; }

  .foot { display: flex; align-items: flex-end; gap: 10px; flex-wrap: wrap; padding: 12px 24px 20px; border-top: 1px solid var(--border); }
</style>
