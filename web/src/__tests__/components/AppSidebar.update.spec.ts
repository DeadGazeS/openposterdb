import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { defineComponent, h, ref } from 'vue'
import { SidebarProvider } from '@/components/ui/sidebar'
import { useAuthStore } from '@/stores/auth'

const getUpdateCheck = vi.fn()
vi.mock('@/lib/api', async (orig) => {
  const actual = await orig<typeof import('@/lib/api')>()
  return { ...actual, adminApi: { ...actual.adminApi, getUpdateCheck: () => getUpdateCheck() } }
})
vi.mock('../../../package.json', () => ({ version: '1.3.0-testing-abc1234' }))
vi.mock('vue-router', () => ({
  useRoute: () => ({ path: '/admin' }),
  useRouter: () => ({ push: vi.fn() }),
  RouterLink: { template: '<a><slot /></a>' },
}))
vi.mock('@/composables/useAdminPrefs', () => ({
  useAdminPrefs: () => ({ prefs: ref({}), savePrefs: vi.fn() }),
}))

import AppSidebar from '@/components/AppSidebar.vue'

function mountSidebar() {
  return mount(defineComponent({ render: () => h(SidebarProvider, null, { default: () => h(AppSidebar) }) }), {
    global: { stubs: { RouterLink: { template: '<a><slot /></a>' } } },
  })
}

describe('AppSidebar update badge (testing build)', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    getUpdateCheck.mockReset()
    vi.stubGlobal('fetch', vi.fn())
  })

  it('shows the server-provided badge for an admin session', async () => {
    useAuthStore().token = 'jwt'
    getUpdateCheck.mockResolvedValue({ ok: true, json: async () => ({ available: true, latest: 'testing +3', url: 'https://example.test/pkg' }) })
    const w = mountSidebar()
    await flushPromises()
    const link = w.find('a[title^="New version"]')
    expect(link.text()).toContain('testing +3')
    expect(link.attributes('href')).toBe('https://example.test/pkg')
    expect(fetch).not.toHaveBeenCalled() // no GitHub Releases lookup
  })

  it('shows nothing when no update is available', async () => {
    useAuthStore().token = 'jwt'
    getUpdateCheck.mockResolvedValue({ ok: true, json: async () => ({ available: false }) })
    const w = mountSidebar()
    await flushPromises()
    expect(w.find('a[title^="New version"]').exists()).toBe(false)
  })

  it('does not call the server without an admin session', async () => {
    mountSidebar()
    await flushPromises()
    expect(getUpdateCheck).not.toHaveBeenCalled()
  })
})
