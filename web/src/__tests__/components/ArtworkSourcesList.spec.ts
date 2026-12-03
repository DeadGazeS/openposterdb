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
    // The edit leaves the source without a key out: it is off.
    expect(w.props('modelValue')).toBe('v,t')
    w.unmount()
  })

  it('disables an arrow with only locked rows beyond it', () => {
    const w = mountList('t,v,f', { fanartAvailable: false })
    // Rows: k, m, t, v, f (no key): TheTVDB has nothing to swap with below.
    expect((w.find('[data-testid="artwork-down-v"]').element as HTMLButtonElement).disabled).toBe(true)
    expect((w.find('[data-testid="artwork-up-v"]').element as HTMLButtonElement).disabled).toBe(false)
    w.unmount()
  })

  it('hides the eye of a source without a key; it counts as off', () => {
    const w = mountList('t,f,v', { fanartAvailable: false })
    expect(w.find('[data-testid="artwork-eye-f"]').exists()).toBe(false)
    expect(w.find('[data-testid="artwork-no-key-f"]').text()).toBe('no key: off')
    expect(w.find('[data-testid="artwork-source-f"]').text()).not.toMatch(/^\d/)
    expect(w.find('[data-testid="artwork-source-v"]').text()).toMatch(/^2TheTVDB/)
    expect(w.find('[data-testid="artwork-none-warning"]').exists()).toBe(false)
    w.unmount()
  })

  it('lets every source go off: the order is "none" and a warning says so', async () => {
    const w = mountList('t')
    expect(w.find('[data-testid="artwork-eye-wrap-t"]').attributes('title')).toBe('Switch off')
    await w.find('[data-testid="artwork-eye-t"]').trigger('click')
    await flushPromises()
    expect(w.props('modelValue')).toBe('none')
    expect(w.find('[data-testid="artwork-none-warning"]').text()).toContain('No artwork source is on')
    // Switching one on again ends it.
    await w.find('[data-testid="artwork-eye-k"]').trigger('click')
    await flushPromises()
    expect(w.props('modelValue')).toBe('k')
    expect(w.find('[data-testid="artwork-none-warning"]').exists()).toBe(false)
    w.unmount()
  })

  it('keeps the warning live region in the DOM so the warning is announced', async () => {
    const w = mountList('t')
    const region = w.find('[data-testid="artwork-none-status"]')
    expect(region.exists()).toBe(true)
    expect(region.attributes('role')).toBe('status')
    expect(region.text()).toBe('')
    await w.find('[data-testid="artwork-eye-t"]').trigger('click')
    await flushPromises()
    // The same element, now carrying the text.
    expect(w.find('[data-testid="artwork-none-status"]').element).toBe(region.element)
    expect(region.find('[data-testid="artwork-none-warning"]').text()).toContain('No artwork source is on')
    w.unmount()
  })

  it('warns when only sources without a key are on', () => {
    const w = mountList('f', { fanartAvailable: false })
    expect(w.find('[data-testid="artwork-none-warning"]').exists()).toBe(true)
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
