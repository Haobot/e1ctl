# 12 — Push-to-talk chat on the pen (brainstorm)

Design brainstorm for a push-to-talk (PTT) voice-chat app running **on the E1**,
using a Qianwen realtime API. It draws on the pen-side interface notes
([05](05-run-own-apps-on-the-pen.md), [10](10-pen-side-app-apis.md)), the
platform notes ([04](04-qianwen-speech-long-audio.md),
[11](11-qianwen-platform-apis-models.md)) and the Qianwen realtime docs. It is
a brainstorm, not a commitment or an implementation plan.

**Verification levels**

- **Verified (docs)** — read in the quoted Qianwen documentation on
  **2026-12-01**, or in notes 05/10 from the attached pen.
- **External** — reported by a community project or another source; not
  reproduced here.
- **Unverified** — a claim that could not be corroborated; flagged inline.

Nothing here has been built or exercised on the pen yet. The audio pipeline,
button timing and network behaviour need live tests.

## 1. Goal and constraints

**Goal.** Hold a button, speak, release; the pen streams the audio to a
Qwen realtime model, plays the spoken reply and shows the transcript. Optional
extras: function calling, web search, hotwords, voice selection/cloning.

**Non-goals.** Always-on wake word, multi-user conferencing, on-device ASR,
writing into the stock recording library, replacing the stock recorder.

**Hard constraints from the pen**

- RK3308, Buildroot Linux, Qt 5.9.4 QML; root available; no on-device
  compiler. Cross-compile a static binary or run Python/NumPy from the Debian
  chroot (note 05 §2, §4).
- Microphone is the PDM array `hw:2,0`: 8 channels, 48 kHz, `S32_LE`. It has
  no ALSA mixer controls; gain/AGC must be in software. 44.1 kHz is defective
  (ch6/ch7 zero); use 48 kHz. Discard the first ~100–400 ms after opening the
  PCM. Speech is ch0; ch6/ch7 are the main stereo pair (note 10 §2).
- Buttons are evdev: `event3` `adc-keys` (MARK/AI `KEY_1`, STOP `KEY_2`, REC
  `KEY_3`, volume `KEY_4`/`KEY_5`), `event1` power. Qt maps them to
  `Qt.Key_1`…`Qt.Key_6`; the stock assistant uses MARK hold-to-record with a
  500 ms threshold (note 10 §4).
- Playback goes through `hw:0,0` (codec) or the stock `default` route
  (`softvol → dmix → hw:7,0,0` loopback → `eq_drc_process`). `hw:2,0` is
  exclusive; the stock recorder and a PTT app cannot both capture.
- Suspend is app-driven: the stock `SogouE1` writes `/sys/power/state`. A
  standalone app can stay awake, but must handle sleep/wake and the RTC
  wakealarm (note 10 §7).
- Network is Wi-Fi; the realtime endpoint needs DNS, TLS and outbound WSS/UDP.
  The pen joins a router as a station and adb-over-TCP works
  ([note 03](03-wifi-capabilities.md)), but direct internet access from a
  custom app has not been verified; test it before committing to a
  pen-to-cloud path.

## 2. Architecture options

| Option | Pen role | Key location | Latency | Complexity | Weak-network |
|---|---|---|---|---|---|
| **A. Direct WebSocket** | Capture → WSS → play | API key on pen | Lowest | Lowest | WSS only |
| **B. AOQ with host AppServer** | Capture → AOQ/QUIC → play | Key on host; pen gets temp token | Low | Medium (AOQ SDK + token server) | Best (QUIC, 3A) |
| **C. Host relay** | Capture → USB/Wi-Fi → e1ctl → Qianwen → pen | Key on host | Higher (extra hop) | Medium (relay protocol) | Depends on host |

- **A** is the fastest prototype: one WebSocket, JSON events, raw PCM. It puts
  the API key on the pen, which is acceptable only for a prototype or a
  provisioned local key.
- **B** is the production shape: AOQ carries audio on a media track and model
  events on a data track; the host (e1ctl or a small server) mints a temporary
  AOQ token with the API key and hands it to the pen. The pen never sees the
  key. AOQ also provides 3A (AEC/AGC/ANS) and Opus encoding.
- **C** keeps all cloud logic on the host and makes the pen a thin audio
  terminal. It is attractive if `e1ctl` already owns the key, settings and
  transcript storage, but it adds a relay hop and makes the pen dependent on
  the host.

