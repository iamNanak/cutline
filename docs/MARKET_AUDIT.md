# Market and open-source audit: AI short-form video editors

Researched 2026-12-06. Most product facts are **vendor claims** (V); a few come from third-party write-ups (3P). Nothing here was hands-on tested except OrionEdits' website and installer script, and MakeMyClip's source code.

## 1. In one paragraph

The market splits in two. **Local tools** (OrionEdits, MakeMyClip, Kinocut, FableCut) keep footage on your computer and need no credits. Apart from OrionEdits, they look plain. **Cloud tools** (ChatCut, Opus Clip, Submagic, Captions, Descript, CapCut, Vyra, Revid) look polished, but bill by credits and upload your footage. Our opening is **local + premium + honest about quality**: a premium look on your own machine, plus a quality score on every edit and styles you can open and change.

## 2. Products

| Product | Where | Agent / MCP | Price | Standout (V unless marked) |
|---|---|---|---|---|
| OrionEdits | Local (macOS/Windows app, ~330 MB) | Local MCP + 9 style skills + `look` tool | $99 public / $29 seen in the account page, lifetime; no trial, no refunds | Text behind the head, motion graphics, SFX on beats, camera moves, creator-style cloning from 5 reels |
| Kino (kino.ai) | Desktop app | Local MCP; Claude Code/Codex run inside it | Free tier with weekly MCP cap, then paid / seats | Review links whose comments go to the agent; search by speech and what's on screen; raw camera files; Remotion templates (V/3P) |
| Kinocut (formerly mcp-video) | Local, Apache-2.0 | 208 MCP tools, 178 CLI commands | Free | One-call shorts; quality checks before you see the cut; "Video Receipts"; never overwrites inputs; center-crop reframe only |
| FableCut | Browser, `npx`, MIT | MCP + REST | Free | One `project.json` edited by person and agent live; snapshot before every agent edit; background removal; ~25 keyframable properties; one developer |
| ChatCut | Cloud + desktop | Plugins for Codex, Claude Code, Cursor and more | Free (20 credits), $25–$450/mo | 100+ skills; recreate a reference video's style; Seedance/Kling/Nano Banana; voice clones; XML export |
| Opus Clip | Cloud | Hosted MCP, 27 tools | Free / $15 / $29 / Business | Best-moment scoring; subject-tracking reframe; brand templates; scheduling |
| Submagic | Cloud | API on Pro+ | ~$12–69/mo | Caption templates, Magic Clips, AI hooks, eye contact, stock b-roll, publishing |
| Captions / Mirage | Cloud, iOS first | — | ~$10–70/mo credits | AI Edit, chat to edit, avatars, eye contact, dubbing |
| Descript | Cloud + desktop | API, reportedly MCP | $16–50/mo + AI credits | Underlord agent, filler removal, Overdub voice, Studio Sound |
| CapCut | Cloud + desktop | — | Pro ~$20/mo, Ultra $79 | Seedance generation, avatars, camera tracking, huge template library |
| Vyra (YC F26) | Cloud | MCP | $24 bring-your-own-AI / $54 | Style from a reference video, cuts on the beat, footage search |
| Cut Express | Cloud, ≤ 2K | MCP + API | ? | Chat to MP4 with an editable JSON timeline |
| Revid | Cloud | — | $39/mo+ | Remix from 3M+ viral videos, link/script to video, avatars |
| MakeMyClip Editor | Local, MIT | 8 MCP tools (verb-based), skill, CLI, browser UI | Free | Timeline + op-log undo, edit by transcript, cut check, export to Final Cut / Resolve / Premiere (verified in code) |

## 3. Gaps (our differentiators)

1. **Local and premium together**: only OrionEdits tries, and it's closed.
2. **A taste check**: Kinocut only checks technical faults. Nobody scores the hook, caption readability, face coverage or beat sync.
3. **Style cloning you can see**: everyone claims it as a black box. Nobody shows an editable profile or a closeness score.
4. **Real reframe on local tools**: the local tools only crop the centre.
5. **Reproducibility**: only Kinocut keeps receipts and only FableCut snapshots. Nobody guarantees the same edit re-renders identically.
6. **Rights-safe assets**: licences for AI music, SFX and b-roll are barely addressed.
7. **Feedback from results**: nobody feeds view and retention numbers into the next edit.

## 4. Open-source building blocks

| Project | Licence | Use for us |
|---|---|---|
| MakeMyClip/editor | MIT | Design reference: verb-based MCP, timeline + op log, compiler tests, FCPXML |
| HyperFrames (HeyGen) | Apache-2.0 (Studio is paid) | **The graphics renderer**: deterministic "seek each frame" protocol, see-through ProRes/WebM output, CLI usable as a sidecar. BeginFrame is Linux-only; Mac falls back to screenshots |
| OpenChatCut | **AGPL-3.0** | Ideas only (track roles, sparse keyframes, reframe curve, MediaPipe safe zones). Never copy its code |
| Remotion | Source-available, company licence; editors count as "Automators" | Avoid |
| OpenCut | MIT | Rewrite is only scaffolding; the classic version is archived. Ideas only |
| Motion Canvas / Revideo | MIT | Canvas-based; ideas for animation APIs |
| auto-editor | Unlicense | Silence-cut heuristics; subprocess option |
| MediaPipe selfie segmenter | Apache-2.0 (confirm the official model card) | Fast low-res person mask, safe zones |
| MODNet | Apache-2.0 (code and models) | Final soft-edge person matte |
| BiRefNet | MIT | High-quality offline matte mode |
| SAM 2 | Apache-2.0 | Heavy video object tracking (later) |
| Robust Video Matting | **GPL-3.0** | Avoid |
| MatAnyone | Custom NTU licence | Avoid |
| whisper.cpp + Go bindings | MIT | Transcription |
| modelcontextprotocol/go-sdk | MIT → Apache-2.0, v1.9 | MCP server in Go |
| chromedp | MIT | Native Go Chrome driver for the graphics loop |
| onnxruntime_go | MIT | Running ONNX models from Go (cgo; Apple-Silicon acceleration not verified) |

