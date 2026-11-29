<template>
  <span v-if="kind" class="route-icon" :class="'route-icon--' + kind"
    role="img" :aria-label="$t(kind === 'relay' ? 'xray.strictRoutes' : 'xray.standardRoutes')">
    <i-ep-connection v-if="kind === 'relay'" />
    <i-ep-share v-else />
  </span>
</template>

<script setup lang="ts">
defineProps<{ kind?: "standard" | "relay" }>();
</script>

<style scoped>
.route-icon {
  display: inline-grid;
  width: 1.65em;
  height: 1.65em;
  margin-inline-end: 0.36em;
  place-items: center;
  border-radius: 0.4em;
  vertical-align: middle;
}

.route-icon--standard {
  color: #125e51;
  background: #e0f4ea;
}

.route-icon--relay {
  color: #165581;
  background: #e0f2fe;
}

:global(html.dark .route-icon--standard) {
  color: #8be0c7;
  background: #163d34;
}

:global(html.dark .route-icon--relay) {
  color: #7dd3fc;
  background: #153448;
}
</style>
