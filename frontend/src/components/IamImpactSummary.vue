<script setup lang="ts">
defineProps<{
  title: string
  items: Array<{
    label: string
    value: string | number
    tone?: 'neutral' | 'warning' | 'danger'
  }>
}>()
</script>

<template>
  <section class="iam-impact-summary" :aria-label="title">
    <h3>{{ title }}</h3>
    <dl>
      <div v-for="item in items" :key="item.label" :class="item.tone ?? 'neutral'">
        <dt>{{ item.label }}</dt>
        <dd>{{ item.value }}</dd>
      </div>
    </dl>
  </section>
</template>
