# Backend stack research: meeting recordings with speaker diarization

- **Date:** 2026-11-20
- **Status:** Research input for a decision, not a decision. No ADR yet. Revisit when the requirements PDF arrives.
- **Scope:** The language, key libraries and architecture for a backend that ingests real-time audio streams, records them, and produces transcripts with speaker labels (diarization). Video may be added later.
- **Method:** Primary sources only: official docs, GitHub READMEs, model cards, RFCs and first-party engineering blogs. Each claim carries its source URL inline. Version numbers and dates are as of the date above. This field changes month to month, so re-check any version before pinning it.

---

## TL;DR

1. **Use two languages and split them by job.** **Go** runs the real-time edge: connections, WebRTC/WebSocket ingest, recording, orchestration and the API. **Python** runs the ML work: ASR and diarization. The two talk over **gRPC streaming** for live work and a **durable queue** for post-meeting batch jobs. No single language is best at both. Every serious open-source diarization stack (pyannote, NeMo, WhisperX, diart) is Python-first, while long-lived concurrent connections and media plumbing are Go's strengths (Pion, LiveKit).
2. **Diarization may matter less than expected.** If audio arrives as **one track per participant** (your own WebRTC client, an SFU, or Recall.ai's separate-audio mode), you already know who is speaking, and diarization is only needed for mixed audio or shared in-room microphones. LiveKit's docs say this directly ([LiveKit diarization](https://docs.livekit.io/agents/models/stt/diarization/)). This is the most important open question for the PDF.
3. **Plan for two passes.** A **live pass** gives provisional speaker labels (streaming ASR plus streaming diarization, around 1 s latency). A **post-meeting pass** gives final labels (batch pyannote `community-1` or a NeMo model, which are more accurate). The batch models are clearly more accurate than the streaming ones (figures in §2).
4. **Put ASR and diarization behind an interface** so a managed API (Deepgram, AssemblyAI, pyannoteAI) and a self-hosted model are interchangeable adapters. That keeps the build-vs-buy choice reversible, and it gives TDD a natural place to put a fake.
5. **Do not write your own SFU.** If you need browser or app clients, adopt **LiveKit** (Go, Apache-2.0, built on Pion) or build on **Pion** directly for a small ingest-only service.

---

## 1. Language comparison for the service/gateway layer

Ratings are relative to this workload: many long-lived audio streams, soft real-time, and ML hand-off. They are judgments built from the cited facts, not benchmarks.

| Criterion | Go | Rust | Python | Elixir | TypeScript/Node |
|---|---|---|---|---|---|
| Concurrency for many long-lived streams | Goroutines, easy and proven at scale (LiveKit SFU is Go) | async/tokio, excellent but more complex | asyncio is fine for I/O; CPU work blocks the loop; free-threading is now official but new | BEAM processes, best-in-class isolation and supervision | Single-threaded event loop; fine for I/O, weak for CPU media work |
| Latency / GC for audio | Concurrent, non-moving GC; pauses don't grow with heap size; tunable | No GC, most predictable | GIL by default; refcount GC | Per-process GC, so no global pauses | V8 GC; fine for signalling |
| Media library ecosystem | **Strong:** Pion (pure Go WebRTC), LiveKit, go-gst, Opus bindings | Good and maturing: webrtc-rs, str0m, gstreamer-rs | **Strong** for files and ML (PyAV, torchaudio); weaker for RTC (aiortc) | Membrane, ex_webrtc (0.x) | mediasoup (C++ worker), werift |
| ML interop | gRPC/queue to Python; cgo to sherpa-onnx or whisper.cpp | ONNX Runtime and candle bindings; still mostly hands off to Python | **Native**: every diarization stack is here | Nx/Bumblebee; diarization stacks are not | onnxruntime-node; sherpa-onnx has Node bindings |
| Testing + coverage tooling | Built in: `go test -cover`, `-race`, fuzzing, **integration-test coverage via `go build -cover`** | `cargo-llvm-cov` with `--fail-under-*` gates | pytest + coverage.py / pytest-cov, mature | Built-in `mix test --cover` with a failing threshold | vitest/c8/istanbul, mature |
| Hiring / dev velocity (judgment) | High; simple language, fast CI builds | Lower velocity, steeper curve | Highest for ML, risky for the real-time edge | Small talent pool | Very high, but needs a second runtime for media |

Evidence for the table:

- **Go GC.** The Go GC is "tracing, mark-sweep, non-moving" and "not fully stop-the-world and does most of its work concurrently"; it "avoids making the length of any global application pauses proportional to the size of the heap". Tuning is via `GOGC` and `GOMEMLIMIT` ([Go GC guide](https://go.dev/doc/gc-guide)). At 20 ms audio frames, GC pauses are not a practical problem. A jitter buffer absorbs far larger network variance.
- **Go version.** The latest major release is Go 1.27.0, released 2026-08-19 ([Go release history](https://go.dev/doc/devel/release)).
- **Go integration-test coverage.** Since Go 1.20, `go build -cover` plus `GOCOVERDIR` and `go tool covdata` measure coverage of whole binaries in end-to-end tests ([go.dev/doc/build-cover](https://go.dev/doc/build-cover)). This matters for strict coverage hooks, because streaming code is best tested end to end.
- **Rust coverage.** `cargo-llvm-cov` has `--fail-under-lines/functions/regions` gates. Branch coverage is still nightly-only and unstable ([cargo-llvm-cov](https://github.com/taiki-e/cargo-llvm-cov)).
- **Elixir coverage.** `mix test --cover` has a built-in threshold (default 90) that exits with status 1 when coverage is below it ([Mix.Tasks.Test](https://mix.hexdocs.pm/Mix.Tasks.Test.html)).
- **Python free-threading.** Free-threaded Python is officially supported in 3.14 (PEP 779), with a 5–10% single-thread penalty. 3.14 was released 2025-10-07, and 3.15 docs are current ([What's New in 3.14](https://docs.python.org/3/whatsnew/3.14.html)). It is still young for a production media gateway, and ML libraries vary in support (**not verified per library**).
- **Elixir media.** ex_webrtc is 0.18.x and "does not use Membrane under the hood" ([ex_webrtc](https://github.com/elixir-webrtc/ex_webrtc)). Membrane (Software Mansion, Apache-2.0, `~> 1.3`) has WebRTC, RTMP, HLS, Opus and FFmpeg-swresample plugins ([membrane_core](https://github.com/membraneframework/membrane_core)).
- **Node media.** mediasoup is "a low-level SFU component" library with a C++ worker and a Node.js/Rust API (ISC licence) ([mediasoup](https://github.com/versatica/mediasoup)).

**Verdict:** Go is a sound pick for the gateway, and the user's initial guess holds. Rust is the alternative if you expect heavy in-process DSP or very tight per-stream CPU budgets, at the cost of velocity. Elixir is technically excellent for connection supervision, but its ecosystem and hiring pool are thin. Python should not be the edge, but it must be the ML tier.

---

## 2. ASR and diarization ecosystem

### 2.1 Diarization

| Option | Licence | Native language | Streaming? | GPU | Notes |
|---|---|---|---|---|---|
| **pyannote.audio 4.1.1** + `speaker-diarization-community-1` | Code MIT; model **CC-BY-4.0**, **gated on HF** (accept conditions + token) | Python ≥ 3.11 | **Batch only** (no streaming in OSS pipelines) | Runs on CPU by default; `.to(cuda)` | DER: AMI 17.0, DIHARD3 20.2, VoxConverse 11.2. About 31 s per hour of audio on an H100. Has an "exclusive" output for aligning turns with words. |
| **pyannoteAI `precision-2`** (hosted) | Commercial | API | Batch | n/a | DER: AMI 12.9, DIHARD3 14.7. |
| **pyannoteAI `Live-1`** (hosted, beta) | Commercial | WebSocket API | **Yes**, claims sub-300 ms | n/a | Up to 8 speakers per stream; 16 kHz mono float32 in 100 ms chunks. No accuracy figures published. |
| **NVIDIA Streaming Sortformer `diar_streaming_sortformer_4spk-v2`** | **CC-BY-4.0** | Python (NeMo); GGUF via NeMo-Speech.cpp | **Yes**: 0.32 s / 1.04 s / 10 s / 30.4 s latency presets | NVIDIA GPU (RTF measured on RTX 6000 Ada) | **Max 4 speakers.** DIHARD3 DER around 18.9 |
| **NVIDIA `Nemotron-3-Diarization`** (2026-09-23) | **OpenMDW-1.1** (commercial use allowed) | NeMo 3.0, HF Transformers, NeMo-Speech.cpp | **Yes**: 0.32–30.4 s presets | Ampere / Ada / Hopper / Blackwell | **Up to 8 speakers**; DIHARD3 DER 12.73 (30.4 s) / 13.55 (0.32 s); NOTSOFAR1 6.77. |
| **diart** | MIT | Python | Yes (0.5–5 s latency), built on pyannote models | CPU or GPU | Recommends `pyannote.audio<3.1` for reproducing results, which suggests it lags upstream. Open-issue count suggests slow maintenance (**not verified**). |
| **sherpa-onnx** | Apache-2.0 | C/C++ core; bindings for **Go**, Rust, Python, Node, Java, C#, Swift… | Diarization docs don't say (**appears offline/batch, not verified**) | CPU-first; NPUs; Jetson GPU | pyannote-segmentation-3.0 and reverb segmentation + 3D-Speaker/NeMo embeddings (ONNX). The only option callable in-process from Go. |
| **WhisperLive** diarization | MIT | Python | Online cosine clustering on pyannote embeddings | Optional | Rudimentary; not on the TensorRT backend. |

Sources: [pyannote-audio README](https://github.com/pyannote/pyannote-audio), [PyPI pyannote.audio](https://pypi.org/project/pyannote.audio/) (4.1.1 released 2026-11-19; 4.0.0 on 2025-09-29), [community-1 model card](https://huggingface.co/pyannote/speaker-diarization-community-1), [pyannoteAI streaming tutorial](https://docs.pyannote.ai/tutorials/streaming-real-time), [pyannoteAI Live-1 blog](https://www.pyannote.ai/blog/introducing-live-1-streaming-diarization) (page dated 2026-11-18, but its text says it launched July 2026, so the date is inconsistent), [Streaming Sortformer v2 card](https://huggingface.co/nvidia/diar_streaming_sortformer_4spk-v2), [Streaming Sortformer paper](https://arxiv.org/abs/2507.18446), [Nemotron-3-Diarization card](https://huggingface.co/nvidia/nemotron-3-diarization), [diart](https://github.com/juanmc2005/diart), [sherpa-onnx](https://github.com/k2-fsa/sherpa-onnx), [sherpa-onnx diarization docs](https://k2-fsa.github.io/sherpa/onnx/speaker-diarization/index.html), [WhisperLive](https://github.com/collabora/WhisperLive).

Takeaways:

- **Batch beats streaming on accuracy.** Nemotron-3 at 0.32 s is close to its own 30 s offline figure, so the gap is narrowing. Streaming Sortformer v2's cap of 4 speakers is a hard problem for meetings. Nemotron-3-Diarization lifts it to 8.
- **Gated models create an operations task.** pyannote models need a Hugging Face account, accepted conditions and a token. Vendor them for offline use (the community-1 card documents cloning with git-lfs) so CI and production never depend on HF availability.
- **Licences are all commercially usable,** but CC-BY-4.0 requires attribution. OpenMDW-1.1 is NVIDIA's own licence: have someone read it before production use. **I have not reviewed its full terms.**

### 2.2 ASR

| Option | Licence | Language | Streaming? | Notes |
|---|---|---|---|---|
| **faster-whisper** (CTranslate2) | MIT | Python | Not in core; via WhisperLive, whisper_streaming, speaches | Up to 4x faster than openai/whisper. large-v2 on GPU: 63 s vs 143 s for 13 min of audio (int8: 59 s, 2.9 GB VRAM). CPU int8 supported. CUDA 12 + cuDNN 9. |
| **WhisperX** | BSD-2 | Python | **Batch** ("70x realtime" large-v2) | faster-whisper + wav2vec2 forced alignment (word timestamps) + pyannote community-1 diarization. Under 8 GB VRAM. The **batch-pass reference recipe**. |
| **whisper.cpp** | MIT | C/C++; **Go bindings in-repo** (`bindings/go`) | `whisper-stream` example (near-real-time, about 0.5 s sampling) | CUDA, Vulkan, Metal, ROCm, OpenVINO. Silero VAD. Only experimental "tinydiarize" speaker-turn markers. |
| **NVIDIA Parakeet TDT 0.6B v3** | CC-BY-4.0 | NeMo | Offline; streaming via chunked inference | 25 European languages, word timestamps. Open ASR Leaderboard average WER 6.34%. Released 2025-08-14. |
| **NVIDIA Nemotron 3.5 ASR Streaming 0.6B** | OpenMDW-1.1 | NeMo 26.06, HF Transformers ≥ 5.13, NeMo-Speech.cpp | **Native cache-aware streaming**: 80 ms – 1.12 s chunks | 40 locales (19 "transcription-ready"). English WER 7.91% at 1.12 s. Released 2026-06-04. |
| **sherpa-onnx** | Apache-2.0 | C++ core, **Go**/Python/Rust/Node… | Streaming (Zipformer, Paraformer) and offline (Whisper, SenseVoice, Parakeet) | Edge / on-prem / CPU option, callable from Go via cgo. |
| **whisper_streaming** | MIT | Python | Yes (3.3 s latency in the paper) | Self-described as "becoming outdated in 2025", superseded by SimulStreaming. |

Sources: [faster-whisper](https://github.com/SYSTRAN/faster-whisper), [WhisperX](https://github.com/m-bain/whisperX), [whisper.cpp](https://github.com/ggml-org/whisper.cpp), [Parakeet TDT 0.6B v3 card](https://huggingface.co/nvidia/parakeet-tdt-0.6b-v3), [Nemotron 3.5 ASR Streaming card](https://huggingface.co/nvidia/nemotron-3.5-asr-streaming-0.6b), [sherpa-onnx](https://github.com/k2-fsa/sherpa-onnx), [whisper_streaming](https://github.com/ufal/whisper_streaming).

**Language matters:** Parakeet v3 covers European languages only. If meetings are in Portuguese, English or other languages, check per-language WER on the model cards before choosing. Whisper-family models cover the widest range of languages. **This is an open question.**

### 2.3 Managed APIs (build vs buy)

| Vendor | Streaming diarization | Notes |
|---|---|---|
| **AssemblyAI** | Yes: `speaker_labels: true` on the streaming WebSocket; labels final at turn end | `assemblyai-stt-3-7-realtime`, **$0.30/hr**; `max_speakers` 1–10 (hard limit). Blog post dated 2026-11-18 ([AssemblyAI](https://assemblyai.com/blog/streaming-speaker-diarization)). |
| **Deepgram** | Yes, but **only the v1 diarizer** for streaming; v2 is batch-only; streaming returns `speaker` without confidence | Self-hosted deployments available. The docs page and the [May 2026 changelog](https://developers.deepgram.com/changelog/2026/5/13) disagree on the streaming parameter (`diarize` vs `diarize_model`): **verify against the live API** ([Deepgram diarization](https://developers.deepgram.com/docs/diarization)). |
| **pyannoteAI** | Live-1 (beta) + precision-2 batch | Changelog lists a Developer plan at €0.198/hour (seen in a search snippet only, **not verified**) ([pyannoteAI changelog](https://www.pyannote.ai/changelog)). |
| **Recall.ai** | Bot-as-a-service: joins Zoom, Meet and Teams and streams **per-participant** PCM | See §5. |

Rough break-even (judgment): at around $0.30/hr, 10,000 meeting-hours a month costs about $3k a month in API fees. That is less than one engineer and much less than GPU fleet operations. Self-hosting pays off when you face data-residency or on-prem constraints, very high volume, or need for custom accuracy, not just to save money early on.

---

## 3. Streaming and transport

| Transport | Use when | Notes |
|---|---|---|
| **WebRTC** | Browser or mobile clients send live audio, and you want NAT traversal, jitter buffering, packet-loss concealment and congestion control | **Pion v4** (MIT, pure Go, "No Cgo usage", Opus/PCM packetizers, Ogg/IVF/H264/Matroska writers) ([pion/webrtc](https://github.com/pion/webrtc)). **LiveKit** (Apache-2.0, Go, built on Pion; SFU + agents + egress/ingress; single binary, Docker or Helm) ([livekit](https://github.com/livekit/livekit)). Rust: webrtc-rs v0.21 (pre-1.0, a sans-IO `rtc` core with a thin async layer) ([webrtc-rs](https://github.com/webrtc-rs/webrtc)); str0m (sans-IO, used as an SFU by Lookback) ([str0m](https://github.com/algesten/str0m)). Node: mediasoup. |
| **WHIP** (RFC 9725, March 2025) | Standard HTTP signalling to ingest WebRTC from encoders such as OBS | One SDP offer/answer over HTTP ([RFC 9725](https://www.rfc-editor.org/rfc/rfc9725.html)). A good fit for a gateway that only ingests. |
| **WebSocket** | Server-to-server audio (bots, Recall.ai, a vendor ASR API), simple clients | The industry default for ASR APIs (Deepgram, AssemblyAI, pyannoteAI Live-1, WhisperLive, Recall.ai). TCP head-of-line blocking is acceptable server-to-server. **Caveat:** Recall.ai found WebSocket masking and fragmentation were a large CPU cost at **video** data rates (see §5). This is not a problem for audio. |
| **gRPC bidirectional streaming** | Gateway ↔ ML worker (internal) | Typed contracts via protobuf. HTTP/2 flow control gives backpressure for free. Easy to fake in tests. ([gRPC core concepts](https://grpc.io/docs/what-is-grpc/core-concepts/), not fetched in this pass.) |
| **RTMP / SRT** | Only if video ingest from broadcast tools becomes a requirement | LiveKit Ingress and Membrane's RTMP plugin cover this. LiveKit's README lists Ingress as a companion repository but **its RTMP/WHIP/SRT details were not verified**. |

**Codecs and formats:**

- **Wire format:** Opus over WebRTC. The Opus RTP clock rate is 48 kHz (RFC 7587, from prior knowledge, **not re-fetched**).
- **ML input:** Almost every model wants **16 kHz mono PCM**: Recall.ai ([docs](https://docs.recall.ai/docs/how-to-get-separate-audio-per-participant-realtime)), WhisperLive, Sortformer and the pyannote community-1 card all say so. The gateway (or worker) must therefore decode Opus, then downmix and resample from 48 kHz to 16 kHz.
- **Recording storage:** Write the **original Opus packets into Ogg** per participant track (Pion ships an Ogg writer), so storage is lossless relative to what was received and needs no re-encode. Store objects in S3-compatible storage with metadata in Postgres. Vexa uses the same Postgres + S3 split ([Vexa](https://github.com/Vexa-ai/vexa)). Produce derived 16 kHz WAV/FLAC for batch ML jobs, or decode on the fly.
- **Per-track timestamps:** Keep a shared meeting clock (RTP timestamps + RTCP sender reports for WebRTC; `timestamp.absolute` for Recall.ai) so per-track transcripts can be merged in order.

---

## 4. Media processing libraries

| Need | Go | Python | Rust |
|---|---|---|---|
| Opus decode/encode | `hraban/opus` (cgo to libopus; encode + decode with PLC/FEC; reads Ogg but **does not write** it) ([hraban/opus](https://github.com/hraban/opus)); `pion/opus` (pure Go; the README says it exports encoder and decoder internals, but **SILK/CELT completeness was not stated**) ([pion/opus](https://github.com/pion/opus)) | PyAV, torchaudio | `opus` crates (**not verified**) |
| Container I/O / transcoding | Shell out to FFmpeg, or use GStreamer | **PyAV**: BSD-3, wheels bundle FFmpeg ([PyAV](https://github.com/PyAV-Org/PyAV)) | gstreamer-rs |
| Pipelines (mix, resample, mux, video) | **go-gst**: MIT, cgo, bindings auto-generated from GIR; a recent breaking regenerator change retracted older tags ([go-gst](https://github.com/go-gst/go-gst)) | PyGObject + GStreamer | **gstreamer-rs** (the GStreamer project's official Rust bindings; I could not load the page because of a bot wall, so this is **not verified**) |
| Resampling 48 kHz → 16 kHz | libsoxr/libswresample via cgo, or a pure-Go resampler (**pick and benchmark**) | torchaudio / soxr | rubato (**not verified**) |

**Recommendation:** Keep **cgo out of the gateway** if possible, for simpler builds, cross-compilation and race-detector-friendly tests. Store Opus untouched and do decode, resample and VAD in the Python worker, where PyAV/torchaudio already exist. Push heavier transcoding (and any future video work) to FFmpeg or GStreamer in a separate process. LiveKit Egress uses GStreamer for encoding and headless Chrome for composite layouts ([LiveKit Egress](https://docs.livekit.io/home/egress/overview/)).

---

## 5. Architecture patterns used by real products

### 5.1 Evidence from primary sources

- **LiveKit (server + Agents).** The SFU is in Go. AI "agents" are **Python or Node** processes that register with the server and receive jobs; "each job runs in its own process"; servers report capacity for load balancing; a crashed agent is detected within about 15 s and replaced; deployments drain sessions ([agent lifecycle](https://docs.livekit.io/agents/server/lifecycle/), [livekit/agents](https://github.com/livekit/agents)). This is exactly the **Go media plane + Python ML worker** split. LiveKit's diarization doc says diarization is for **shared microphones**, because separate per-person tracks don't need it, and lists only provider-based diarization (no local option) ([diarization](https://docs.livekit.io/agents/models/stt/diarization/)). The Agents framework includes a pytest-based test framework.
- **Recall.ai (meeting bots).** Bots run headless Chromium. Raw video went over a local WebSocket to a Python encoder; profiling showed `memcpy` from WebSocket fragmentation and masking dominated CPU (1080p30 I420 is about 93 MB/s per stream). They replaced it with a shared-memory ring buffer in a Chromium fork: up to 50% less CPU and over $1M a year saved on AWS ([Recall.ai blog, 2024-10-23](https://www.recall.ai/blog/how-websockets-cost-us-1m-on-our-aws-bill)). For audio, Recall.ai delivers **per-participant 16 kHz mono s16le PCM over WebSocket**, tagged by participant and with absolute and relative timestamps, for Zoom, Teams and Meet, up to 16 concurrent loudest speakers ([Recall.ai separate audio](https://docs.recall.ai/docs/how-to-get-separate-audio-per-participant-realtime)). **Lesson:** WebSocket is fine for audio-scale bandwidth. Raw video between processes needs shared memory or must never leave the decoder process.
- **Vexa (OSS meeting bots, Apache-2.0, v0.12).** A gateway, meeting-api, agent-api and a "runtime" that starts each bot in its own container (Docker, process or Kubernetes Pod per dispatch). STT is faster-whisper behind an OpenAI-compatible API on a **separate GPU unit**. Redis is the bus and scheduler, Postgres holds metadata and S3 holds recordings. Speaker attribution leaves the speaker empty rather than guessing, which affects roughly 4–7% of rows under heavy crosstalk. WebSocket transcript streaming is still "planned"; transcripts are polled today ([Vexa](https://github.com/Vexa-ai/vexa)). Implementation languages were not stated on the page (TypeScript config is present; **not verified**).
- **Meetily (MIT, v0.5.0 pre-release).** A local desktop app (Tauri/Rust + Next.js) with whisper.cpp/Parakeet transcription. Not a server architecture, and only relevant if an on-device mode is ever wanted ([meetily](https://github.com/Zackriya-Solutions/meeting-minutes)).

### 5.2 Proposed architecture for meet-flow

```
                    ┌──────────────────────── Go: meet-flow gateway ────────────────────────┐
 clients ──WebRTC──▶│ ingest (Pion or LiveKit)  ─┐                                          │
 bots ──WebSocket──▶│ ingest (WS, PCM/Opus)     ─┼─▶ session/track registry ─▶ recorder ────┼──▶ S3 (Ogg/Opus per track)
                    │                            │        │                                  │
                    │                            └─▶ live fan-out ──gRPC bidi stream──┐      │
                    │  REST/gRPC API, auth, webhooks, transcript events (WS/SSE) ◀─┐  │      │
                    └──────────────────────────────────────────────────────────────┼──┼──────┘
                                                                                   │  ▼
                    ┌──────────── Python: ML workers (GPU pool) ────────────┐  results
                    │ live:  decode→resample 16k→VAD→streaming ASR          │──────┘
                    │        (+ streaming diarization only for mixed audio) │
                    │ batch: WhisperX-style ASR+alignment + pyannote /      │◀── durable queue
                    │        Nemotron diarization over the full recording   │    (job: meeting_id)
                    └───────────────────────────────────────────────────────┘
                                      │
                                 Postgres (meetings, tracks, segments, speakers, job state)
```

Key properties:

- **Ports and adapters.** `Transcriber` / `Diarizer` ports, with adapters for a self-hosted gRPC worker, AssemblyAI, Deepgram and pyannoteAI. In Go tests, a fake adapter replays fixture transcripts, so gateway coverage needs no GPU.
- **Live vs batch.** The live path is provisional and lossy-tolerant. The batch path reprocesses the stored recording and produces the final version. Version the transcripts (`provisional` → `final`) so clients can reconcile them.
- **Durable queue for batch jobs.** Use NATS JetStream, Redis Streams (as Vexa does) or Postgres-backed jobs. **Not evaluated in depth here; decide when you know the scale.** Live audio should **not** go through a queue: use gRPC streams with backpressure, and drop or degrade live output rather than queueing it.
- **Per-track first.** Transcribe each participant track separately and merge by timestamp. Run diarization only on tracks flagged as mixed (room microphones, phone dial-in, platforms without separate audio).
- **Testing strategy for strict coverage:**
  - Go: unit tests plus `-race`; integration tests with `go build -cover` / `GOCOVERDIR` that drive real WebRTC/WebSocket sessions with Pion clients in-process.
  - Python: pytest + coverage.py. Model calls go behind an interface, with a tiny deterministic fake for unit tests. A separate, non-gating (or nightly) **accuracy regression suite** measures WER and DER on fixture audio with thresholds.
  - Contract tests on the protobuf schema between the two sides.
  - Per-language coverage gates in pre-commit, pre-push and GitHub Actions. Two toolchains means two coverage reports; merge them only for display.

---

## 6. Recommendation, tradeoffs and what would change it

### Recommendation (provisional)

| Layer | Choice | Why |
|---|---|---|
| Gateway / orchestrator / API | **Go 1.27** | Goroutines for many streams, a non-moving concurrent GC, Pion/LiveKit, best-in-class binary-level coverage, fast CI |
| Real-time media | **LiveKit server** if you own the clients; **Pion** for a lean ingest-only gateway (WebSocket + WHIP) | Don't write an SFU yourself; LiveKit is Go + Apache-2.0 and adds egress and agents |
| ML workers | **Python 3.12/3.13** (GIL build), PyTorch | Where pyannote, NeMo, WhisperX and faster-whisper live. pyannote 4.x needs ≥ 3.11 |
| Live ASR | Start with **a managed API (AssemblyAI or Deepgram) behind a port**; self-host candidate: **Nemotron 3.5 ASR Streaming** or faster-whisper via WhisperLive | Ships fast; the self-host path stays open |
| Live diarization (mixed audio only) | Managed, or **Nemotron-3-Diarization** (8 speakers, streaming) | Streaming Sortformer v2's 4-speaker cap is too low for meetings |
| Batch (final) transcript | **WhisperX recipe** (faster-whisper + alignment + **pyannote community-1**), or Parakeet/Nemotron + Nemotron-3 diarization | Most accurate open option; pyannote has the most mature ecosystem |
| Internal transport | **gRPC bidi streaming** (live), **durable queue** (batch) | Backpressure, typed contracts, easy fakes |
| Storage | **Ogg/Opus per track in S3-compatible storage**, **Postgres** for metadata and segments | No re-encode; matches Vexa's proven layout |

### Tradeoffs accepted

- **Two languages and two toolchains:** two coverage gates and protobuf contracts to maintain. This is the price of using the ML ecosystem natively.
- **GPU operations** if you self-host: CUDA/cuDNN versions are pinned per library (faster-whisper needs CUDA 12 + cuDNN 9; WhisperX asks for the CUDA 12.8 toolkit).
- **Gated-model logistics** (pyannote via HF tokens) and **licence attribution** (CC-BY-4.0), plus a legal read of OpenMDW-1.1.
- **The live path is provisional by design.** Users see labels change when the batch pass finishes.

### What would change the recommendation

| If the PDF says… | Then |
|---|---|
| **Video is core** (recording, composites, screen share) | Adopt LiveKit + Egress (GStreamer/Chrome) rather than raw Pion. Budget for GStreamer/FFmpeg processes. Avoid moving raw frames over sockets (the Recall.ai lesson). Rust becomes more attractive for custom video processing. |
| **On-prem / air-gapped / no GPU** | Use **sherpa-onnx** (Apache-2.0, CPU/NPU, has Go bindings) or **whisper.cpp** (Go bindings, Vulkan/CPU) in-process or as a sidecar, plus pyannote on CPU for batch. Expect much lower throughput; benchmark before committing. A single-language **Go** design becomes plausible. |
| **Managed ASR is acceptable** | The Python tier may disappear at first: Go talks WebSocket to AssemblyAI or Deepgram directly. Add Python later only for the batch refinement pass, or not at all. |
| **Audio comes from Zoom/Meet/Teams** (not your own clients) | Buy capture (**Recall.ai**, or Zoom RTMS via Recall.ai ([Zoom blog](https://developers.zoom.us/blog/zoom-recall-ai-partnership/))) or build bots as in Vexa. The gateway then ingests per-participant WebSocket PCM, and WebRTC is not needed at all. |
| **Single shared room microphones** dominate | Diarization becomes the core problem: prioritise Nemotron-3-Diarization, Live-1 or pyannote precision-2, and an overlap-aware evaluation set. |
| **Massive concurrency / multi-tenant SaaS with hard isolation** | Elixir/BEAM's supervision model gains weight, but Go + Kubernetes pod-per-session (the Vexa/LiveKit style) is usually enough. |
| **Very low latency (< 300 ms) speaker-attributed captions** | Use per-track ASR with 80–160 ms chunks (Nemotron 3.5 streaming) and avoid diarization on the live path entirely. |

---

## 7. Open questions for the requirements PDF

1. **Audio source:** our own client apps (browser/mobile → WebRTC), bots in third-party platforms (Zoom/Meet/Teams), uploaded files, phone/SIP, or physical meeting-room devices?
2. **Per-participant tracks or mixed audio?** This decides whether diarization is core or an edge case.
3. **Real-time requirements:** live captions with speaker labels during the meeting (what latency?), or only a transcript after the meeting? Is a provisional-then-final transcript acceptable?
4. **Languages** (Portuguese? English? code-switching?). This rules models in or out (Parakeet v3 is European-only; Nemotron 3.5 lists 40 locales).
5. **Speaker count** per meeting (typical and maximum). Streaming Sortformer v2 caps at 4, Nemotron-3 and Live-1 at 8, AssemblyAI at 10.
6. **Speaker identification:** anonymous labels ("Speaker A") or real identities (voiceprints, matching to calendar or participant names)? The latter raises biometric and privacy issues.
7. **Deployment model:** our cloud, the customer's cloud, on-prem, air-gapped? GPU available? Data-residency or regulatory constraints (LGPD/GDPR, recording consent)?
8. **Build vs buy:** is sending audio to a third-party ASR vendor acceptable? What is the budget per meeting-hour?
9. **Scale:** concurrent meetings at peak, meeting length, retention period for recordings and transcripts.
10. **Video:** when and in what form (recording only, composites, screen-share OCR, live streaming out via RTMP/HLS)?
11. **Outputs and integrations:** API and webhook consumers, summarisation/LLM features, export formats (SRT/VTT/JSON), search.
12. **Accuracy targets:** acceptable WER and DER, and on which audio (headsets vs room microphones)? These targets define the regression-test thresholds.

---

## Verification log

**Fetched and read (primary sources):** pyannote-audio README, PyPI pyannote.audio, community-1 model card, Streaming Sortformer v2 card, Nemotron-3-Diarization card, Nemotron 3.5 ASR Streaming card, Parakeet TDT v3 card, WhisperX, faster-whisper, whisper.cpp, sherpa-onnx (+ diarization docs), diart, whisper_streaming, WhisperLive, pyannoteAI Live-1 blog, AssemblyAI streaming diarization blog, Deepgram diarization docs, LiveKit (server, agents, agent lifecycle, diarization, egress), Pion webrtc, pion/opus, hraban/opus, go-gst, webrtc-rs, str0m, mediasoup, ex_webrtc, membrane_core, Recall.ai blog + docs, Vexa, meetily, PyAV, Go GC guide, Go release history, Go build-cover, Python 3.14 What's New, cargo-llvm-cov, Mix.Tasks.Test, RFC 9725.

**From search snippets only, or not verified:**

- pyannoteAI pricing (€0.198/h).
- Nemotron "cache-aware up to 3x" efficiency claim (an NVIDIA claim, not used above).
- The Deepgram parameter conflict.
- Opus RTP 48 kHz (RFC 7587, from prior knowledge).
- gRPC docs (not fetched).
- gstreamer-rs (page blocked).
- Rust opus/rubato crates.
- Vexa's implementation languages.
- Python ML library support for free-threading.
- Full OpenMDW-1.1 licence terms.
- LiveKit Ingress RTMP/SRT/WHIP specifics.
- Whether sherpa-onnx diarization is streaming.

**Date inconsistencies noted:** the pyannoteAI Live-1 page metadata (2026-11-18) vs its body text ("launched in July 2026").
