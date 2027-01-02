<script setup lang="ts">
defineProps<{ title: string, error?: string }>()
</script>

<template>
  <main class="flex min-h-svh items-center justify-center p-4">
    <Card class="w-full max-w-sm">
      <CardHeader>
        <h1 class="text-lg font-semibold">
          {{ title }}
        </h1>
      </CardHeader>
      <CardContent class="flex flex-col gap-4">
        <Alert v-if="error" variant="destructive">
          <AlertDescription>
            <!-- API messages are lower case. -->
            <p class="first-letter:uppercase">
              {{ error }}
            </p>
          </AlertDescription>
        </Alert>
        <slot />
      </CardContent>
    </Card>
  </main>
</template>
