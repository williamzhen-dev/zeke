<script setup lang="ts">
import { useRegleSchema } from '@regle/schemas'
import { forgotPasswordSchema } from '~/schemas/auth'

const api = useApi()
const { pending, error, submit } = useSubmit()
const { r$ } = useRegleSchema({ email: '' }, forgotPasswordSchema, { autoDirty: false })
const sent = ref(false)

async function onSubmit() {
  const { valid } = await r$.$validate()
  if (!valid)
    return
  await submit(async () => {
    await api.requestPasswordReset((r$.$value.email ?? '').trim())
    sent.value = true
  })
}
</script>

<template>
  <AuthCard title="Reset your password" :error="error">
    <p v-if="sent" role="status" class="text-sm">
      If that address has an account, we've emailed it a link.
    </p>
    <form v-else novalidate @submit.prevent="onSubmit">
      <FieldGroup>
        <FormInput
          v-model="r$.$value.email"
          label="Email"
          type="email"
          autocomplete="username"
          :errors="r$.email.$errors"
          @blur="r$.email.$touch()"
        />
        <Button type="submit" :disabled="pending">
          Email me a link
        </Button>
      </FieldGroup>
    </form>
    <NuxtLink to="/login" class="text-sm underline">
      Back to log in
    </NuxtLink>
  </AuthCard>
</template>
