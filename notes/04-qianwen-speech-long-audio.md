# 04 — Qianwen speech APIs and hour-long recordings

Research toward a possible cloud speech path in `e1ctl`: Qwen/千问 TTS and STT
via the 千问AI平台, with the E1’s long recordings (hours) as the target input.
This is research and brainstorming, not a design or a decision. For the
platform’s full API surface and model catalog, see
[11-qianwen-platform-apis-models.md](11-qianwen-platform-apis-models.md).

“Verified” below means read in the quoted documentation or repository source.
Nothing here was exercised against a live API key or an E1 recording; the
numbers are the platform’s documented limits, which change.

## 1. What `qianwenai.com` actually is

| Fact | Source |
|---|---|
| `qianwenai.com` is Alibaba’s official Qwen MaaS marketing site and model marketplace, not an API endpoint | [qianwenai.com](https://www.qianwenai.com/), [llms.txt](https://www.qianwenai.com/llms.txt) |
| API keys, docs, pricing and the workbench live on `platform.qianwenai.com` | [platform docs index](https://platform.qianwenai.com/docs/llms.txt) |
| The platform is OpenAI-compatible for text, and DashScope-native for most speech APIs | [docs](https://platform.qianwenai.com/docs), [speech model guide](https://platform.qianwenai.com/docs/developer-guides/speech/speech-to-text-models) |
| A Token Plan (`sk-sp-` keys) exposes a subset of speech models through its own endpoints | [Token Plan ASR](https://platform.qianwenai.com/docs/token-plan/best-practices/speech-recognition), [Token Plan TTS](https://platform.qianwenai.com/docs/token-plan/best-practices/speech-synthesis) |

Observed base URLs (examples in the docs; region-specific `cn-beijing` hosts
also appear):

| Purpose | URL |
|---|---|
| OpenAI-compatible chat | `https://maas.qianwenaiapi.com/compatible-mode/v1` |
| DashScope HTTP (speech, multimodal) | `https://maas.qianwenaiapi.com/api/v1` |
| DashScope WebSocket | `wss://cn-beijing.maas.qianwenaiapi.com/api-ws/v1/inference` |
| File upload policy | `https://maas.qianwenaiapi.com/api/v1/uploads?action=getPolicy&model=…` |
| Token Plan speech | `https://token-plan.maas.qianwenaiapi.com/api/v1/services/…` |

Auth is `Authorization: Bearer <key>`. The examples still use the
`DASHSCOPE_API_KEY` environment variable name; the key itself comes from the
千问AI平台 console.

## 2. STT: models and documented limits

The current recommendation is the Qwen-Audio 3.1 series; Qwen3-ASR and
Paraformer/Fun-ASR are also available
([model selection guide](https://platform.qianwenai.com/docs/developer-guides/speech/speech-to-text-models)).

| Model | Input | Max duration / size | Call style | Notes |
|---|---|---|---|---|
| `qwen-audio-3.1-asr-flash` | URL or Base64 Data URI, one file | ≤5 min, ≤2 GB | Sync; optional SSE | Diarization, hotwords, context, dialect output, text polishing |
| `qwen-audio-3.1-asr-flash-filetrans` | Public HTTP(S) URL only, one file | ≤12 h, ≤2 GB | Async submit → poll → download JSON | Sentence/word timestamps, `speaker_id`; diarization recommended ≤2 h; token billing |
| `qwen-audio-3.0-asr-flash-filetrans` | Public URL only | ≤12 h, ≤2 GB | Async | Duration billing; only recognised speech is billed |
| `qwen3-asr-flash` | URL or Base64, one file | ≤5 min, ≤10 MB | Sync multimodal chat; can stream | PCM must be 16 kHz; other formats resampled server-side |
| `qwen3-asr-flash-filetrans` | Public URL only | ≤12 h, ≤2 GB | Async | ¥0.00022 per audio-second; 100 RPM; `enable_words` |
| `fun-asr`, `paraformer-v2` | Public URL only | ≤12 h, ≤2 GB | Async | Older/cheaper options; `paraformer-8k-v2` is 8 kHz only |
| `qwen-audio-3.1-asr-flash-streaming`, `qwen3-asr-flash-realtime`, `paraformer-realtime-v2` | Continuous audio stream | Real-time | WebSocket | For live capture, not for a finished file |

The file-transcription API is explicitly asynchronous and returns a
`transcription_url` that is valid for 24 h
([filetrans HTTP API](https://platform.qianwenai.com/docs/api-reference/speech-recognition/qwen-audio-asr-filetrans/http-api)).
Polling is rate-limited to 20 QPS per account by default; the docs suggest
2–5 s per task and prefer callbacks for high-concurrency batches
([ASR best practices](https://platform.qianwenai.com/docs/developer-guides/speech/best-practices)).

For “understanding” rather than transcription, the Omni models can take audio
directly, but the documented file limits are shorter and the audio token price
is high: Qwen3.5-Omni is documented at 3 h audio / 1 h video with audio input at
¥18/M tokens; Qwen3.8-Omni-Flash is documented at 2–3 h audio in different
places ([multimodal speech](https://platform.qianwenai.com/docs/developer-guides/speech/multimodal-speech),
[Qwen3.5-Omni model page](https://www.qianwenai.com/models/qwen3.5-omni-flash)).
The Qwen3.5-Omni marketing page says “over 10 hours” of audio understanding,
which does not match the API limits in the developer guide; treat >3 h as
unverified until tested.

## 3. TTS: models and documented limits

| Model | Voices / languages | Input limit | Output | Price (docs) |
|---|---|---|---|---|
| `qwen3-tts-flash` | 17 system voices; Chinese dialects + 10 languages | 512 tokens per request | Non-realtime, streaming audio | ¥0.8 / 10k chars; 180 RPM |
| `qwen3-tts-flash-realtime` | Same 17 voices | Streaming text | Real-time streaming | Qwen3-TTS series |
| `qwen-audio-3.1-tts-flash` | System, cloned and designed voices; many languages/dialects | 20,000 chars per `continue-task`, 200,000 chars cumulative per realtime task | Non-realtime and WebSocket streaming | Token billing (input ¥1.5/M, output ¥12/M) |
| `qwen-audio-3.1-tts-plus` | Same, higher quality | Same realtime limits | Non-realtime and streaming | Token billing |
| `cosyvoice-v3.5-plus/flash` | Cloning + design, many languages | Streaming | Streaming | Model page |
| `MiniMax/speech-2.8-*` | Cloning, HD/turbo | Streaming | Streaming | Model pages |
| `qwen-audio-3.1-tts-next` | Audiogen: multi-speaker, podcast, SFX | Timestamps + reference audio | Full audio scenes | Model page |

Sources: [TTS model guide](https://platform.qianwenai.com/docs/developer-guides/speech/tts-models),
[Qwen3-TTS API](https://platform.qianwenai.com/docs/api-reference/speech-synthesis/qwen-tts),
[Qwen-Audio-TTS client events](https://platform.qianwenai.com/docs/api-reference/speech-synthesis/qwen-audio-tts/client-events),
[realtime streaming](https://platform.qianwenai.com/docs/developer-guides/speech/realtime-streaming).

The practical split: Qwen3-TTS is cheap and good for system-voice narration
but each non-realtime request is capped at 512 tokens; Qwen-Audio-TTS is the
better long-form option because its realtime interface accepts paragraph-sized
`continue-task` messages up to 200k characters per session.

## 4. Brainstorm: hour-long recordings

### 4.1 Shape of a pipeline

```
E1 file (wav/mp3, local)
  → choose STT path
  → make it reachable (temp oss:// upload or user OSS)
  → submit async filetrans task(s)
  → poll / receive callback
  → download transcript JSON (24 h URL)
  → normalise, merge chunks, persist
  → optional: summary, translation, TTS playback
```

`e1ctl` already has the right skeleton: a SQLite store with `recordings` and
`jobs`, a background `sync.Worker`, and an HTTP API that returns job state
(`internal/store`, `internal/sync`, `internal/server/server.go`). A transcribe
job is the same shape as a sync job.

### 4.2 Model choice for hours

- Default for a finished recording: `qwen-audio-3.1-asr-flash-filetrans`
  (12 h, 2 GB, timestamps, diarization). Qwen3-ASR-Flash-Filetrans is the
  cheaper alternative if its language/dialect coverage is enough.
- Longer than 12 h: split first with `ffmpeg` into ≤12 h segments.
- Diarization on: split into ≤2 h segments, because the docs recommend ≤2 h
  for speaker separation and warn of failures/timeouts above that.
- Live recording: use a realtime streaming ASR over WebSocket; do not try to
  replay a multi-hour file through it unless the recording is already done and
  the goal is progressive display.
- Direct Omni understanding: only when the task needs acoustic/paralinguistic
  information (emotion, overlap, non-speech sounds) or a spoken answer over
  audio. For “transcribe this meeting”, ASR then a text LLM is cheaper and
  longer-context.

### 4.3 The public-URL problem

Filetrans does not accept local files or Base64; it needs a public HTTP(S) URL.
`e1ctl` is local-first, so there are three options:

1. **Temporary upload API** — `GET /api/v1/uploads?action=getPolicy&model=…`
   then multipart POST to OSS, yielding an `oss://` URL valid for 48 h. The
   call must set `X-DashScope-OssResourceResolve: enable`, the upload model
   must match the transcription model, and the API key must belong to the same
   account ([upload docs](https://platform.qianwenai.com/docs/api-reference/more/upload-file-get-temporary-url)).
   The docs explicitly say this is not for production or high concurrency
   (100 QPS, non-scalable).
2. **User-supplied OSS** — an existing bucket with a readable URL, or a
   presigned URL. Best for production; needs credentials and lifecycle rules.
3. **Self-hosted public URL** — not a good fit for a laptop/desktop tool and
   raises privacy questions.

For a prototype, option 1 is the only zero-infrastructure path, but it means
the recording leaves the machine and sits in Alibaba temporary storage for up
to 48 h. That must be an explicit opt-in, not a default side effect of
`e1ctl sync`.

### 4.4 Chunking and merging

- Split on silence/VAD boundaries where possible; fixed-time splits can cut a
  word in half and lose the first/last token at the seam.
- Re-encode to 16 kHz mono (mp3/opus) before upload to reduce size and upload
  time; filetrans accepts many containers and any sample rate, but smaller is
  faster and cheaper to move.
- Use overlap (e.g. 10–30 s) between chunks, then dedupe by timestamp/text
  when merging. Keep chunk offsets so sentence/word timestamps stay absolute.
- If diarizing per 2 h chunk, map local `speaker_id` values to global speakers
  afterwards (voice embeddings, or let the user relabel). Do not assume
  speaker 0 in chunk A is the same person as speaker 0 in chunk B.
- Word-level JSON for 8 h can be large; store the raw JSON compressed in the
  state directory and keep searchable plain text in the DB or a sidecar file.

### 4.5 Job lifecycle

- Persist `task_id`, model, submitted_at, chunk index and status in the store;
  the existing `jobs` table is close but transcript jobs need a recording FK.
- Poll every 2–5 s and respect the account-wide 20 QPS query limit; use
  callbacks if batching many recordings.
- Download `transcription_url` immediately on success (24 h expiry) and delete
  the temporary upload after the transcript is stored.
- If the task fails or the 48 h upload expires, re-upload and retry; make the
  retry boundary the chunk, not the whole recording.
- Surface progress through the existing SSE hub (`sync` events are already
  broadcast) so a UI can show “uploading / transcribing / merging”.

### 4.6 Cost and latency

- `qwen3-asr-flash-filetrans`: ¥0.00022 per audio-second → 1 h ≈ ¥0.79,
  8 h ≈ ¥6.34. Cheap enough to be a default if quality is acceptable.
- `qwen-audio-3.1-asr-flash-filetrans`: token billing (¥0.8/M input,
  ¥2.7/M output); cost depends on audio tokenisation, so estimate from a
  short sample before committing to a long recording.
- The docs describe filetrans processing as hundreds of times real-time, but
  queue time depends on load and is not bounded. A 1 h file may still take
  minutes; the UI must be async.
- TTS: Qwen3-TTS is ¥0.8 per 10k characters, so narrating a long transcript is
  cheap; Qwen-Audio-TTS is token-based and should be estimated the same way.

### 4.7 Quality knobs worth wiring

- `language_hints` (up to 4) for known language; `keep_dialect` to preserve
  dialect expressions rather than normalising to Mandarin.
- Instant hotwords (`vocabulary` map, weights 1–5, super-hotwords 50) for
  names, brands and jargon; precompiled `vocabulary_id` for stable lists.
- Context enhancement: up to 5 user/assistant message pairs, ≤400 chars per
  turn, to bias domain terms.
- `enable_itn` for number/date normalisation; punctuation and word timestamps
  are already in the result.
- `diarization_enabled` + `speaker_count` (2–100, or auto) for meetings.
- `special_word_filter` for redaction/removal.
- For E1 recordings, Chinese (likely Mandarin) should be the default hint;
  the pen’s own titles/types are already structured metadata.

### 4.8 TTS for long transcripts

- Best fit: `qwen-audio-3.1-tts-flash` over the realtime WebSocket, sending
  paragraph-sized `continue-task` chunks. The 200k-character cumulative limit
  is far above a typical transcript and keeps prosody continuous across
  chunks.
- `qwen3-tts-flash` non-realtime: split at sentence/paragraph boundaries into
  ≤512-token requests, synthesise concurrently, concatenate with `ffmpeg`.
  Watch for voice/prosody drift between independent requests; a fixed voice and
  explicit SSML pauses at chapter boundaries help.
- Multi-speaker transcripts: either synthesise per speaker with different
  voices and mux, or use `qwen-audio-3.1-tts-next` for generated multi-speaker
  audio scenes. The former is more predictable.
- Use SSML for numbers, dates, pauses and pronunciation; Qwen-Audio-TTS
  supports SSML and LaTeX input.

### 4.9 Possible `e1ctl` surface (not a commitment)

- Config: a `speech:` section with provider, region/base URL, model, voice,
  and an API-key environment variable; never write the key into the repo or
  the SQLite DB in plaintext.
- API: `POST /v1/recordings/{id}/transcribe` (returns a job),
  `GET /v1/recordings/{id}/transcript`, maybe `POST /v1/recordings/{id}/speak`.
  The existing `GET /v1/jobs` and `POST /v1/sync` patterns are the template.
- Storage: raw transcript JSON + plain text under the state directory
  (`~/.local/share/e1ctl/transcripts/…`), with metadata in the DB.
- The service unit already runs as the user with loopback-only API access;
  cloud upload must be opt-in and the privacy warning visible in the UI.

### 4.10 Open questions / risks

- The temp upload path is documented as non-production; a real deployment
  needs OSS or another stable URL source.
- Audio leaves the device. Retention, region, account isolation and deletion
  lifecycle need a policy before this is enabled by default.
- Diarization above 2 h is explicitly discouraged; a long-meeting feature
  needs chunk-wise diarization plus speaker mapping, or no diarization.
- The 12 h filetrans cap means truly all-day recordings need splitting.
- Qwen3.5-Omni’s “10+ hours” marketing claim conflicts with the 3 h API limit;
  verify before relying on it.
- Prices, model IDs and rate limits change; pin a model snapshot if the
  feature becomes real.
- It is unverified whether every speech endpoint accepts every key type
  (console key vs Token Plan `sk-sp-`) in every region; test with one short
  file first.

## 5. Sources (read 2026-11-29)

- [千问AI平台 docs index](https://platform.qianwenai.com/docs/llms.txt)
- [Qwen/千问 model marketplace](https://www.qianwenai.com/models) and [llms.txt](https://www.qianwenai.com/llms.txt)
- [Speech-to-text model selection](https://platform.qianwenai.com/docs/developer-guides/speech/speech-to-text-models)
- [Non-realtime ASR guide and limits](https://platform.qianwenai.com/docs/developer-guides/speech/asr)
- [Realtime ASR guide](https://platform.qianwenai.com/docs/developer-guides/speech/asr-realtime)
- [ASR best practices](https://platform.qianwenai.com/docs/developer-guides/speech/best-practices)
- [Qwen-Audio-ASR-Filetrans HTTP API](https://platform.qianwenai.com/docs/api-reference/speech-recognition/qwen-audio-asr-filetrans/http-api)
- [TTS model selection](https://platform.qianwenai.com/docs/developer-guides/speech/tts-models)
- [Non-realtime TTS guide](https://platform.qianwenai.com/docs/developer-guides/speech/tts)
- [Realtime TTS guide](https://platform.qianwenai.com/docs/developer-guides/speech/realtime-streaming)
- [Qwen3-TTS API reference](https://platform.qianwenai.com/docs/api-reference/speech-synthesis/qwen-tts)
- [Qwen-Audio-TTS client events (text limits)](https://platform.qianwenai.com/docs/api-reference/speech-synthesis/qwen-audio-tts/client-events)
- [Multimodal speech / Omni limits](https://platform.qianwenai.com/docs/developer-guides/speech/multimodal-speech)
- [Temporary file upload](https://platform.qianwenai.com/docs/api-reference/more/upload-file-get-temporary-url)
- Model pages: [qwen3-asr-flash-filetrans](https://www.qianwenai.com/models/qwen3-asr-flash-filetrans), [qwen-audio-3.1-asr-flash-filetrans](https://www.qianwenai.com/models/qwen-audio-3.1-asr-flash-filetrans), [qwen3-tts-flash](https://www.qianwenai.com/models/qwen3-tts-flash), [qwen3.5-omni-flash](https://www.qianwenai.com/models/qwen3.5-omni-flash)
- [Token Plan speech recipes](https://platform.qianwenai.com/docs/token-plan/best-practices/speech-recognition)
