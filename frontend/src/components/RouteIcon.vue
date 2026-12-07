<template>
  <span v-if="kind && labels[kind]" class="route-icon" :class="'route-icon--' + kind"
    role="img" :aria-label="kind === 'relay' ? $t('xray.strictRoutes') : labels[kind]">
    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.65" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
      <g v-if="kind === 'relay' || kind === 'relay-local'">
        <path d="M3 11a8 8 0 0 1 15.7-2.2M6 15c.4-1.2.5-2.4.5-3.7a4.6 4.6 0 0 1 9-1.5M5.5 20c2.6-2.1 4.1-5.3 4.1-8.7a1.5 1.5 0 0 1 3 0c0 1.3-.2 2.6-.5 3.9M9.5 21c.7-.8 1.3-1.8 1.8-2.8M3.5 14.5l-.7 2.3" />
        <rect x="14" y="15" width="8" height="6" rx="1.4" /><path d="M16 15v-2a2 2 0 0 1 4 0v2m-2 3v.5" />
      </g>
      <path v-else-if="kind === 'vless'" d="M12 3 4 6v6c0 4 3 7 8 9 5-2 8-5 8-9V6l-8-3ZM8 10l4 5 4-5" />
      <path v-else-if="kind === 'hy2'" d="m13 2-8 12h6l-1 8 9-12h-6l1-8Z" />
      <path v-else-if="kind === 'socks5'" d="M8 3v4m8-4v4M6 7h12v3a6 6 0 0 1-12 0V7Zm6 9v5" />
      <g v-else-if="kind === 'http'">
        <rect x="3" y="5" width="18" height="14" rx="2" /><path d="M3 9h18m-11 3-2 2 2 2m4-4 2 2-2 2" />
      </g>
      <path v-else d="M4 12h15m-6-6 6 6-6 6" />
    </svg>
  </span>
</template>

<script setup lang="ts">
defineProps<{ kind?: string }>();

const labels: Record<string, string> = { vless: "VLESS", hy2: "HY2", socks5: "SOCKS5", http: "HTTP", direct: "DIRECT", relay: "BFT", "relay-local": "BFT Local Exit" };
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

.route-icon svg { width: 1.22em; height: 1.22em; }

.route-icon { color: var(--route-ink, var(--hui-muted)); background: color-mix(in srgb, currentColor 13%, var(--hui-surface)); }
.route-icon--vless { --route-ink: #5b38a0; }
.route-icon--hy2 { --route-ink: #125e51; }
.route-icon--socks5 { --route-ink: #945011; }
.route-icon--http { --route-ink: #a03255; }
.route-icon--relay { --route-ink: rgb(52, 211, 153); }
.route-icon--relay-local { --route-ink: #38BDF8; }
:global(html.dark .route-icon--vless) { --route-ink: #d4b7ff; }
:global(html.dark .route-icon--hy2) { --route-ink: #8be0c7; }
:global(html.dark .route-icon--socks5) { --route-ink: #ffc47e; }
:global(html.dark .route-icon--http) { --route-ink: #ffadca; }
</style>
