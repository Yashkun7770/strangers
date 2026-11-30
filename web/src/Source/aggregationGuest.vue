<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from "vue";

const guestCount = ref(0);
let refreshTimer: number | undefined;

async function refreshGuestCount(): Promise<void> {
  try {
    const response = await fetch("/api/guests");
    if (!response.ok) throw new Error(`Guest count request failed: ${response.status}`);
    const result: { guests: number } = await response.json();
    guestCount.value = result.guests;
  } catch (error) {
    console.error("Could not refresh guest count", error);
  }
}

onMounted(() => {
  void refreshGuestCount();
  refreshTimer = window.setInterval(() => void refreshGuestCount(), 15_000);
});

onBeforeUnmount(() => {
  if (refreshTimer !== undefined) window.clearInterval(refreshTimer);
});
</script>

<template>
  <div class="guest-aggregation" aria-live="polite">
    <span class="guest-aggregation__pulse"></span>
    <strong>{{ guestCount }}</strong>
    <span>{{ guestCount === 1 ? "guest here right now" : "guests here right now" }}</span>
  </div>
</template>
