import { describe, it, expect, vi, beforeEach } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { createRouter, createWebHistory } from 'vue-router'
import { useAuthStore } from '@/stores/auth'
import router, { routeGuard } from '@/router/index'

vi.stubGlobal('sessionStorage', {
  getItem: vi.fn(() => null),
  setItem: vi.fn(),
  removeItem: vi.fn(),
})

export function makeRouter() {
  const router = createRouter({
    history: createWebHistory(),
    routes: [
      {
        path: '/',
        name: 'landing',
        component: { template: '<div>Landing</div>' },
      },
      {
        path: '/admin',
        component: { template: '<router-view />' },
        meta: { requiresAuth: true },
        children: [
          { path: '', name: 'dashboard', component: { template: '<div>Dashboard</div>' } },
          { path: 'posters', name: 'posters', component: { template: '<div>Posters</div>' } },
          { path: 'logos', name: 'logos', component: { template: '<div>Logos</div>' } },
          { path: 'backdrops', name: 'backdrops', component: { template: '<div>Backdrops</div>' } },
          { path: 'episodes', name: 'episodes', component: { template: '<div>Episodes</div>' } },
        ],
      },
      {
        path: '/individual-image-settings',
        name: 'individual-image-settings',
        component: { template: '<div>Key Settings</div>' },
        meta: { requiresApiKey: true },
      },
      { path: '/login', name: 'login', component: { template: '<div>Login</div>' } },
      { path: '/setup', name: 'setup', component: { template: '<div>Setup</div>' } },
      { path: '/docs', name: 'docs', component: { template: '<div>Docs</div>' } },
      { path: '/legal', name: 'legal', component: { template: '<div>Legal</div>' } },
    ],
  })
  router.beforeEach(routeGuard)
  return router
}

describe('router', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
  })

  it('unauthenticated user visiting / sees landing page', async () => {
    const router = makeRouter()

    await router.push('/')
    await router.isReady()

    expect(router.currentRoute.value.name).toBe('landing')
  })

  it('unauthenticated user visiting /admin gets redirected to /login', async () => {
    const router = makeRouter()

    await router.push('/admin')
    await router.isReady()

    expect(router.currentRoute.value.name).toBe('login')
  })

  it('admin user visiting / gets redirected to dashboard', async () => {
    const router = makeRouter()
    const auth = useAuthStore()
    auth.token = 'valid-token'

    await router.push('/')
    await router.isReady()

    expect(router.currentRoute.value.name).toBe('dashboard')
  })

  it('admin user visiting /login gets redirected to dashboard', async () => {
    const router = makeRouter()
    const auth = useAuthStore()
    auth.token = 'valid-token'

    await router.push('/login')
    await router.isReady()

    expect(router.currentRoute.value.name).toBe('dashboard')
  })

  it('API key user visiting / gets redirected to individual-image-settings', async () => {
    const router = makeRouter()
    const auth = useAuthStore()
    auth.apiKeyToken = 'jwt-token'

    await router.push('/')
    await router.isReady()

    expect(router.currentRoute.value.name).toBe('individual-image-settings')
  })

  it('API key user visiting /login gets redirected to individual-image-settings', async () => {
    const router = makeRouter()
    const auth = useAuthStore()
    auth.apiKeyToken = 'jwt-token'

    await router.push('/login')
    await router.isReady()

    expect(router.currentRoute.value.name).toBe('individual-image-settings')
  })

  it('unauthenticated user visiting /individual-image-settings gets redirected to /login', async () => {
    const router = makeRouter()

    await router.push('/individual-image-settings')
    await router.isReady()

    expect(router.currentRoute.value.name).toBe('login')
  })

  it('API key user can access /individual-image-settings', async () => {
    const router = makeRouter()
    const auth = useAuthStore()
    auth.apiKeyToken = 'jwt-token'

    await router.push('/individual-image-settings')
    await router.isReady()

    expect(router.currentRoute.value.name).toBe('individual-image-settings')
  })

  it('admin user can access admin routes', async () => {
    const router = makeRouter()
    const auth = useAuthStore()
    auth.token = 'valid-token'

    await router.push('/admin')
    await router.isReady()

    expect(router.currentRoute.value.name).toBe('dashboard')
  })

  it('admin user can access /admin/episodes', async () => {
    const router = makeRouter()
    const auth = useAuthStore()
    auth.token = 'valid-token'

    await router.push('/admin/episodes')
    await router.isReady()

    expect(router.currentRoute.value.name).toBe('episodes')
  })

  it('unauthenticated user visiting /docs with disablePublicPages is redirected to login', async () => {
    const router = makeRouter()
    const auth = useAuthStore()
    auth.disablePublicPages = true

    await router.push('/docs')
    await router.isReady()

    expect(router.currentRoute.value.name).toBe('login')
  })

  it('unauthenticated user visiting /legal with disablePublicPages is redirected to login', async () => {
    const router = makeRouter()
    const auth = useAuthStore()
    auth.disablePublicPages = true

    await router.push('/legal')
    await router.isReady()

    expect(router.currentRoute.value.name).toBe('login')
  })

  it('unauthenticated user visiting / with disablePublicPages is redirected to login', async () => {
    const router = makeRouter()
    const auth = useAuthStore()
    auth.disablePublicPages = true

    await router.push('/')
    await router.isReady()

    expect(router.currentRoute.value.name).toBe('login')
  })

  it('authenticated admin visiting /docs with disablePublicPages can access it', async () => {
    const router = makeRouter()
    const auth = useAuthStore()
    auth.token = 'valid-token'
    auth.disablePublicPages = true

    await router.push('/docs')
    await router.isReady()

    expect(router.currentRoute.value.name).toBe('docs')
  })

  it('unauthenticated user visiting /docs without disablePublicPages can access it', async () => {
    const router = makeRouter()

    await router.push('/docs')
    await router.isReady()

    expect(router.currentRoute.value.name).toBe('docs')
  })
})

