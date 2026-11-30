import { computed, onBeforeUnmount, onMounted, ref } from "vue";

type VideoState = "connecting" | "idle" | "requesting" | "searching" | "connecting-peer" | "connected" | "ended";
type SignalMessage = {
  type: string;
  peerId?: string;
  initiator?: boolean;
  payload?: RTCSessionDescriptionInit | RTCIceCandidateInit;
};

const ICE_SERVERS: RTCIceServer[] = [
  { urls: "stun:stun.cloudflare.com:3478" },
  { urls: "stun:stun.l.google.com:19302" },
];

export function useVideoChat() {
  const state = ref<VideoState>("connecting");
  const localStream = ref<MediaStream | null>(null);
  const remoteStream = ref<MediaStream | null>(null);
  const microphoneOn = ref(true);
  const cameraOn = ref(true);
  const errorMessage = ref("");
  const sessionId = ref("");
  const statusLabel = computed(() => ({
    connecting: "Getting things ready",
    idle: "Ready when you are",
    requesting: "Warming up your camera",
    searching: "Finding someone new",
    "connecting-peer": "Making a connection",
    connected: "You’re face to face",
    ended: "Connection ended",
  })[state.value]);

  let socket: WebSocket | null = null;
  let peer: RTCPeerConnection | null = null;
  let shouldCloseSocket = false;
  let signalQueue = Promise.resolve();

  onMounted(async () => {
    try {
      const response = await fetch("/api/session", { method: "POST" });
      if (!response.ok) throw new Error("Couldn’t open a video room. Please refresh and try again.");
      const session: { id: string } = await response.json();
      sessionId.value = session.id;
      const protocol = window.location.protocol === "https:" ? "wss:" : "ws:";
      socket = new WebSocket(`${protocol}//${window.location.host}/ws/${session.id}`);
      socket.onopen = () => {
        state.value = "idle";
      };
      socket.onmessage = ({ data }: MessageEvent<string>) => {
        signalQueue = signalQueue.then(() => handleSignal(JSON.parse(data) as SignalMessage)).catch((error: unknown) => {
          showError(errorMessageFrom(error, "The video connection could not be established."));
          state.value = "idle";
          closePeer();
        });
      };
      socket.onerror = () => showError("Couldn’t reach the video room. Check your connection and refresh.");
      socket.onclose = () => {
        if (!shouldCloseSocket) {
          closePeer();
          stopLocalMedia();
          state.value = "idle";
          showError("Your connection to the room was interrupted. Refresh to try again.");
        }
      };
    } catch (error: unknown) {
      showError(errorMessageFrom(error, "Couldn’t connect to Unknowns."));
      state.value = "idle";
    }
  });

  onBeforeUnmount(() => {
    shouldCloseSocket = true;
    socket?.close();
    closePeer();
    stopLocalMedia();
  });

  async function start(): Promise<void> {
    if (!socket || socket.readyState !== WebSocket.OPEN) {
      showError("Your room is still connecting. Try again in a moment.");
      return;
    }
    if (!localStream.value) {
      state.value = "requesting";
      try {
        localStream.value = await navigator.mediaDevices.getUserMedia({
          audio: { echoCancellation: true, noiseSuppression: true, autoGainControl: true },
          video: {
            width: { ideal: 1280 },
            height: { ideal: 720 },
            frameRate: { ideal: 30, max: 30 },
            facingMode: "user",
          },
        });
      } catch (error: unknown) {
        state.value = "idle";
        showError(mediaErrorMessage(error));
        return;
      }
    }
    errorMessage.value = "";
    state.value = "searching";
    socket.send(JSON.stringify({ type: "find" }));
  }

  function skip(): void {
    if (!socket || socket.readyState !== WebSocket.OPEN) return;
    closePeer();
    state.value = "searching";
    socket.send(JSON.stringify({ type: "skip" }));
  }

  function stopCall(): void {
    closePeer();
    stopLocalMedia();
    if (socket?.readyState === WebSocket.OPEN) socket.send(JSON.stringify({ type: "stop" }));
    state.value = "idle";
  }

  function toggleMicrophone(): void {
    microphoneOn.value = !microphoneOn.value;
    localStream.value?.getAudioTracks().forEach((track) => {
      track.enabled = microphoneOn.value;
    });
  }

  function toggleCamera(): void {
    cameraOn.value = !cameraOn.value;
    localStream.value?.getVideoTracks().forEach((track) => {
      track.enabled = cameraOn.value;
    });
  }

  async function handleSignal(message: SignalMessage): Promise<void> {
    if (message.type === "matched" && message.peerId) {
      state.value = "connecting-peer";
      await connectPeer(message.peerId, message.initiator === true);
    } else if (message.type === "offer" && message.payload && peer) {
      await peer.setRemoteDescription(message.payload as RTCSessionDescriptionInit);
      const answer = await peer.createAnswer();
      await peer.setLocalDescription(answer);
      sendSignal("answer", peer.localDescription);
    } else if (message.type === "answer" && message.payload && peer) {
      await peer.setRemoteDescription(message.payload as RTCSessionDescriptionInit);
    } else if (message.type === "candidate" && message.payload && peer) {
      await peer.addIceCandidate(message.payload as RTCIceCandidateInit);
    } else if (message.type === "ended") {
      closePeer();
      stopLocalMedia();
      state.value = "ended";
    }
  }

  async function connectPeer(peerId: string, initiator: boolean): Promise<void> {
    closePeer();
    const connection = new RTCPeerConnection({ iceServers: ICE_SERVERS });
    peer = connection;
    remoteStream.value = new MediaStream();
    localStream.value?.getTracks().forEach((track) => connection.addTrack(track, localStream.value!));
    connection.ontrack = (event) => {
      const stream = remoteStream.value;
      if (stream && !stream.getTracks().some((track) => track.id === event.track.id)) stream.addTrack(event.track);
    };
    connection.onicecandidate = (event) => {
      if (event.candidate) sendSignal("candidate", event.candidate.toJSON());
    };
    connection.onconnectionstatechange = () => {
      if (peer !== connection) return;
      if (connection.connectionState === "connected") {
        state.value = "connected";
      } else if (connection.connectionState === "failed") {
        stopCall();
        showError("The video connection failed. Your camera is off; start again to find someone new.");
      }
    };

    if (initiator) {
      const offer = await connection.createOffer();
      await connection.setLocalDescription(offer);
      sendSignal("offer", connection.localDescription);
    }
    if (!peerId) throw new Error("The stranger’s video session is unavailable.");
  }

  function sendSignal(type: string, payload: RTCSessionDescriptionInit | RTCIceCandidateInit | null): void {
    if (!payload || !socket || socket.readyState !== WebSocket.OPEN) return;
    socket.send(JSON.stringify({ type, payload }));
  }

  function closePeer(): void {
    if (peer) {
      peer.ontrack = null;
      peer.onicecandidate = null;
      peer.onconnectionstatechange = null;
      peer.close();
      peer = null;
    }
    remoteStream.value?.getTracks().forEach((track) => track.stop());
    remoteStream.value = null;
  }

  function stopLocalMedia(): void {
    localStream.value?.getTracks().forEach((track) => track.stop());
    localStream.value = null;
    cameraOn.value = true;
    microphoneOn.value = true;
  }

  function showError(message: string): void {
    errorMessage.value = message;
  }

  function errorMessageFrom(error: unknown, fallback: string): string {
    return error instanceof Error ? error.message : fallback;
  }

  function mediaErrorMessage(error: unknown): string {
    if (error instanceof DOMException) {
      if (error.name === "NotAllowedError" || error.name === "PermissionDeniedError") {
        return "Camera and microphone access was blocked. Allow access in your browser settings, then try again.";
      }
      if (error.name === "NotFoundError" || error.name === "DevicesNotFoundError") {
        return "No camera or microphone was found. Connect a device and try again.";
      }
      if (error.name === "NotReadableError" || error.name === "TrackStartError") {
        return "Your camera or microphone is being used by another app.";
      }
    }
    return errorMessageFrom(error, "Could not start your camera and microphone.");
  }

  return {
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
    showError,
  };
}
