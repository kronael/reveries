# Reveries — Brand Guidelines

## Name

**Reveries** /ˈrevəriz/

> *reverie* (n.) — a state of dreamy meditation or musing; lost pleasantly in thought

## Tagline

**"Memories in motion"**

Alternative taglines:
- "Where memories flow"
- "Your photos, dreaming"
- "Fluid memories"

## Philosophy

Memories are not files in folders. They surface unexpectedly, triggered by a scent, a word, a feeling. Reveries treats photos the same way.

### Core Principles

1. **Flow over structure** — No rigid albums. Memories surface naturally.
2. **Disappearing interface** — The UI gets out of the way. Only moments remain.
3. **Semantic over syntactic** — Search by meaning, not filenames.
4. **Minimal by design** — Every element earns its place.
5. **Non-intrusive** — Runs quietly. Your data stays yours.

## Origin

Reveries is a fork of [HomeGallery](https://github.com/xemle/home-gallery) by Sebastian Felis ([@xemle](https://github.com/xemle)).

We honor the original work while pivoting toward:
- Radical minimalism in interface design
- Full AI-powered semantic search (SigLIP)
- Text-to-image discovery
- Fluid, memory-like browsing experience

## Voice & Tone

- **Calm** — No urgency, no notifications, no noise
- **Poetic** — Moments, not megapixels
- **Honest** — Open source, self-hosted, yours
- **Thoughtful** — Technology that respects attention

### Do

- "Your photos surface like memories do"
- "Search like you remember"
- "No folders. No friction. Just flow."

### Don't

- "Powerful photo management solution"
- "Organize your library"
- "Never lose a photo again"

## Visual Identity

### Colors

```
Background:    #0a0a0a (near black)
Surface:       #141414 (soft dark)
Text:          #e5e5e5 (soft white)
Accent:        #a3a3a3 (muted gray)
Focus:         #fafafa (bright white, sparingly)
```

### Typography

- **Primary**: Inter or system sans-serif
- **Display**: Light weight (300)
- **Body**: Regular weight (400)
- **No bold** — emphasis through space, not weight

### Design Principles

1. **Generous whitespace** — Let photos breathe
2. **No borders** — Separation through space
3. **Subtle transitions** — Fade, don't snap
4. **Photography first** — UI elements recede
5. **Dark by default** — Photos pop against darkness

### UI Elements

- No visible buttons when not needed
- Controls appear on hover/focus
- Search is always accessible (single keystroke)
- Grid adapts to content, not fixed columns
- Infinite scroll with temporal anchors

## Technical Identity

### Stack

- Go (gallery backend and CLI target)
- React + Tailwind (webapp, retained)
- Python + FastAPI (standalone local ML service)
- TypeScript packages (frozen migration oracle)
- SigLIP (semantic embeddings)
- File-based storage (no database)

### API Model

```
siglip (image/text embeddings)
├── 768-dim vectors (base)
└── 1024-dim vectors (large)
```

## Social

### X/Twitter Post Template

```
Reveries — memories in motion.

A fork of @xemle's HomeGallery.
Stripped to essentials. Powered by AI.

Search like you remember:
"birthday at mom's house"
"foggy morning walk"

No tags. No folders. Just flow.

Open source. Self-hosted. Fluid.
```

### Thread Opener

```
Photos aren't files.
They're fragments of who we were.

So why do we organize them like spreadsheets?

Introducing Reveries — a photo gallery that thinks like memory.

Forked from @xemle's brilliant HomeGallery.
Rebuilt around one idea: flow.
```

## Domain Candidates

| Domain | Priority |
|--------|----------|
| reveries.gallery | 1st choice |
| reveries.app | 2nd choice |
| getreveries.com | 3rd choice |
| reveries.photos | 4th choice |

## Attribution

Always credit the original:

> Built on [HomeGallery](https://github.com/xemle/home-gallery) by Sebastian Felis

## License

MIT — Same as original HomeGallery.