**Suggested path.** Prototype A to validate capture, buttons and the realtime
event loop. Move to B for production if the AOQ SDK and token flow work on the
pen. Keep C as a fallback if direct pen-to-cloud networking is blocked.

**Protocol notes.** WebRTC is also supported for Qwen-Audio-Realtime and
Qwen-Omni-Realtime (SDP exchange over HTTPS), but it needs a WebRTC stack; AOQ
is the native Linux choice and WebSocket is the lightest prototype. AOQ travels
over QUIC/UDP to relay endpoints (the docs’ example port is 8443), while
WebSocket uses TCP 443. A router that blocks outbound UDP would rule out AOQ;
test both before committing.

## 3. Realtime API and model choice

The Qwen-Audio-Realtime and Qwen-Omni-Realtime models below support a manual
push-to-talk mode: set `session.turn_detection` to `null`, send audio, then
`input_audio_buffer.commit` followed by `response.create`. In AOQ the audio
travels on the Audio track; do **not** also send `input_audio_buffer.append`.

| Model | Input | Output | Protocols | Audio format | Context | PTT | Price (元/M tokens) |
|---|---|---|---|---|---|---|---|
| `qwen-audio-3.1-realtime-flash` | text, audio | text, audio | WSS, WebRTC, AOQ | in 16 kHz S16 mono; out 24 kHz S16 mono | 50 turns / 300 s audio | yes | in audio ¥6; out text+audio ¥12 |
| `qwen-audio-3.1-realtime-plus` | text, audio | text, audio | WSS, WebRTC, AOQ | same | same | yes | in audio ¥40; out text+audio ¥150 |
| `qwen-audio-3.0-realtime-plus/flash` | text, audio | text, audio | WSS, WebRTC, AOQ | same | same | yes | older generation |
| `qwen3.8-omni-flash-realtime` | text, image, audio, video | text, audio | WSS, WebRTC, AOQ | same | — | yes (tutorial) | in audio ¥6; out text+audio ¥12 |
| `qwen3.5-omni-*-realtime` | text, image, audio, video | text, audio | WSS, WebRTC, AOQ | same | — | yes | — |
| `qwen-audio-3.1-live` | text, audio | text, audio | WSS, WebRTC, AOQ | — | — | — | assistant/live mode |
| `qwen3.8-livetranslate-flash-realtime` | audio, image | text, audio | WSS, WebRTC, AOQ | — | — | — | translation, not chat |

Notes:

- **Qwen-Audio-Realtime** is the simplest fit: audio-only, 16 kHz in / 24 kHz
  out PCM, 256K token context, 50 audio turns or 300 s of audio history,
  `max_history_turns` 1–50 (default 20). It supports function calling, web
  search, hotwords, speaker enhancement and voice cloning. `turn_detection`
  and `input_audio_format` can only be changed in the IDLE state before the
  first audio; switching modes later requires a reconnect.
- Speaker enhancement (`voiceprint_audio_urls`) needs up to five publicly
  reachable 16 kHz PCM/WAV URLs. Hosting the user’s voiceprint publicly is a
  privacy/infrastructure hurdle for a pen-only design; prefer the default
  multi-speaker behaviour or a local enrolment path if one appears.
- **Qwen-Omni-Realtime** adds image/video input and MCP/tool discovery. The
  official PTT tutorial uses `qwen3.8-omni-flash-realtime`; useful if the pen
  later gains a camera or screen sharing, but heavier for a voice-only app.
- **Qwen-Audio-Live** is for voice-assistant scenarios with a background model
  doing tasks while the voice model talks; more complex than needed here.
- Rate limits: RPM 60 for WebSocket connection requests; TPM 100k (Audio
  Realtime Plus/Flash) or 2M (Omni Realtime). PTT is low-rate.
- Voice: system voices such as `longanqian_v3.1` (Audio Realtime) or `Tina`
  (Omni Realtime); cloned voices require a voice-enrolment step and a
  `voice_id`. Voice IDs vary by model and firmware — check the current voice
  list before pinning one.
- **Endpoints.** WebSocket: `wss://maas.qianwenaiapi.com/api-ws/v1/realtime?model=<model>`
  (region host `cn-beijing.maas.qianwenaiapi.com`). WebRTC exchanges SDP over
  HTTPS. AOQ mints a token with `POST /api/v1/webrtc/realtime?model=<model>`
  and then connects over QUIC/UDP to the returned relay endpoints. All three
  protocols support Token Plan, but the model must be in the plan’s supported
  list and the Token Plan key/endpoint must be used.

