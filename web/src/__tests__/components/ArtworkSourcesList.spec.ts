import { describe, it, expect } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import ArtworkSourcesList from '@/components/ArtworkSourcesList.vue'

function mountList(order: string, props: Record<string, unknown> = {}) {
  const wrapper = mount(ArtworkSourcesList, {
    props: {
      modelValue: order,
      'onUpdate:modelValue': (v: string) => wrapper.setProps({ modelValue: v }),
      ...props,
    },
    attachTo: document.body,
  })
  return wrapper
}

const rowKeys = (w: ReturnType<typeof mountList>) =>
  w.findAll('[data-testid^="artwork-source-"]').map(r => r.attributes('data-testid')!.replace('artwork-source-', ''))

describe('ArtworkSourcesList', () => {
  it('keeps a source without a key in place when a neighbour moves past it', async () => {
    // Rows: k, m, t, f (no key), v. Moving TMDB down swaps it with TheTVDB.
    const w = mountList('t,f,v', { fanartAvailable: false })
    expect(rowKeys(w)).toEqual(['k', 'm', 't', 'f', 'v'])
    await w.find('[data-testid="artwork-down-t"]').trigger('click')
    await flushPromises()
    expect(rowKeys(w)).toEqual(['k', 'm', 'v', 'f', 't'])
    expect(w.props('modelValue')).toBe('v,f,t')
    w.unmount()
  })

  it('disables an arrow with only locked rows beyond it', () => {
    const w = mountList('t,v,f', { fanartAvailable: false })
    // Rows: k, m, t, v, f (no key): TheTVDB has nothing to swap with below.
    expect((w.find('[data-testid="artwork-down-v"]').element as HTMLButtonElement).disabled).toBe(true)
    expect((w.find('[data-testid="artwork-up-v"]').element as HTMLButtonElement).disabled).toBe(false)
    w.unmount()
  })

  it('explains why the eye of a source without a key is disabled', () => {
    const w = mountList('t,v', { fanartAvailable: false })
    const wrap = w.find('[data-testid="artwork-eye-wrap-f"]')
    const eye = w.find('[data-testid="artwork-eye-f"]')
    // Focusable, but marked disabled and described by the reason.
    expect((eye.element as HTMLButtonElement).disabled).toBe(false)
    expect(eye.attributes('aria-disabled')).toBe('true')
    expect(eye.attributes('aria-describedby')).toBe('artwork-reason-f')
    expect(wrap.attributes('title')).toBe('Fanart.tv has no key: skipped')
    expect(w.find('#artwork-reason-f').text()).toBe('Fanart.tv has no key: skipped')
    w.unmount()
  })

  it('explains why the last source on cannot be switched off', () => {
    const w = mountList('t')
    const wrap = w.find('[data-testid="artwork-eye-wrap-t"]')
    expect(wrap.attributes('title')).toBe('At least one source has to stay on')
    expect(w.find('#artwork-reason-t').text()).toBe('At least one source has to stay on')
    // An eye that works has no reason and stays out of the tab order wrapper.
    const other = w.find('[data-testid="artwork-eye-wrap-k"]')
    expect(other.attributes('title')).toBe('Switch on')
    expect(w.find('[data-testid="artwork-eye-k"]').attributes('aria-disabled')).toBeUndefined()
    expect(w.find('#artwork-reason-k').exists()).toBe(false)
    w.unmount()
  })

  it('keeps keyboard focus on the moved row', async () => {
    const w = mountList('t,f,v')
    const up = w.find('[data-testid="artwork-up-f"]')
    ;(up.element as HTMLButtonElement).focus()
    await up.trigger('click')
    await flushPromises()
    expect(document.activeElement?.getAttribute('data-testid')).toBe('artwork-up-f')
    // At the top the up arrow is disabled: focus goes to the down arrow.
    for (let i = 0; i < 3; i++) {
      await w.find('[data-testid="artwork-up-f"]').trigger('click')
      await flushPromises()
    }
    expect(rowKeys(w)[0]).toBe('f')
    expect(document.activeElement?.getAttribute('data-testid')).toBe('artwork-down-f')
    w.unmount()
  })
})
