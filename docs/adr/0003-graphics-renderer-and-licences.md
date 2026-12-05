# 0003: Motion graphics from HTML templates; licence-safe building blocks

- Status: accepted for Phase 2–3 (2026-12-06); to be validated by a spike before Phase 2 work starts.

## Context

The premium look (cards, charts, animated captions, giant words) needs a motion-graphics renderer. The same templates should preview live in the editor UI and render identically for export. Several popular options have licences that hurt an open-core business.

## Decision

- **Templates:** HTML/CSS/JS in TypeScript, using the **HyperFrames seek protocol** (Apache-2.0): each frame's time is frame ÷ fps and the page is seeked, never played live, so renders are deterministic.
  - Step 1: run the HyperFrames CLI as a subprocess, producing ProRes 4444 / WebM alpha layers.
  - Step 2: a native Go capture loop (chromedp, MIT) with the same protocol, which removes the Node dependency.
- **Matting:** MediaPipe selfie segmenter (Apache-2.0) for fast analysis; MODNet (Apache-2.0, code and models) for final soft-edge masks; BiRefNet (MIT) as a slow HQ mode. All via ONNX Runtime in a `cutline-vision` sidecar, which keeps cgo out of the main binary.
- **Avoid:**
  - **Remotion** (source-available; video editors fall under its paid "Automators" licence)
  - **Robust Video Matting** (GPL-3.0)
  - **OpenChatCut code** (AGPL-3.0; ideas only)
  - **MatAnyone** (custom licence)

## Consequences

- The UI and the renderer share templates: what you see is what you export.
- Rendering on macOS falls back to one screenshot per frame (BeginFrame is Linux-only), which is slower. Mitigations: render only seconds that have graphics; parallel workers.
- Before shipping, confirm the official MediaPipe model card licence.