## 4. Pen-side audio pipeline

### 4.1 Capture to 16 kHz mono S16

The model needs **16 kHz, 16-bit, mono PCM**. The PDM array is 48 kHz, 8
channels, `S32_LE`.

1. **ALSA plug path (preferred to try first).** Open `plughw:2,0` and request
   `-f S16_LE -c 1 -r 16000`. ALSA plug should resample 48 kHz → 16 kHz,
   convert `S32_LE` → `S16_LE` and downmix to mono. Note 10 verified
   `plughw:2,0 -c 8 -r 16000` for community apps, but **not** 1-channel output;
   verify the downmix picks ch0 (speech) and not an average that dilutes it.
2. **Explicit channel extraction + software resample.** If plug downmixing is
   wrong, capture 8 channels and take ch0, then resample 48 kHz → 16 kHz in
   software (Speex/ffmpeg/sox or a small C/Go resampler). The Debian chroot can
   run Python with `sounddevice`/`pyaudio`; a static binary can use
   `libsamplerate` or a simple polyphase filter.
3. **Discard the transient.** Throw away the first ~100–400 ms after opening
   the PCM (PDM power-on). Start the API audio send after that.
4. **Gain.** No PDM mixer controls; apply software gain/AGC if needed. AOQ’s
   3A (`enable_3a`) can do AGC/ANS/AEC on the external PCM path.
5. **Chunk size.** Send ~100 ms chunks (3200 bytes at 16 kHz S16 mono) as the
   docs recommend; smaller chunks increase overhead, larger chunks add latency.

### 4.2 Playback of 24 kHz mono S16

The model returns **24 kHz, 16-bit, mono PCM**.

- Play on `plughw:0,0` (codec) or a direct `hw:0,0` route. The stock `default`
  playback goes to the loopback card `hw:7,0,0` and then `eq_drc_process`
  before the codec; a custom app can bypass that, but must not fight the stock
  UI for the device.
- Play `response.audio.delta` as it arrives; do not wait for `response.done`.
  Keep a small queue to smooth jitter, and clear it on barge-in.
- Echo: speaker output can leak into the mic array. PTT naturally avoids
  simultaneous capture and playback, but barge-in while the AI is speaking
  needs AEC. AOQ’s 3A is the easy path; with WebSocket, either mute the mic
  while the AI speaks (no barge-in) or use a headphone/echo suppression.

### 4.3 AOQ external audio path

The Linux AOQ SDK does **not** open the sound card itself. Use:

- `add_audio_external_stream` + `push_audio_external_stream_data` for capture;
- `on_playback_audio_frame` for output, then write to ALSA yourself;
- `enable_3a` on the external stream for AEC/AGC/ANS;
- `set_audio_encoder_config` / `set_audio_decoder_config` for Opus 16 kHz up /
  24 kHz down;
- `enable_send_media_stream(AUDIO, false)` before connect, then true on button
  press and false on release.
- Set `AoqAudioExternalStreamConfig` explicitly: `codec_type=AUDIO_PCM`,
  `channels=1`, `sample_rate=16000`, `enable_3a=True`; push `AoqAudioFrameData`
  whose `samples_per_sec`/`bytes_per_sample` match. The playback observer
  receives 24 kHz mono PCM.

The SDK ships for Linux `arm64` (v1.4.1+), with Python and C++ bindings. The
pen is `aarch64`, so the arm64 SDK should fit the Debian chroot or a static
binary. The SDK depends on `libonnxruntime.so.1.16.3`; check size and startup
cost on the pen.

### 4.4 Buttons

- Use evdev `event3` directly, or Qt’s evdev keyboard plugin with
  `QT_QPA_EVDEV_KEYBOARD_PARAMETERS=/dev/input/event3:/dev/input/event1`.
- MARK (`KEY_1` / `Qt.Key_1`) is the natural PTT key; the stock assistant
  already uses it for hold-to-record. STOP (`KEY_2`) can cancel; REC (`KEY_3`)
  can start/stop a turn or toggle PTT; volume keys adjust playback.
- Handle key release, debounce and a hold threshold. Short presses fire on
  release; the stock app uses 500 ms for hold-to-record. For PTT, a very short
  tap should still send whatever was captured (or be ignored if below a
  minimum).
