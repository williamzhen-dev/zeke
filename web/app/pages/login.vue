<script setup lang="ts">
import { useRegleSchema } from '@regle/schemas'
import { loginSchema } from '~/schemas/auth'

const api = useApi()
const { pending, error, submit } = useSubmit()
// Errors show once a field is left or the form is sent, not while typing.
const { r$ } = useRegleSchema({ email: '', password: '' }, loginSchema, { autoDirty: false })

async function onSubmit() {
  const { valid } = await r$.$validate()
  if (!valid)
    return
  await submit(async () => {
    await api.login(r$.$value.email ?? '', r$.$value.password ?? '')
    await navigateTo('/dashboard')
  })
}
</script>

<template>
  <AuthCard title="Log in" :error="error">
    <form novalidate @submit.prevent="onSubmit">
      <FieldGroup>
        <FormInput
          v-model="r$.$value.email"
          label="Email"
          type="email"
          autocomplete="username"
          :errors="r$.email.$errors"
          @blur="r$.email.$touch()"
        />
        <FormInput
          v-model="r$.$value.password"
          label="Password"
          type="password"
          autocomplete="current-password"
          :errors="r$.password.$errors"
          @blur="r$.password.$touch()"
        />
        <Button type="submit" :disabled="pending">
          Log in
        </Button>
      </FieldGroup>
    </form>
    <NuxtLink to="/forgot-password" class="text-sm underline">
      Forgot your password?
    </NuxtLink>
  </AuthCard>
</template>
