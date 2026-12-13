<script setup lang="ts">
withDefaults(defineProps<{ size?: number }>(), { size: 32 })
</script>

<template>
  <svg :width="size" :height="size" viewBox="0 0 64 64" role="img" aria-label="影仓 VideoVault">
    <rect width="64" height="64" rx="14" fill="#0f172a" />
    <circle cx="32" cy="32" r="18" fill="#2f6df6" />
    <path d="M27 22.5l17 9.5-17 9.5z" fill="#ffffff" />
  </svg>
</template>