- Power/suspend key is on `event1`; decide whether the PTT app or the stock UI
  owns suspend.

### 4.5 Resource, threading and buffering risks

- **CPU/RAM.** The RK3308 is modest. Software resampling, Opus encoding, the
  AOQ SDK and its `libonnxruntime.so.1.16.3` dependency can be heavy; measure
  CPU, memory and startup time before choosing AOQ over raw WebSocket. A static
  Go/C++ pipeline with `libsamplerate` and an Opus encoder may be lighter than
  the Python AOQ path.
- **Threading.** AOQ callbacks fire on native threads; the app must be
  thread-safe and must not block the audio callbacks. Keep capture, network and
  playback queues separate.
- **ALSA buffering.** Tune period/buffer sizes for low latency without
  underrun; handle XRUNTIME and use a small playback jitter buffer. Do not let
  the UI thread do PCM I/O.
- **Qt Multimedia.** A QML UI could use `AudioInput`/`AudioOutput`, but the
  realtime pipeline is easier to control with raw ALSA (or AOQ external
  streams). Use Qt for the screen/state, not for sample-accurate capture.
- **Headphone/speaker routing.** If a headphone is plugged in (`event2`), playback
  can go to the headphone, which reduces echo; the headphone jack has no mic
  input, so the PDM array remains the capture path.

## 5. Interaction state machine

```
IDLE ──press──> CAPTURING ──release──> COMMITTING ──response.create──> RESPONDING ──response.done──> IDLE
  ↑                    │                  │                                   │
  └──────cancel────────┴──────────────────┴───────────────press (barge-in)───┘
```

- **Connect.** Open WSS or AOQ, then `session.update` with `modalities:
  ["text","audio"]`, `voice`, `instructions`, `input_audio_format`/`output_audio_format`
  (WebSocket), `turn_detection: null`, `max_history_turns`, `speech_rate`
  (0.5–2.0), optional `input_audio_transcription.language` /
  `output_audio.language`, `tools`, hotwords and search flags. Wait for
  `session.updated`. Add `X-DashScope-WorkSpace` if the key belongs to a
  non-default workspace.
- **Press.** Open the mic, discard the transient, start sending audio (WSS
  `input_audio_buffer.append`, or AOQ Audio track on).
- **Release.** Stop sending. If the buffer is non-empty, send
  `input_audio_buffer.commit` then `response.create`. Do not commit an empty
  buffer.
- **Responding.** Play `response.audio.delta`; render
  `response.audio_transcript.delta` and the input transcript. On
  `response.done`, return to IDLE.
- **Barge-in.** Pressing while responding sends `response.cancel`, stops
  playback and starts a new turn. Needs AEC if the speaker is audible.
- **Errors.** Client errors (`invalid_request_error`) keep the connection;
  server errors (`server_error`) terminate it and require reconnect with
  exponential backoff. Re-mint an AOQ token if it expired.
- **Session lifetime.** Keep one connection while the app is foregrounded;
  close cleanly on exit after the last transcript event.

## 6. Security, API key and privacy

- **Never hardcode the key.** For prototype A, provision
  `/userdata/system/ptt-api-key` (mode 600) or an environment variable; rotate
  it; do not commit it.
- **Production shape:** e1ctl (or a small host service) holds the key and
  acts as the AOQ AppServer:
  `POST https://maas.qianwenaiapi.com/api/v1/webrtc/realtime?model=…` with
  `Authorization: Bearer $KEY` and `x-dashscope-rtc-transport: moq`. The
  response’s `sid`, `aoqTokenForClient`, relay endpoints and certificate
  fingerprint go to the pen; the key stays on the host. The token is temporary
  (`tokenExpiresInSecs` 1–1800 if prefetched).
- **WebSocket direct** sends the key in the `Authorization` header; acceptable
  only for a prototype or a dedicated pen-side key with a narrow workspace.
- **Privacy.** Audio leaves the pen. Show a clear indicator while capturing,
  and make cloud chat opt-in. Do not store raw audio unless the user asks;
  store transcripts locally only if desired. The docs mention
  `x-dashscope-dataInspection`; set it according to the model/account policy.
- **Workspace.** Use a dedicated business workspace and model authorization so
  a leaked pen key cannot reach unrelated models.

## 7. Stock UI and e1ctl integration

