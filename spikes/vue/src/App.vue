<script setup lang="ts">
import { onMounted, ref } from 'vue'

type PingResponse = {
  status: string
}

const status = ref<string | null>(null)
const error = ref<string | null>(null)

onMounted(async () => {
  try {
    const response = await fetch('/ping')
    if (!response.ok) {
      throw new Error(`HTTP ${response.status}`)
    }
    const data: PingResponse = await response.json()
    status.value = data.status
  } catch (err) {
    error.value = err instanceof Error ? err.message : String(err)
  }
})
</script>

<template>
  <main>
    <h1>Ping</h1>
    <p v-if="error" role="alert">Server unreachable: {{ error }}</p>
    <p v-else-if="status">Server status: {{ status }}</p>
    <p v-else>Loading…</p>
  </main>
</template>
