import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import BadgeImg from '@/components/BadgeImg.vue'

const badgePreview = vi.fn()
vi.mock('@/lib/api', () => ({ badgePreview: (p: unknown) => badgePreview(p) }))

const okResponse = () => ({ ok: true, blob: async () => new Blob(['x']) })

describe('BadgeImg', () => {
  beforeEach(() => {
    badgePreview.mockReset()
    badgePreview.mockResolvedValue(okResponse())
    URL.createObjectURL = vi.fn(() => 'blob:one')
    URL.revokeObjectURL = vi.fn()
  })
  afterEach(() => vi.unstubAllGlobals())

  it('posts the params and shows the blob URL', async () => {
    const w = mount(BadgeImg, { props: { params: { source: 'imdb', value: '8.7' } } })
    await flushPromises()
    expect(badgePreview).toHaveBeenCalledWith({ source: 'imdb', value: '8.7' })
    expect(w.find('img').attributes('src')).toBe('blob:one')
  })

  it('refetches when params change and revokes the old blob', async () => {
    const w = mount(BadgeImg, { props: { params: { source: 'imdb', value: '8.7' } } })
    await flushPromises()
    await w.setProps({ params: { source: 'imdb', value: '9.0' } })
    await flushPromises()
    expect(badgePreview).toHaveBeenCalledTimes(2)
    expect(URL.revokeObjectURL).toHaveBeenCalledWith('blob:one')
  })

  it('ignores a stale response', async () => {
    let first!: (v: unknown) => void
    badgePreview.mockReturnValueOnce(new Promise((r) => { first = r }))
    const w = mount(BadgeImg, { props: { params: { value: 'a' } } })
    await w.setProps({ params: { value: 'b' } })
    await flushPromises()
    ;(URL.createObjectURL as ReturnType<typeof vi.fn>).mockClear()
    first(okResponse())
    await flushPromises()
    expect(URL.createObjectURL).not.toHaveBeenCalled()
    expect(w.find('img').attributes('src')).toBe('blob:one')
  })

  it('shows no image on an error response', async () => {
    badgePreview.mockResolvedValue({ ok: false })
    const w = mount(BadgeImg, { props: { params: { value: 'a' } } })
    await flushPromises()
    expect(w.find('img').attributes('src')).toBeUndefined()
  })

  it('revokes the blob on unmount', async () => {
    const w = mount(BadgeImg, { props: { params: { value: 'a' } } })
    await flushPromises()
    w.unmount()
    expect(URL.revokeObjectURL).toHaveBeenCalledWith('blob:one')
  })

  it('fetches only once scrolled into view when IntersectionObserver exists', async () => {
    let cb!: (e: { isIntersecting: boolean }[]) => void
    vi.stubGlobal('IntersectionObserver', class {
      constructor(c: typeof cb) { cb = c }
      observe() {}
      disconnect() {}
    })
    mount(BadgeImg, { props: { params: { value: 'a' } } })
    await flushPromises()
    expect(badgePreview).not.toHaveBeenCalled()
    cb([{ isIntersecting: true }])
    await flushPromises()
    expect(badgePreview).toHaveBeenCalledTimes(1)
  })
})