- **Menu patch.** The version-pinned QML patch plus a loopback POST
  (`127.0.0.1:8767/<funcId>` with `X-E1-App: 1`) can add a PTT entry to the
  stock home menu; install a router at `/oem/SogouLunch.sh`
  ([note 10 §5](10-pen-side-app-apis.md)). `examples/e1-hello` is the minimal
  tested pattern.
- **Standalone.** A `qmlscene` app or a static binary can run without the
  stock menu, but then power/suspend and the home key behaviour must be
  reimplemented.
- **e1ctl support (future).** `e1ctl` could expose: settings/profile, AOQ
  token minting, Wi-Fi ensure, transcript sync, and a start/stop control. The
  current host API is sync-only and has no such endpoints
  ([note 11](11-qianwen-platform-apis-models.md), note 01 §10). This is a
  design question, not an existing capability.

## 8. Failure modes and mitigations

| Failure | Mitigation |
|---|---|
| Wi-Fi drop / high latency | Reconnect with exponential backoff; show state; AOQ/QUIC for weak networks |
| AOQ token expiry | Re-mint from AppServer; do not reuse an old token |
| ALSA device busy | Stop the stock recorder first; run as the foreground app; fallback to `plughw` |
| PDM transient / noise | Discard first 100–400 ms; use AOQ 3A or software gate |
| 44.1 kHz defect | Always capture at 48 kHz, then resample to 16 kHz |
| Button bounce / accidental tap | Debounce; minimum hold; ignore empty buffers |
| Echo / speaker leak | AOQ AEC; or mute mic during AI playback; or headset |
| Empty audio commit | Check energy/duration before commit; do not call `response.create` |
| `server_error` | Close and reconnect; reinject history with `conversation.item.create` if needed |
| Rate limit (RPM/TPM) | PTT is low-rate; back off; avoid reconnect storms |
| Context overflow (50 turns / 300 s) | Lower `max_history_turns`; start a fresh session for long chats |
| Suspend during call | Stay awake while foregrounded; on wake, reconnect and re-initialise |
| API key leaked | Rotate; use a dedicated workspace; prefer host AppServer |
| Stock UI fights for audio | Run as a replacement or coordinate with the stock app; do not run both |
| CPU/memory pressure | Measure resample/Opus/AOQ cost; fall back to a lighter pipeline or WebSocket |
| UDP/QUIC blocked | Fall back to WebSocket/WebRTC over TCP 443 |
| Voice ID invalid for model | Read the current voice list; pin a valid voice or omit `voice` |
| Voiceprint URL unreachable | Skip speaker enhancement; do not block the call |
| ALSA underrun/overrun | Tune period/buffer; add a playback jitter queue; retry |

## 9. Cost and bandwidth estimate

Audio token conversion for the Qwen-Audio-Realtime family: **1 s = 12.5
tokens** input and 12.5 tokens output. Output text is not billed separately
when audio is produced.

- **Flash** (¥6/M in, ¥12/M out): 1 min user + 1 min AI ≈ 750 + 750 tokens =
  ¥0.0045 + ¥0.009 = **¥0.0135 per exchanged minute**. A 10-minute chat ≈
  ¥0.135.
- **Plus** (¥40/M in, ¥150/M out): 1 min user + 1 min AI ≈ 750 + 750 tokens =
  ¥0.03 + ¥0.1125 = **¥0.1425 per exchanged minute**; 10 min ≈ ¥1.43.
- **Omni Realtime Flash** audio rates match Audio Flash; text/image/video input
  is billed separately.