describe('router - API key session', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
  })

  it('API key session visiting / redirects to /individual-image-settings', async () => {
    const router = makeRouter()
    const auth = useAuthStore()
    auth.apiKeyToken = 'jwt-token'

    await router.push('/')
    await router.isReady()

    expect(router.currentRoute.value.name).toBe('individual-image-settings')
  })

  it('API key session visiting /admin redirects to /individual-image-settings', async () => {
    const router = makeRouter()
    const auth = useAuthStore()
    auth.apiKeyToken = 'jwt-token'

    await router.push('/admin')
    await router.isReady()

    expect(router.currentRoute.value.name).toBe('individual-image-settings')
  })

  it('API key session visiting /login redirects to /individual-image-settings', async () => {
    const router = makeRouter()
    const auth = useAuthStore()
    auth.apiKeyToken = 'jwt-token'

    await router.push('/login')
    await router.isReady()

    expect(router.currentRoute.value.name).toBe('individual-image-settings')
  })

  it('unauthenticated user visiting /individual-image-settings redirects to /login', async () => {
    const router = makeRouter()
    const auth = useAuthStore()

    await router.push('/individual-image-settings')
    await router.isReady()

    expect(router.currentRoute.value.name).toBe('login')
  })

  it('admin session can access /admin but not /individual-image-settings', async () => {
    const router = makeRouter()
    const auth = useAuthStore()
    auth.token = 'jwt-token'

    await router.push('/admin')
    await router.isReady()
    expect(router.currentRoute.value.name).toBe('dashboard')

    // Admin without apiKey gets bounced from /individual-image-settings → login → dashboard
    await router.push('/individual-image-settings')
    await router.isReady()
    expect(router.currentRoute.value.name).toBe('dashboard')
  })
})

describe('admin image routes', () => {
  it('resolves /admin/landscapes to the landscape list', () => {
    const r = router.resolve('/admin/landscapes')
    expect(r.name).toBe('landscapes')
    expect(r.matched[r.matched.length - 1]?.props?.default).toEqual({ kind: 'landscape' })
  })
})
