<script setup lang="ts">
import { useRegleSchema } from '@regle/schemas'
import { MIN_PASSWORD, newPasswordSchema } from '~/schemas/auth'

const api = useApi()
const route = useRoute()
const router = useRouter()
const { pending, error, submit } = useSubmit()
const { r$ } = useRegleSchema({ password: '' }, newPasswordSchema, { autoDirty: false })
const done = ref(false)

// The token follows #, so it is never sent to a server. Drop it from the
// address bar and history once read.
const token = new URLSearchParams(route.hash.slice(1)).get('token')
onMounted(() => router.replace({ hash: '' }))

async function onSubmit() {
  const { valid } = await r$.$validate()
  if (!valid || !token)
    return
  await submit(async () => {
    await api.setPassword(token, r$.$value.password ?? '')
    done.value = true
  })
}
</script>

<template>
  <AuthCard title="Set your password" :error="error">
    <p v-if="done" role="status" class="text-sm">
      Your password is set.
    </p>
    <p v-else-if="!token" class="text-sm">
      This link is incomplete. Open it again from your email, or ask for a new one.
    </p>
    <form v-else novalidate @submit.prevent="onSubmit">
      <FieldGroup>
        <FormInput
          v-model="r$.$value.password"
          label="New password"
          type="password"
          autocomplete="new-password"
          :hint="`At least ${MIN_PASSWORD} characters. A few random words work well.`"
          :errors="r$.password.$errors"
          @blur="r$.password.$touch()"
        />
        <Button type="submit" :disabled="pending">
          Save password
        </Button>
      </FieldGroup>
    </form>
    <NuxtLink v-if="done" to="/login" class="text-sm underline">
      Log in
    </NuxtLink>
    <NuxtLink v-else to="/forgot-password" class="text-sm underline">
      Get a new link
    </NuxtLink>
  </AuthCard>
</template>