- Web search and tool calls cost extra; see the
  [pricing page](https://platform.qianwenai.com/docs/developer-guides/getting-started/pricing).

Raw PCM bandwidth: 16 kHz S16 mono = 32 KB/s up (1.92 MB/min); 24 kHz S16 mono
= 48 KB/s down (2.88 MB/min). Opus reduces this. Expect a few MB per minute of
conversation.

Latency target: first audio packet in under ~1–2 s on a good Wi-Fi link; AOQ
should be more stable on lossy networks. The model’s first-packet latency is
not bounded in the docs.

## 10. Open questions

- Model: Audio Realtime Flash vs Plus; Omni Realtime only if video is a later
  requirement.
- Transport: WebSocket for prototype vs AOQ for production.
- Key: pen-local prototype key vs host AppServer token.
- Button: MARK hold vs REC toggle; single-function vs multi-function.
- UI: QML screen with transcripts vs headless audio-only; language of the
  transcript.
- Function calling: which tools, and where they execute (pen vs host).
- Voice: system voice vs cloned voice; privacy of voice enrolment.
- Transcript storage: local only, synced to host, or none.
- Suspend behaviour: stay awake, sleep on idle, wake on key.
- Stock menu integration vs standalone replacement.
- e1ctl surface: token endpoint, settings, transcript sync, start/stop.
- Multi-language and dialect support; hotwords for names/jargon.
- Whether to record the conversation for later playback (stock recorder
  integration is explicitly out of scope).
- Protocol: WebSocket vs AOQ vs WebRTC, and whether the Wi-Fi/router allows
  outbound UDP/QUIC.
- Resource budget: AOQ + `libonnxruntime` vs a lighter WebSocket/Opus pipeline
  on the RK3308.
- Voiceprint hosting: public URL vs a future local enrolment path.
- Headphone/speaker routing and the echo strategy for barge-in.
- Token Plan vs pay-as-you-go for realtime usage.

## 11. Possible phases

0. **Validate audio and buttons on the pen.** Confirm `plughw:2,0` can deliver
   16 kHz mono S16 from ch0; confirm 24 kHz mono S16 playback on `plughw:0,0`;
   log raw keys from `event3`. Measure CPU/RAM for capture/resample and test
   outbound UDP/QUIC as well as WSS.
1. **Prototype A (WebSocket).** Python in the Debian chroot: `websockets` +
   ALSA capture/playback + evdev + a CLI state machine. Use a throwaway key.
   Measure latency, cost, reconnect and button feel.
2. **Prototype B (AOQ).** Port the Linux arm64 AOQ SDK; feed external PCM;
   enable 3A; build a tiny e1ctl token endpoint. Compare latency and robustness.
3. **Productise.** QML UI, menu integration, reconnect/backoff, suspend/wake,
   transcript display, voice/settings, privacy indicator.
4. **Host integration.** Optional e1ctl sync of transcripts/settings and
   token minting; keep the stock recorder untouched.

### 11.1 MVP sketch

A deliberately small first milestone, before any UI:

1. **Capture test.** `arecord -D plughw:2,0 -f S16_LE -c 1 -r 16000 -d 5
   /tmp/ptt.wav`; play it back and confirm speech is intelligible and not an
   all-channel average.
2. **Playback test.** `aplay -D plughw:0,0 -f S16_LE -c 1 -r 24000
   /tmp/reply.wav`; confirm the codec route and volume.
3. **Key test.** `evtest /dev/input/event3` (or read the evdev bytes) and
   confirm KEY_1/K_2/K_3 press/release timing.
4. **Realtime loop.** Adapt the docs’ WebSocket quickstart with
   `qwen-audio-3.1-realtime-flash`, `turn_detection: null`, and a throwaway key.
   First make server_vad work, then switch to PTT.
5. **PTT glue.** On KEY_1 down, start capture and append; on KEY_1 up, stop,
   `input_audio_buffer.commit`, `response.create`; play deltas; cancel on a new
   press. Log latency and errors.
6. **Compare.** Repeat with AOQ if UDP/QUIC works and the SDK’s CPU/RAM cost is
   acceptable.

The MVP should not touch the stock recorder, the stock menu or the API key
store beyond a throwaway prototype key.

## 12. Deep-review notes (2026-12-01)

A review pass against the Qianwen docs and notes 03/05/10/11 changed the note
as follows:

- **Corrected the Plus cost.** The earlier ¥0.075 per exchanged minute was
  wrong; at ¥40/M input and ¥150/M output it is ¥0.1425 (750 + 750 tokens).
- **Added protocol endpoints and network reality.** WebSocket URL and region
  host; WebRTC as a supported but heavier option; AOQ’s QUIC/UDP relay
  requirement and the TCP fallback.
- **Clarified context.** 256K token context plus the 50-turn / 300 s audio
  history limit; `turn_detection` and `input_audio_format` are IDLE-only.
- **Added voice caveats.** Voice IDs vary by model/firmware; speaker
  enhancement needs public voiceprint URLs, which is a privacy/infra hurdle.
- **Added resource and threading risks.** RK3308 CPU/RAM, `libonnxruntime`
  footprint, native-thread callbacks, ALSA buffering and the Qt Multimedia
  alternative.
- **Added session details.** `speech_rate`, input/output language,
  `X-DashScope-WorkSpace`, AOQ external-stream fields.
- **Extended failure modes and open questions** with UDP blocking, voice ID
  mismatch, voiceprint reachability, headphone routing and Token Plan.

### 12.1 Improvement brainstorm

- **Pre-roll buffer.** Keep 200–300 ms of captured audio before the press and
  send it with the turn; avoids clipping the first syllable. Requires keeping
  the mic open, which conflicts with PTT privacy, so make it opt-in.
- **Hybrid PTT/VAD.** Offer press-to-start / release-to-stop and
  press-to-start / VAD-to-stop modes. A local VAD (WebRTC VAD, Silero) or the
  server’s `smart_turn_v2` could enable a hands-free mode later.
- **Microphone selection / beamforming.** The PDM array has ch0–ch5
  omnidirectional and ch6/ch7 directional; test ch0 against a beamformed mix in
  noise. AOQ’s 3A may already provide beamforming/AEC.
- **Host-side function calling.** Execute tools on `e1ctl` (network, home
  automation, calendar) and return results to the pen; keeps secrets off the
  pen.
- **Cost guardrails.** Set a per-session budget, warn at thresholds,
  auto-downgrade Plus → Flash, and show a running cost in the UI.
- **Resumption.** On reconnect, reinject the last N turns with
  `conversation.item.create`; otherwise context is lost with the connection.
- **Local metrics.** Log first-packet latency, RTT, packet loss, underruns,
  cost and battery; use them to tune buffers and choose the protocol.
- **UI/accessibility.** Transcript on screen, a large state indicator,
  volume-key scrolling and optional haptics; keep the UI simple for the
  software-rendered Qt.
- **Power/thermal.** Stay awake only while foregrounded, dim the screen during
  a call, and monitor CPU/temperature throttling.
- **Privacy controls.** A hardware/software mute, a visible recording
  indicator and an option to delete local transcripts.
- **Audio routing.** Try the stock `eq_drc_process` path for better speaker
  sound vs direct `hw:0,0` for lower latency; measure both.
- **Instruction caching.** If the system instructions are long, check whether
  the realtime session supports prompt caching; otherwise keep them short.

## 13. Sources (read 2026-12-01)

This repository:

- [05-run-own-apps-on-the-pen.md](05-run-own-apps-on-the-pen.md) — runtime,
  cross-compile, Debian chroot, static binaries.
- [10-pen-side-app-apis.md](10-pen-side-app-apis.md) — ALSA devices, capture
  patterns, evdev key map, stock-menu patch, suspend.
- [11-qianwen-platform-apis-models.md](11-qianwen-platform-apis-models.md) —
  platform access, protocols, model catalog.
- [04-qianwen-speech-long-audio.md](04-qianwen-speech-long-audio.md) — speech
  pricing, audio-token conversion, long-audio caveats.
- [03-wifi-capabilities.md](03-wifi-capabilities.md) — Wi-Fi path.

Qianwen docs:

- [Realtime API overview](https://platform.qianwenai.com/docs/api-reference/realtime-api/overview)
- [SDK download](https://platform.qianwenai.com/docs/api-reference/realtime-api/sdk-download)
- [Linux Python SDK](https://platform.qianwenai.com/docs/api-reference/realtime-api/linux-python-sdk)
- [Qwen-Audio-Realtime guide](https://platform.qianwenai.com/docs/developer-guides/speech/qwen-audio-realtime)
- [Qwen-Audio-Realtime WebSocket access](https://platform.qianwenai.com/docs/api-reference/qwen-audio-realtime/websocket-access)
- [Qwen-Audio-Realtime AOQ access](https://platform.qianwenai.com/docs/api-reference/qwen-audio-realtime/aoq-access)
- [AOQ push-to-talk tutorial](https://platform.qianwenai.com/docs/developer-guides/tutorials/realtime/aoq-omni-ptt)
- [Qwen-Audio-Realtime SDK / client events](https://platform.qianwenai.com/docs/api-reference/qwen-audio-realtime/client-events)
- [Pricing](https://platform.qianwenai.com/docs/developer-guides/getting-started/pricing)
- Model pages:
  [qwen-audio-3.1-realtime-plus](https://www.qianwenai.com/models/qwen-audio-3.1-realtime-plus),
  [qwen-audio-3.1-realtime-flash](https://www.qianwenai.com/models/qwen-audio-3.1-realtime-flash),
  [qwen3.8-omni-flash-realtime](https://www.qianwenai.com/models/qwen3.8-omni-flash-realtime)
