<script setup lang="ts">
import { version } from '../../package.json'
import { ref, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { useAuthStore } from '@/stores/auth'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import FreeApiKeyCard from '@/components/FreeApiKeyCard.vue'
import { commonAuthMessage } from '@/lib/auth-result'
import { takeSignInAgainNote } from '@/lib/staleBuild'

const auth = useAuthStore()
const router = useRouter()

const mode = ref<'admin' | 'apikey'>('admin')
const username = ref('')
const password = ref('')
const apiKeyInput = ref('')
const error = ref('')
// Set when a reload for a new build ended a key session (kept in memory only).
const signInAgain = takeSignInAgainNote()
const loading = ref(false)
const checking = ref(true)

onMounted(async () => {
  try {
    const needsSetup = await auth.checkSetupRequired()
    if (needsSetup) {
      router.replace('/setup')
      return
    }
  } catch {
    // API unreachable — stay on login
  }
  checking.value = false
})

async function handleLogin() {
  error.value = ''
  loading.value = true
  try {
    if (mode.value === 'admin') {
      const result = await auth.login(username.value, password.value)
      if (result.ok) {
        router.push('/admin')
      } else {
        error.value = commonAuthMessage(result) ?? 'Invalid username or password'
      }
    } else {
      const result = await auth.loginWithApiKey(apiKeyInput.value)
      if (result.ok) {
        router.push('/individual-image-settings')
      } else if (result.reason === 'forbidden') {
        error.value = 'This API key is disabled.'
      } else {
        error.value = commonAuthMessage(result) ?? 'Invalid API key'
      }
    }
  } catch {
    error.value = 'Login failed'
  } finally {
    loading.value = false
  }
}

function toggleMode() {
  error.value = ''
  mode.value = mode.value === 'admin' ? 'apikey' : 'admin'
}
</script>

<template>
  <main v-if="!checking" class="min-h-screen flex flex-col items-center justify-center gap-6 px-4 py-8">
    <div class="w-full max-w-sm space-y-6">
      <div class="text-center">
        <h1 class="text-2xl font-bold">OpenPosterDB</h1>
        <p class="text-xs text-muted-foreground">v{{ version }}</p>
      </div>

      <form class="space-y-4" @submit.prevent="handleLogin">
        <template v-if="mode === 'admin'">
          <div>
            <Label for="username" class="mb-1">Username</Label>
            <Input
              id="username"
              v-model="username"
              type="text"
              autocomplete="username"
              required
            />
          </div>
          <div>
            <Label for="password" class="mb-1">Password</Label>
            <Input
              id="password"
              v-model="password"
              type="password"
              autocomplete="current-password"
              required
            />
          </div>
        </template>

        <template v-else>
          <div>
            <Label for="apikey" class="mb-1">API Key</Label>
            <Input
              id="apikey"
              v-model="apiKeyInput"
              type="password"
              autocomplete="off"
              required
              class="font-mono"
            />
          </div>
        </template>

        <p v-if="signInAgain && !error" data-testid="sign-in-again" class="text-sm text-muted-foreground">
          OpenPosterDB was updated. Please sign in again.
        </p>
        <p v-if="error" class="text-sm text-destructive">{{ error }}</p>
        <Button type="submit" class="w-full" :disabled="loading">
          {{ loading ? 'Signing in...' : 'Sign in' }}
        </Button>
      </form>

      <p class="text-center text-sm text-muted-foreground">
        <button type="button" class="underline hover:text-foreground" @click="toggleMode">
          {{ mode === 'admin' ? 'Sign in with API key instead' : 'Sign in as admin instead' }}
        </button>
      </p>

      <p v-if="!auth.disablePublicPages" class="text-center text-sm text-muted-foreground">
        <router-link to="/" class="underline hover:text-foreground">&larr; Back to home</router-link>
      </p>

    </div>

    <!-- The free-key card sits outside the narrow form column so it can use the
         same (wider) width as the homepage without stretching the login form. -->
    <div v-if="auth.freeApiKeyEnabled" class="w-full max-w-xl">
      <FreeApiKeyCard />
    </div>
  </main>
</template>
