---
name: solennix-video-creator
description: "Trigger: solennix video, reels, tiktok, youtube shorts, product tutorial, viral video, b-roll, video assets. Create viral short-form and long-form Solennix videos with Remotion, brand rules, and free/AI asset workflows."
license: Apache-2.0
metadata:
  tags: solennix, remotion, video, marketing, tutorial
  version: "2.0"
---

## Overview

Solennix uses Remotion to generate professional videos and GIFs for tutorials and marketing campaigns. The video project lives in the `/remotion` directory at the repo root (`package.json` name: `solennix-video`).

For generic Remotion know-how (captions, ffmpeg, audio, animations, etc.), load the `remotion-best-practices` skill — this skill only covers Solennix-specific project layout and commands.

## Decision Gates (Load Only What You Need)

| Goal / Format | Load First |
| :--- | :--- |
| **Short-form viral (Reels / TikTok / Shorts 9:16)** | [`references/viral-short-form-playbook.md`](./references/viral-short-form-playbook.md) |
| **Long-form tutorials (YouTube / Walkthroughs 16:9)** | [`references/long-form-tutorial-playbook.md`](./references/long-form-tutorial-playbook.md) |
| **Free stock assets, SFX, mockups & external video skills** | [`references/free-assets-and-skills.md`](./references/free-assets-and-skills.md) |
| **Remotion code, transitions, captions, FFmpeg** | `.agents/skills/remotion-best-practices/SKILL.md` |
| **AI B-roll, voiceover (TTS), music, or video editing** | `gemini-omni-flash-api` / `gemini-api-cli` |

## Brand & Compliance Guardrails

- **Canonical sources**: `PRODUCT.md` and `docs/Marketing/campaigns/acquisition-2026/07-creative-system.md`.
- **Palette**: Navy (`#1B2A4A`, `#0F1A2E`), Cream (`#F5F0E8`), Gold (`#C4A265`) as restrained accent only. Never use neon cyan/purple SaaS gradients or decorative glassmorphism.
- **Real UI & privacy**: Show only verified shipped UI with realistic demo data — never real client PII (`test@test.com` is also banned) and never fake urgency or discount claims.
- **Safe zones & mute-first**: Always include burned-in dynamic captions or readable callouts inside platform safe zones; deliver captioned + clean masters when producing campaign assets.

## Project Structure

- `remotion/src/Root.tsx`: Registration of all compositions.
- `remotion/src/tutorials/`: High-resolution (1920x1080) walkthroughs.
- `remotion/src/social/`: Strategic formats for Instagram/TikTok (Reels 9:16, Feed 1:1).
- `remotion/src/marketing/`: Marketing-specific scenes.
- `remotion/src/schema.ts`: Zod schemas for parameterizable videos.
- `remotion/src/styles/`: Shared colors and typography (matching the Solennix brand).
- `remotion/public/`: Static assets.

## How to Create a New Video

1. **Define the Props**: Add a new Zod schema to `remotion/src/schema.ts`.
2. **Create the Component**: Add a new React component in `remotion/src/tutorials/`, `social/`, or `marketing/`.
3. **Register the Composition**: Open `remotion/src/Root.tsx` and add a `<Composition />` with your component, schema, and default props.
4. **Refine Design**: Use the studio to preview changes in real-time.

## Commands

Always run these from the `/remotion` directory:

- `npm run studio`: Open the visual editor (best for development).
- `npm run render`: Render the main client tutorial.
- `npm run render:<name>`: Render specific compositions (check `package.json`).

## Best Practices

- **Brand alignment**: Use the colors and typography from `remotion/src/styles/` and follow `PRODUCT.md` (canonical design source). Gold `#C4A265` and navy `#1B2A4A` used with intention.
- **Transitions**: Use `@remotion/transitions` for smooth scene changes.
- **GIFs**: For docs, render smaller sequences with `render:gif` scripts if available.
