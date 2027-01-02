<script setup lang="ts">
defineOptions({ inheritAttrs: false })
defineProps<{ label: string, errors: string[], hint?: string }>()
const model = defineModel<string>({ required: true })
const id = useId()
</script>

<template>
  <Field :data-invalid="errors.length > 0">
    <FieldLabel :for="id">
      {{ label }}
    </FieldLabel>
    <Input
      v-bind="$attrs"
      :id="id"
      :model-value="model"
      :aria-invalid="errors.length > 0"
      :aria-describedby="errors.length ? `${id}-error` : hint ? `${id}-hint` : undefined"
      @update:model-value="model = String($event)"
    />
    <FieldDescription v-if="hint" :id="`${id}-hint`">
      {{ hint }}
    </FieldDescription>
    <FieldError :id="`${id}-error`" :errors="errors" />
  </Field>
</template>
