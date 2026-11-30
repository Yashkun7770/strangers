<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";

const props = defineProps<{
  localStream: MediaStream | null;
  remoteStream: MediaStream | null;
  cameraOn: boolean;
  connected: boolean;
  stateText: string;
  heading: string;
  caption: string;
}>();

const stage = ref<HTMLElement | null>(null);
const localVideo = ref<HTMLVideoElement | null>(null);
const remoteVideo = ref<HTMLVideoElement | null>(null);
const isFullscreen = ref(false);
const pipActive = ref(false);
const localPreviewMinimized = ref(false);
const fullscreenFallback = ref(false);

const canUsePictureInPicture = computed(() =>
  typeof document !== "undefined" && document.pictureInPictureEnabled && Boolean(localVideo.value?.requestPictureInPicture),
);

watch(
  () => props.localStream,
  async (stream) => {
    if (!localVideo.value) return;
    localVideo.value.srcObject = stream;
    if (stream) await localVideo.value.play().catch(() => undefined);
  },
  { immediate: true, flush: "post" },
);

watch(
  () => props.remoteStream,
  async (stream) => {
    if (!remoteVideo.value) return;
    remoteVideo.value.srcObject = stream;
    if (stream) await remoteVideo.value.play().catch(() => undefined);
  },
  { immediate: true, flush: "post" },
);

function updateFullscreen(): void {
  isFullscreen.value = Boolean(document.fullscreenElement) || fullscreenFallback.value;
}

onMounted(() => document.addEventListener("fullscreenchange", updateFullscreen));
onBeforeUnmount(() => document.removeEventListener("fullscreenchange", updateFullscreen));

async function toggleFullscreen(): Promise<void> {
  try {
    if (document.fullscreenElement) {
      await document.exitFullscreen();
      fullscreenFallback.value = false;
    } else if (fullscreenFallback.value) {
      fullscreenFallback.value = false;
    } else if (stage.value?.requestFullscreen) {
      await stage.value.requestFullscreen();
    } else {
      fullscreenFallback.value = true;
    }
  } catch {
    fullscreenFallback.value = !fullscreenFallback.value;
  }
  updateFullscreen();
}

async function togglePictureInPicture(): Promise<void> {
  if (!localVideo.value) return;
  try {
    if (document.pictureInPictureElement) {
      await document.exitPictureInPicture();
    } else if (canUsePictureInPicture.value) {
      await localVideo.value.requestPictureInPicture();
    } else {
      localPreviewMinimized.value = !localPreviewMinimized.value;
    }
  } catch {
    localPreviewMinimized.value = !localPreviewMinimized.value;
  }
  pipActive.value = Boolean(document.pictureInPictureElement);
}
</script>

<template>
  <section ref="stage" class="video-stage" :class="{ 'video-stage--live': connected, 'video-stage--fullscreen-fallback': fullscreenFallback }">
    <video ref="remoteVideo" class="remote-video" autoplay playsinline></video>
    <div v-if="!connected" class="remote-placeholder">
      <div class="placeholder-orbit"><span class="placeholder-star">✳</span><span class="placeholder-face">?</span></div>
      <span class="placeholder-eyebrow">{{ stateText }}</span>
      <h2>{{ heading }}</h2>
      <p>{{ caption }}</p>
    </div>
    <div v-else class="remote-label"><span class="video-live-dot"></span> STRANGER <i>·</i> LIVE</div>

    <div
      class="self-preview"
      :class="{ 'self-preview--minimized': localPreviewMinimized && !pipActive, 'self-preview--off': !cameraOn }"
    >
      <video ref="localVideo" autoplay muted playsinline></video>
      <div v-if="!cameraOn" class="camera-off"><span>◉</span><small>Camera off</small></div>
      <div class="self-label"><span></span> YOU</div>
      <button
        class="preview-size-button"
        :aria-label="localPreviewMinimized ? 'Expand your preview' : 'Minimize your preview'"
        :title="localPreviewMinimized ? 'Expand preview' : 'Minimize preview'"
        @click="togglePictureInPicture"
      >{{ localPreviewMinimized ? "↗" : "−" }}</button>
    </div>

    <div class="stage-top-controls">
      <span class="stage-quality"><span></span> PRIVATE, ONE-TO-ONE</span>
      <button
        class="stage-icon-button"
        :aria-label="isFullscreen ? 'Exit fullscreen' : 'Enter fullscreen'"
        :title="isFullscreen ? 'Exit fullscreen' : 'Fullscreen'"
        @click="toggleFullscreen"
      >{{ isFullscreen ? "⤢" : "⛶" }}</button>
    </div>

    <slot name="controls"></slot>
  </section>
</template>


