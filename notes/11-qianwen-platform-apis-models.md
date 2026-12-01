# 11 — Qianwen platform: APIs and models

Reference summary of the 千问AI平台 (`qianwenai.com`) developer platform: how to
call it, which protocols and endpoints exist, and the model catalog. It is a
reference, not a design. Speech-specific APIs and the hour-long-recording
brainstorm are in [04-qianwen-speech-long-audio.md](04-qianwen-speech-long-audio.md);
this note covers the rest of the platform. For a pen-side design that uses the
realtime APIs, see [12-pen-ptt-chat-design.md](12-pen-ptt-chat-design.md).

**Verification levels**

- **Verified (docs)** — read in the quoted `qianwenai.com` /
  `platform.qianwenai.com` documentation on **2026-12-01**.
- **External** — reported by a community project or another source; not
  reproduced here.
- **Unverified** — a claim that could not be corroborated; flagged inline.

Nothing here was exercised against a live API key. Prices, model IDs, rate
limits and endpoints change; treat this as a snapshot and re-read the docs
before wiring anything into `e1ctl`.

## 1. Platform shape

| Fact | Source |
|---|---|
| `qianwenai.com` is Alibaba’s official Qwen MaaS marketing site and model marketplace, not an API endpoint | [qianwenai.com](https://www.qianwenai.com/), [llms.txt](https://www.qianwenai.com/llms.txt) |
| API keys, docs, pricing, workbench and the try-ai console live on `platform.qianwenai.com` | [docs index](https://platform.qianwenai.com/docs/llms.txt) |
| The platform offers text, vision, image/video generation, speech, embedding/rerank, 3D and world models, plus agent infrastructure | [docs index](https://platform.qianwenai.com/docs/llms.txt) |
| It is compatible with OpenAI, Anthropic and DashScope protocols | [introduction](https://platform.qianwenai.com/docs/developer-guides/getting-started/introduction), [API key](https://platform.qianwenai.com/docs/api-reference/preparation/api-key) |

The marketing site exposes `.md` versions of most pages by appending `.md` to
the URL; a few pages are web-only. The docs index says the full documentation
corpus is ~12 MB and recommends reading pages on demand.

## 2. Access, keys and protocols

### 2.1 API keys

| Kind | Key format | Billing | Endpoint rule |
|---|---|---|---|
| 按量付费 (pay-as-you-go) | `sk-ws-` (early keys `sk-`) | per-model usage | use the model API docs’ pay-as-you-go endpoints |
| Token Plan | `sk-sp-` | subscription Credits | use the Token Plan dedicated endpoints |

- API keys are created in the [API Keys](https://platform.qianwenai.com/home/api-keys)
  page; the full key is shown once. Pay-as-you-go keys belong to a business
  workspace (业务空间) and inherit its model access and rate limits; a workspace
  allows at most 20 keys.
- Token Plan does **not** cover every model. The supported model list is in the
  personal/team plan pages, and a Token Plan key must be used with its own
  endpoint. Mixing key types and endpoints does not work: a pay-as-you-go call
  with a Token Plan key is still billed per use, and vice versa.
- Token Plan speech endpoints are described in
  [04 §1](04-qianwen-speech-long-audio.md); the docs point to the Token Plan
  management pages for the exact endpoints. The speech host
  `token-plan.maas.qianwenaiapi.com` is **external/unverified** here; verify it
  in the console before relying on it.

### 2.2 Base URLs and protocols

| Purpose | Base URL | Notes |
|---|---|---|
| OpenAI Chat Completions | `https://maas.qianwenaiapi.com/compatible-mode/v1` | `POST /chat/completions` |
| OpenAI Responses | same | `POST /responses`; old `/api/v2/apps/protocols/compatible-mode/v1/responses` is deprecated |
| Anthropic Messages | `https://maas.qianwenaiapi.com/apps/anthropic` | `POST /v1/messages`; no `/v1/models` discovery endpoint |
| DashScope HTTP | `https://maas.qianwenaiapi.com/api/v1` | `services/aigc/text-generation/generation`, `services/aigc/multimodal-generation/generation`, … |
| DashScope WebSocket | `wss://cn-beijing.maas.qianwenaiapi.com/api-ws/v1/inference` | realtime speech/multimodal |
| Region-specific host | `https://cn-beijing.maas.qianwenaiapi.com/...` | same paths as the China host |

Auth is `Authorization: Bearer <key>` for OpenAI/DashScope. The Anthropic
endpoint also accepts `x-api-key`. The Anthropic base URL must **not** end in
`/v1/`; clients that append `/v1/models` will request `/v1/v1/models` and get
404. Add the model manually to skip discovery.

### 2.3 SDKs

- **OpenAI SDK** — Python, Node.js, Java (≥ 4.30.0), Go (`openai-go` ≥ v2.4.0;
  the docs’ install example uses v3.30.0). Point `base_url` at the OpenAI
  compatible host.
- **DashScope SDK** — Python ≥ 2.0.1, Java. Python 2.0 uses
  `client.chat.completions.create` for text-only models and
  `client.multimodal.chat.create` for models whose input modality includes
  image/video; Java uses `Generation` / `MultiModalConversation`.
- **Anthropic SDK** — Python, Node.js; point `base_url` at `/apps/anthropic`.
- **AOQ SDK** — for realtime API speech/multimodal models.

## 3. API surface

### 3.1 Text, chat and reasoning

The primary text API is OpenAI Chat Completions, with Responses and Anthropic
Messages as alternatives; DashScope is the native SDK surface.

Features documented across these APIs:

- Streaming (`stream: true`, SSE), multi-turn messages, system prompts.
- Function calling / tool calls, parallel tool calls, MCP tools.
- Structured output constrained by JSON Schema.
- Thinking / deep reasoning with `reasoning_effort` (`low`, `high`, `xhigh`),
  `thinking_budget`, `enable_thinking`; thinking tokens count as output tokens.
- Context cache: implicit prefix caching, explicit cache breakpoints
  (`cache_control` / `prompt_cache_breakpoint`, TTL `5m` or `1h`) and Qwen4
  explicit cache; Responses also has a session cache header
  (`x-dashscope-session-cache: enable`).
- Batch: Batch File (async, 50% of real-time price) and Batch Chat (async,
  limited-time 50% discount, no free quota/cache).
- Partial mode / prefix completion; image, video, audio and PDF inputs on
  supported models.

**DashScope endpoint gotcha.** Qwen4-Max, Qwen3.8, Qwen3.7, Qwen3.6 and Qwen3.5
series must use the DashScope **multimodal** endpoint even when the input is
text-only; the text endpoint returns `url error`. User `content` must be an
array of objects (e.g. `[{"text": "…"}]`) for those models.

### 3.2 Vision, documents and OCR

- Image and video understanding through the chat APIs (`image_url`, `video`,
  `video_url`, `input_audio`, `file`).
- `qwen3-vl-plus` is the current Qwen3 VL Plus model; `qwen3.5-ocr` and
  `qwen-vl-ocr` target document/OCR extraction; `gui-plus` targets GUI
  understanding and interaction.
- `qwen-doc-turbo` extracts structured data, classifies, moderates and
  summarizes documents; `qwen-long` handles very long documents.
- PDF understanding is a built-in tool (`pdf_parsing`) as well as a `file`
  content block.

### 3.3 Image generation

Async task APIs; models are billed per successful output image, with some
models charging for input images and/or resolution tiers. Current families:

- **Qwen-Image** — `qwen-image-3.0-pro`, `qwen-image-3.0`,
  `qwen-image-2.1-pro`, `qwen-image-2.1-turbo`, `qwen-image-2.0-pro`,
  `qwen-image-2.0`, `qwen-mt-image-2.0`, `qwen-mt-image`.
- **Wan / 万相** — `wan2.7-image-pro`, `wan2.7-image`, `wan2.6-image`,
  `wan2.6-t2i`, `wan2.5-i2i-preview`, `wan2.5-t2i-preview`,
  `wan2.2-t2i-flash`, `wan2.2-t2i-plus`, `wanx2.1-imageedit`,
  `wanx2.1-t2i-plus`, `wanx2.1-t2i-turbo`, `wanx2.0-t2i-turbo`, `wanx-v1`.
- **Others** — `z-image-turbo`, Vidu reference-to-image models, Kling image
  generation, `wanx-poster-generation-v1`, `wanx-sketch-to-image-lite`,
  virtual-model and shoe-model utilities.

### 3.4 Video generation

Async task APIs; billed per output video second, with resolution/mode tiers and
some models charging for input video. Current families:

- **Wan / 万相** — `wan3.0-video-prime`, `wan3.0-video`, `wan2.7-t2v`,
  `wan2.6-t2v`, `wan2.5-t2v-preview`, `wan2.2-t2v-plus`,
  `wanx2.1-t2v-plus`, `wanx2.1-t2v-turbo`, plus i2v, r2v, s2v, kf2v,
  animate and video-edit variants.
- **HappyHorse** — `happyhorse-1.1-t2v/i2v/r2v`, `happyhorse-1.0-*`,
  `happyhorse-1.0-video-edit`.
- **Kling** — `kling-v4-video-generation`, `kling-v3-*`.
- **PixVerse** — v6/v5.6/c1 t2v, it2v, kf2v, r2v, lipsync, motioncontrol,
  upscale.
- **Vidu** — `viduq3-*`, `viduq2-*` text/image/reference/first-last-frame to
  video.
- **MiniMax** — `MiniMax/MiniMax-H3` (t2v, i2v, reference).

### 3.5 Speech

See [04-qianwen-speech-long-audio.md](04-qianwen-speech-long-audio.md) for the
ASR/TTS model tables, limits, pricing and the hour-long pipeline brainstorm.
Families include `qwen-audio-3.1-asr-flash(-filetrans/-streaming/-message)`,
`qwen3-asr-flash(-filetrans/-realtime)`, `qwen-audio-3.1-tts-flash/plus/next`,
`qwen3-tts-flash(-realtime)`, `cosyvoice-v3.5-plus/flash`, MiniMax
`speech-2.8-*`, realtime dialogue (`qwen-audio-3.1-realtime-*`,
`qwen-audio-3.1-live`), live translation (`qwen3.8-livetranslate-flash-realtime`,
`qwen3.5-livetranslate-flash-realtime`, `qwen3-livetranslate-flash`) and the
Qwen-Omni models in §4.4.

### 3.6 Embedding and rerank

- Text embedding: `text-embedding-v4` (Qwen3-based, 64–2048 dims),
  `text-embedding-v3`, `text-embedding-v2`, `text-embedding-v1`,
  `text-embedding-async-v2/v1`, `qwen3.7-text-embedding`,
  `qwen3.7-text-embedding-flash`.
- Multimodal embedding: `qwen3-vl-embedding`, `qwen2.5-vl-embedding`,
  `multimodal-embedding-v1`, `tongyi-embedding-vision-flash`,
  `tongyi-embedding-vision-plus`.
- Rerank: `qwen3.7-text-rerank`, `qwen3-rerank`, `qwen3-vl-rerank`,
  `gte-rerank-v2`.
- Billed per million input tokens; batch is 50% of real-time.

### 3.7 3D and world models

- **Tripo** — `Tripo-H3.1`, `Tripo-P1.0`, `Tripo-ImageToSplat`,
  `Tripo-Texture`, `Tripo-Segmentation`, `Tripo-SmartSegmentation`,
  `Tripo-MeshCompletion`, `Tripo-Retopology`, `Tripo-ConvertFormat`,
  `Tripo-RigCheck`, `Tripo-AutoRig`, `Tripo-AnimationRetarget`.
- **World model** — `happyoyster-1.0-adventure` (open-world interactive
  exploration; text/image input).

### 3.8 Agent infrastructure and built-in tools

The platform sells Managed Agents (hosted runtime with sandbox, sessions, MCP,
Skills, multi-agent coordination), RAG/knowledge base, memory, sandbox and
Skills. For direct API use, the documented built-in tools are:

| Tool | Protocol | Fee |
|---|---|---|
| 联网搜索 `web_search` | Responses, Anthropic | ¥4 / 1K calls; `turbo` ¥3 |
| 网页抓取 `web_extractor` / `web_fetch` | Responses / Anthropic | free, limited |
| 代码解释器 `code_interpreter` | Responses | free, limited |
| 以文搜图 `t2i_search` | Responses | ¥24 / 1K calls |
| 以图搜图 `i2i_search` | Responses | ¥48 / 1K calls |
| PDF 理解 `pdf_parsing` | Completions, Responses, Anthropic | ¥0.02 / page |
| 知识库检索 `file_search` | Responses | knowledge-base service |

Function calling and MCP themselves have no tool fee; tool descriptions count
as input tokens. The Anthropic web-search tool requires a client identifier in
`system` (`x-anthropic-billing-header: cc_entrypoint=cli;`) to activate.

## 4. Model catalog

The model marketplace groups models by capability and provider. Model display
names are not always the API `model` ID; snapshot models carry a date. Rows
marked `—` below were not individually read from a model page; they follow the
family pattern and should be confirmed on the model page. The authoritative
lists are the docs’ model-list pages, e.g.
[text generation](https://platform.qianwenai.com/docs/models/model-list-text-generation.md),
[image generation](https://platform.qianwenai.com/docs/models/model-list-image-generation.md),
[video generation](https://platform.qianwenai.com/docs/models/model-list-video-generation.md),
[omni](https://platform.qianwenai.com/docs/models/model-list-omni.md),
[embedding/rerank](https://platform.qianwenai.com/docs/models/model-list-embedding-reranking.md).

### 4.1 Text and code models

Prices are 元/M tokens, input/output, from the model pages read on 2026-12-01.
“Thinking” is the maximum output including reasoning; “CoT” is the maximum
reasoning chain.

| Model ID | Input | Context | Max output | Price in/out | Notes |
|---|---|---|---|---|---|
| `qwen4-max` | text, image, video | 1M | 128K (256K thinking) | ¥10 / ¥30 | flagship; explicit cache, CoT summary, built-in tools; no batch inference per the latest-model doc |
| `qwen3.8-max` | text, image, video | 1M | 128K | ¥12 / ¥36 | 2.4T MoE; programming/office |
| `qwen3.7-max` | text, image, video | 1M | 128K | — | previous Max |
| `qwen-max` | text | 1M | — | — | rolling alias; use a snapshot for a fixed version |
| `qwen3.7-plus` | text, image, video | 1M | 128K | ¥2 / ¥8 (limited 8折) | balanced Plus |
| `qwen3.6-plus` | text, image, video | 1M | — | — | Plus series |
| `qwen3.5-plus` | text, image, video | 1M | — | — | Plus series |
| `qwen-plus` | text | 1M | 32K | ¥0.8 / ¥2 (thinking out ¥8) | text-only Plus |
| `qwen3.8-flash` | text, image, video | 1M | 128K | ¥0.8 / ¥2.7 | fast multimodal |
| `qwen3.7-flash` | text, image, video | 1M | — | — | Flash series |
| `qwen3.6-flash` | text, image, video | 1M | — | — | Flash series |
| `qwen3.5-flash` | text, image, video | 1M | — | — | Flash series |
| `qwen-flash` | text | 1M | — | — | rolling Flash alias |
| `qwen-long` | text | 10M | 8K | ¥0.5 / ¥2 | long documents; RPM 1200 |
| `qwen3-coder-flash` | text | 1M | 65K | ¥1 / ¥4 | coding agent; RPM 5000 |
| `qwen3-vl-plus` | text, image, video | 256K | 32K | ¥1 / ¥10 | vision; RPM 3000 |
| `qwen3.5-ocr` | image | — | — | — | document/OCR |
| `qwen-vl-ocr` | image | — | — | — | OCR |
| `gui-plus` | image | — | — | — | GUI understanding/interaction |
| `qwen-mt-uni` | text, document, image, audio | — | — | input-only, modality-tiered | 152-language translation |
| `qwen-mt-plus` / `-flash` / `-lite` | text | — | — | — | translation |
| `qwen-doc-turbo` | document | — | — | — | extraction, classification, summary |
| `qwen-deep-research` | text | — | — | — | multi-step research agent |
| `tongyi-intent-detect-v3` | text | — | — | — | intent + slot prediction |
| `tongyi-xiaomi-analysis-flash` / `-pro` | text | — | — | — | dialogue analysis |
| `decision-model-preview` | text | — | — | — | structured decision model |

Open-weight Qwen models are also exposed as API models, e.g.
`qwen3.8-2.4t-a95b`, `qwen3.8-27b`, `qwen3.6-27b`, `qwen3.6-35b-a3b`,
`qwen3.5-122b-a10b`, `qwen3.5-27b`, `qwen3.5-35b-a3b`,
`qwen3.5-397b-a17b`. Snapshot IDs (e.g. `qwen3.8-max-0902`,
`qwen3.7-flash-2026-07-15`) pin a date.

### 4.2 Third-party text models

The platform resells third-party models. The Anthropic API reference lists these
as directly callable: `deepseek-v4.1-flash`, `deepseek-v4.1-flash-1017`,
`deepseek-v4-pro-0813`, `deepseek-v4-pro`, `deepseek-v4-flash-0731`,
`kimi-k3.1-pro`, `kimi-k3`, `kimi-k2.7-code`, `kimi-k2.6`, `kimi-k2.5`,
`glm-5.3`, `glm-5.2`, `glm-5.1`, `glm-5`, `MiniMax-M2.5`. The model marketplace
also lists DeepSeek (Vanchin and SiliconFlow hosted), Kimi, GLM, MiniMax,
StepFun, Unisound, MiMo, AntDigital (`Ling-3.1-flash`), Xing and others.
Provider-prefixed IDs (e.g. `vanchin/deepseek-v4-pro`,
`siliconflow/deepseek-v3.2`, `ZHIPU/GLM-5.3`) require enabling the
corresponding third-party service in the marketplace first.

### 4.3 Omni models

| Model | Input | Output | Notes |
|---|---|---|---|
| `qwen3.8-omni-flash` | text, image, audio, video | text | 1M long sequence |
| `qwen3.8-omni-flash-realtime` | text, audio, video | text, audio | realtime duplex |
| `qwen3.5-omni-plus` / `-flash` | text, image, audio, video | text, audio | 10 h+ audio understanding claimed |
| `qwen3.5-omni-plus-realtime` / `-flash-realtime` | text, audio, video | text, audio | realtime |
| `qwen3-omni-flash` | text, image, audio, video | text, audio | 119 text languages, 20 voice languages |

Omni pricing is per million tokens with modality-specific audio rates; see the
[pricing page](https://platform.qianwenai.com/docs/developer-guides/getting-started/pricing)
and note 04 for the audio-token conversion table.

### 4.4 Image, video, speech, embedding, 3D summaries

- **Image**: see §3.3; 37 models in the marketplace list.
- **Video**: see §3.4; the list spans Wan, HappyHorse, Kling, PixVerse, Vidu
  and MiniMax-H3.
- **Speech**: see §3.5 and note 04.
- **Embedding/rerank**: see §3.6.
- **3D/world**: see §3.7.

## 5. Pricing and billing

- **Text** — per million input/output tokens; thinking tokens are output tokens.
  Some models have tiered pricing by input length (the whole request uses the
  tier it falls into).
- **Image** — per successful output image; some models charge input images and
  resolution tiers.
- **Video** — per output video second, tiered by resolution/mode; some models
  also charge input video seconds.
- **Speech** — TTS per character (new Qwen-Audio-TTS per token), ASR per audio
  second (new Qwen-Audio-ASR per token), voice cloning per created voice.
- **Embedding/rerank** — per million input tokens.
- **Batch** — Batch File is 50% of real-time; Batch Chat is a separate async
  dimension with a limited-time 50% discount.
- **Cache** — cache reads are discounted; Qwen4 explicit cache creation is
  ¥12.5/M (5 m) or ¥20/M (1 h), reads ¥0.5/M.
- **Free quota** — new-user free quota exists and is separate from Token Plan
  Credits; failed calls are not billed and do not consume quota.
- **Token Plan** — subscription Credits, personal/team tiers, monthly/quarterly/
  annual; supports a subset of models and includes Harness benefits for some
  tiers.

Example text prices: `qwen4-max` ¥10/¥30; `qwen3.8-max` ¥12/¥36;
`qwen3.7-plus` ¥2/¥8 (limited 8折); `qwen-plus` ¥0.8/¥2 (thinking output ¥8);
`qwen3.8-flash` ¥0.8/¥2.7; `qwen-long` ¥0.5/¥2; `qwen3-coder-flash` ¥1/¥4;
`qwen3-vl-plus` ¥1/¥10.

## 6. Gotchas and caveats

- **Display name ≠ API ID.** The marketplace shows marketing names; always use
  the `model` string from the model page or API reference.
- **Rolling aliases.** `qwen-max`, `qwen-plus`, `qwen-flash`,
  `qwen-plus-latest` are dynamic and can change without notice. Use a dated
  snapshot ID when reproducibility matters.
- **Qwen4-Max preview is gone.** `qwen4-max-preview` was retired on
  2026-11-25; old requests route to `qwen4-max` and are billed at the standard
  price.
- **Qwen4-Max limitations.** The latest-model doc says it does not support model
  tuning or deployment, and the capability table says batch inference is not
  supported, even though the generic model page lists fine-tuning and batch
  features. Treat those generic links as non-specific.
- **DashScope multimodal endpoint.** Qwen4/Qwen3.8/Qwen3.7/Qwen3.6/Qwen3.5
  series require the multimodal endpoint even for text; using the text endpoint
  returns `url error`.
- **Anthropic discovery.** The Anthropic-compatible endpoint has no
  `/v1/models`; do not end the base URL with `/v1/`.
- **Responses rate limits.** The Responses API can return HTTP 200 with
  `status: "failed"` and an `error` field for rate limits; do not rely only on
  the HTTP status.
- **Thinking defaults.** Qwen4-Max defaults to thinking on with
  `reasoning_effort=high` and `thinking_budget=131072`; set
  `enable_thinking=false` or `reasoning.effort=low` when latency/cost matters.
  `preserve_thinking` defaults on for multi-turn tool use.
- **Token Plan coverage.** Not all models are in Token Plan; check the plan’s
  supported-model list. Token Plan keys and pay-as-you-go keys are not
  interchangeable.
- **Region hosts.** The docs use both `maas.qianwenaiapi.com` and
  `cn-beijing.maas.qianwenaiapi.com`; the latter appears in the model-page
  examples. Both are documented, but a given model/region availability may
  differ — verify in the console.
- **Prices and limits change.** This snapshot is 2026-12-01; pin model IDs and
  re-read pricing before committing to a cost-sensitive path.

## 7. Sources (read 2026-12-01)

- [千问AI平台 marketing site](https://www.qianwenai.com/) and
  [llms.txt](https://www.qianwenai.com/llms.txt)
- [Model marketplace](https://www.qianwenai.com/models)
- [Developer docs index](https://platform.qianwenai.com/docs/llms.txt)
- [Getting started / introduction](https://platform.qianwenai.com/docs/developer-guides/getting-started/introduction)
- [Latest model: Qwen4-Max](https://platform.qianwenai.com/docs/developer-guides/getting-started/latest-model)
- [Text generation quickstart](https://platform.qianwenai.com/docs/developer-guides/text-generation/quickstart)
- [Model selection](https://platform.qianwenai.com/docs/developer-guides/getting-started/model-selection)
- [Pricing](https://platform.qianwenai.com/docs/developer-guides/getting-started/pricing)
- [API key](https://platform.qianwenai.com/docs/api-reference/preparation/api-key)
- [API keys and endpoints](https://platform.qianwenai.com/docs/developer-guides/administration/api-keys)
- [Install SDK](https://platform.qianwenai.com/docs/api-reference/preparation/install-sdk)
- [OpenAI Chat API reference](https://platform.qianwenai.com/docs/api-reference/chat/openai-chat)
- [OpenAI Responses API reference](https://platform.qianwenai.com/docs/api-reference/chat/openai-responses)
- [Anthropic Messages API reference](https://platform.qianwenai.com/docs/api-reference/chat/anthropic)
- [Token Plan overview](https://platform.qianwenai.com/docs/token-plan/overview)
- Model list pages:
  [text](https://platform.qianwenai.com/docs/models/model-list-text-generation),
  [image](https://platform.qianwenai.com/docs/models/model-list-image-generation),
  [video](https://platform.qianwenai.com/docs/models/model-list-video-generation),
  [omni](https://platform.qianwenai.com/docs/models/model-list-omni),
  [embedding/rerank](https://platform.qianwenai.com/docs/models/model-list-embedding-reranking),
  [3D](https://platform.qianwenai.com/docs/models/model-list-3d-generation),
  [world model](https://platform.qianwenai.com/docs/models/model-list-world-model)
- Model pages:
  [qwen4-max](https://www.qianwenai.com/models/qwen4-max),
  [qwen3.8-max](https://www.qianwenai.com/models/qwen3.8-max),
  [qwen3.8-flash](https://www.qianwenai.com/models/qwen3.8-flash),
  [qwen3.7-plus](https://www.qianwenai.com/models/qwen3.7-plus),
  [qwen-plus](https://www.qianwenai.com/models/qwen-plus),
  [qwen-long](https://www.qianwenai.com/models/qwen-long),
  [qwen3-coder-flash](https://www.qianwenai.com/models/qwen3-coder-flash),
  [qwen3-vl-plus](https://www.qianwenai.com/models/qwen3-vl-plus)
- Speech sources: [04 §5](04-qianwen-speech-long-audio.md)