## Sources

- OrionEdits: orionedits.com (landing, /mcp, /desktop, /refund, /account), `install-mcp.sh`, `latest-mcp.json`
- MakeMyClip: https://github.com/MakeMyClip/editor
- Kino: https://kino.ai/pricing · https://explainx.ai/blog/kino-ai-video-editor-claude-code-codex-agents-shared-timeline-review-links-plugin-2026
- Kinocut: https://github.com/KyaniteLabs/kinocut · https://kyanitelabs.github.io/mcp-video/
- FableCut: https://www.promptquorum.com/power-local-llm/fablecut-review · https://alternativeto.net/software/fablecut/about/
- ChatCut: https://chatcut.io · https://chatcut.io/docs/plans-and-credits
- Opus Clip: https://www.opus.pro/blog/claude-video-editing-mcp · https://www.opus.pro/blog/best-mcp-servers-for-video
- Submagic: https://www.submagic.co/pricing
- Captions: https://captions.ai/help/docs/subscriptions
- Descript: https://descript.com/pricing
- CapCut: https://capcut.com/pricing
- Vyra: https://www.usevyra.com/mcp · https://fondo.com/blog/vyra-conversational-shortform-video-editor
- Cut Express: https://cut.express/
- Revid: https://www.revid.ai/mcp · https://revid.ai/pricing
- VEED overview: https://www.veed.io/learn/claude-video-editing
- OpenChatCut: https://github.com/0xsline/OpenChatCut
- HyperFrames: https://github.com/heygen-com/hyperframes
- Remotion licence: https://www.remotion.dev/docs/license/faq
- OpenCut: https://github.com/OpenCut-app/OpenCut
- Motion Canvas: https://github.com/motion-canvas/motion-canvas · Revideo: https://github.com/midrender/revideo
- auto-editor: https://github.com/WyattBlue/auto-editor
- MediaPipe segmenter: https://ai.google.dev/mediapipe/solutions/vision/image_segmenter
- MODNet: https://github.com/ZHKKKe/MODNet · BiRefNet: https://github.com/ZhengPeng7/BiRefNet · RVM: https://github.com/PeterL1n/RobustVideoMatting · SAM 2: https://github.com/facebookresearch/sam2
- Go MCP SDK: https://github.com/modelcontextprotocol/go-sdk · chromedp: https://github.com/chromedp/chromedp · onnxruntime_go: https://github.com/yalue/onnxruntime_go
- Text behind a speaker in practice: https://web.dev/case-studies/bilibili-web-ai-improvements

## 5. Our premium feature catalogue (free core vs Pro)

| Area | Free core (open source) | Pro (paid packs) |
|---|---|---|
| Editing smarts | Cut pauses, retakes, edit by transcript, basic filler removal | Best-moment finder, hook builder (rewrite and reorder the first 3 s), virality checklist score |
| Captions | Plain word or phrase captions | Animated styles (karaoke, pop, emphasis, emoji); safe zones that avoid the face and platform UI |
| Motion graphics | — | HTML template packs: cards, charts, lists, lower thirds, name tags, progress bars |
| Text behind the speaker | — | Person matting, "word behind you" in every style |
| Camera | Centre 9:16 crop | Face-tracking reframe, punch-ins on emphasis words, beat shakes |
| Sound | Loudness to −14 LUFS | Licensed SFX + music library, SFX on cuts and text, music lowered under speech, voice clean-up |
| Styles | 1 starter style | 10+ styles, brand kits (fonts, colours, logo) |
| Style cloning | — | Editable Style Profile from user-supplied references, with a similarity score |
| B-roll | Place your own by hand | Auto-match your b-roll to spoken words; stock / AI b-roll later (cloud) |
| Quality | Tech checks (black frames, silence, loudness, clipped words) | Taste review: scored checklist + stills, auto-fix loop |
| Output | MP4, SRT | Platform presets, FCPXML / Premiere XML, batch shorts, thumbnails |
| Agent | MCP + CLI | Built-in chat (your own key), saved recipes |
| Cloud (later) | — | Cloud render, team review links, scheduling, results feedback |

**How each gap in section 3 maps to the product:** 1 → Phase 3 premium look; 2 → `review` module; 3 → Style Profile (Phase 5); 4 → face-tracking reframe (Phase 3); 5 → render receipts (Phase 1); 6 → licence per asset + export report (Phase 3/6); 7 → cloud phase.
