<script setup lang="ts">
import { ref } from "vue";
import GuestAggregation from "./Source/aggregationGuest.vue";
import VideoStage from "./features/video/VideoStage.vue";
import { useVideoChat } from "./features/video/useVideoChat";

const {
  state,
  localStream,
  remoteStream,
  microphoneOn,
  cameraOn,
  errorMessage,
  statusLabel,
  start,
  skip,
  stopCall,
  toggleMicrophone,
  toggleCamera,
} = useVideoChat();

const showSafety = ref(false);

function dismissNotice(): void {
  errorMessage.value = "";
}

function stateHeading(): string {
  if (state.value === "connecting") return "Opening your room.";
  if (state.value === "requesting") return "A moment for your camera.";
  if (state.value === "searching") return "Somewhere out there.";
  if (state.value === "connecting-peer") return "A new face is just around the corner.";
  if (state.value === "connected") return "";
  if (state.value === "ended") return "That was a moment.";
  return "Someone new is out there.";
}

function stateCaption(): string {
  if (state.value === "connecting") return "Getting everything ready…";
  if (state.value === "requesting") return "Your camera and microphone stay off until you allow them.";
  if (state.value === "searching") return "Finding a person for a face-to-face hello.";
  if (state.value === "connecting-peer") return "Making a private connection between you two.";
  if (state.value === "ended") return "No pressure. There’s always another hello.";
  return "Meet someone new for a real, face-to-face conversation.";
}
</script>

<template>
  <main class="app-shell">
    <header class="topbar">
      <a class="wordmark" href="/" aria-label="Unknowns home">
        <span class="brand-mark"><span></span><span></span><span></span></span>
        unknowns<span class="brand-period">.</span>
      </a>
      <GuestAggregation />
      <button class="safety-link" @click="showSafety = true"><span>✳</span> A little safety note</button>
    </header>

    <section class="video-layout">
      <VideoStage
        :local-stream="localStream"
        :remote-stream="remoteStream"
        :camera-on="cameraOn"
        :connected="state === 'connected'"
        :state-text="statusLabel"
        :heading="stateHeading()"
        :caption="stateCaption()"
      >
        <template #controls>
          <div class="call-controls">
            <div class="call-status">
              <span class="call-status-indicator" :class="{ 'call-status-indicator--live': state === 'connected' }"></span>
              <span>{{ statusLabel }}</span>
            </div>
            <div class="control-actions">
              <template v-if="localStream">
                <button
                  class="round-control"
                  :class="{ 'round-control--off': !microphoneOn }"
                  :aria-label="microphoneOn ? 'Mute microphone' : 'Turn microphone on'"
                  :title="microphoneOn ? 'Mute microphone' : 'Turn microphone on'"
                  @click="toggleMicrophone"
                >{{ microphoneOn ? "♩" : "♩̸" }}</button>
                <button
                  class="round-control"
                  :class="{ 'round-control--off': !cameraOn }"
                  :aria-label="cameraOn ? 'Turn camera off' : 'Turn camera on'"
                  :title="cameraOn ? 'Turn camera off' : 'Turn camera on'"
                  @click="toggleCamera"
                >{{ cameraOn ? "▣" : "▧" }}</button>
                <button class="hangup-button" aria-label="End video session" title="End video session" @click="stopCall">×</button>
              </template>
              <button
                v-if="state === 'connected'"
                class="skip-button"
                aria-label="Skip this person and find someone new"
                @click="skip"
              >Skip <span>↗</span></button>
              <button
                v-else-if="state === 'idle' || state === 'ended'"
                class="start-button"
                :disabled="state === 'connecting'"
                @click="start"
              >{{ state === "ended" ? "Meet someone else" : "Start video" }} <span>→</span></button>
              <button v-else-if="state === 'searching' || state === 'connecting-peer'" class="searching-button" disabled>
                <span class="searching-spinner"></span> {{ state === "searching" ? "Finding someone" : "Connecting" }}
              </button>
            </div>
          </div>
        </template>
      </VideoStage>

      <aside class="stage-caption">
        <div>
          <span class="caption-eyebrow"><span></span> NO PROFILES. NO PRESSURE.</span>
          <h1>Faces, not profiles<span>.</span></h1>
          <p>One honest hello can take you anywhere.</p>
        </div>
        <span class="privacy-note"><span>⌁</span> Direct, private video</span>
      </aside>
    </section>

    <footer class="app-footer">
      <span>Made for the in-between moments <i>♥</i></span>
      <span>Your camera starts only when you choose.</span>
    </footer>

    <div v-if="showSafety || errorMessage" class="modal-backdrop" @click.self="showSafety = false; dismissNotice()">
      <section class="modal-card" role="dialog" aria-modal="true">
        <button class="modal-close" aria-label="Close" @click="showSafety = false; dismissNotice()">×</button>
        <template v-if="errorMessage">
          <span class="modal-spark">!</span>
          <h2>One little hiccup.</h2>
          <p>{{ errorMessage }}</p>
        </template>
        <template v-else>
          <span class="modal-spark">✳</span>
          <h2>Look after yourself.</h2>
          <p>Your camera and microphone stay off until you choose Start. Once connected, the other person can see and hear you. You can mute, turn off your camera, or skip whenever you want.</p>
          <p>Video travels directly between browsers; Unknowns does not record or store calls. Direct connections may reveal network details to the other person. Don’t share personal information, and leave if something feels wrong.</p>
        </template>
        <button class="modal-done" @click="showSafety = false; dismissNotice()">Got it</button>
      </section>
    </div>
  </main>
</template>
