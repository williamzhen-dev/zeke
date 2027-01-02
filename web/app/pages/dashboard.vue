<script setup lang="ts">
import type { Artist } from '~/composables/useApi'

definePageMeta({ middleware: 'auth' })

const api = useApi()
const artist = useState<Artist>('artist')
const { pending, error, submit } = useSubmit()

function logout() {
  return submit(async () => {
    await api.logout()
    clearNuxtState('artist')
    await navigateTo('/login')
  })
}
</script>

<template>
  <AuthCard :title="`Hi, ${artist?.name}`" :error="error">
    <p class="text-muted-foreground text-sm">
      Your inquiries and appointments will appear here.
    </p>
    <Button variant="outline" :disabled="pending" @click="logout">
      Log out
    </Button>
  </AuthCard>
</template>
