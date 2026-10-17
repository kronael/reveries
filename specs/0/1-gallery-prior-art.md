---
status: reference
---

# Gallery prior art

## Problem

Reveries did not start from a blank page. Before any code was written, three
self-hosted galleries were compared against one requirement set — open source,
minimal UI, extensible, local AI — and HomeGallery was chosen as the base to
fork. Nothing else in the repository records that choice, so the reason
Reveries is a HomeGallery fork rather than an Immich deployment lives only
here.

## Approach

The body below is the sweep as it was written, before the first Reveries
commit (2026-07-30). It is preserved rather than rewritten: its star counts,
line counts and effort estimates are a dated snapshot, and rewriting them
would destroy the evidence the decision was made on. They have since moved —
USELESS.md re-measured Immich at 109.8k stars on 2026-08-05 against the 91k
recorded here. Read the numbers as "what was true when the choice was made",
not as current fact.

Its bullet-and-table shape is also the original's, not the flowing prose the
other specs use, and is kept for the same reason.

Four threads run through it, and each one landed somewhere:

- **The base.** HomeGallery won on codebase size (~48k LOC), MIT licence, and
  a first-class plugin system. That decision holds; the fork is attribution-
  preserving and the file-based, database-free storage is still the one place
  the Immich comparison favours Reveries (USELESS.md §1, §5).
- **The plugin system.** The three extension types documented below —
  extractor, database mapper, query — are what the semantic search plugin was
  built on. Reveries runs plugins as separate HTTP services (ARCHITECTURE.md,
  Extension model).
- **The parity effort estimate.** "CLIP integration, 2-3 weeks" became
  `inference-api/`, a standalone Python service rather than the forked
  `api-server` sketched here, and SigLIP rather than CLIP. Face clustering and
  OCR were never built.
- **Captions and narrative.** The design in the last section is the earliest
  form of the captioning ARCHITECTURE.md leaves out. It is parked, not rejected.

USELESS.md is the counter-case to this document: the same three projects,
re-measured a week into the fork, arguing the choice is worth revisiting.

## Requirements
- Open-source, free
- Nice, minimal UI
- Extensible
- AI features (face recognition, object detection, semantic search)

## Top Candidates

### 1. Immich
- **Repo**: https://github.com/immich-app/immich
- **Stars**: ~91k
- **License**: AGPL-3.0
- **Stack**: TypeScript/NestJS (server), Svelte (web), Dart (mobile), Python/FastAPI (ML)
- **AI Features**: Face recognition, CLIP semantic search, OCR, object
  detection, duplicate detection
- **Pros**: Most polished, very active development, mobile apps, community energy
- **Cons**: Larger codebase, AGPL license, occasional breaking updates

### 2. HomeGallery
- **Repo**: https://github.com/xemle/home-gallery
- **Stars**: ~1.5k
- **License**: MIT
- **Stack**: TypeScript, Node.js, React
- **AI Features**: Similarity search, face detection, object recognition (via external API)
- **Pros**: Minimal, no database required, file-based, MIT license, first-class plugin system
- **Cons**: Smaller community, fewer features, ML offloaded to api.home-gallery.org

### 3. PhotoPrism
- **Repo**: https://github.com/photoprism/photoprism
- **Stars**: ~36k
- **License**: AGPL-3.0
- **Stack**: Go (backend), Vue 3 + Vuetify (frontend)
- **AI Features**: TensorFlow, Ollama, OpenAI integration, face recognition, NSFW detection
- **Pros**: Mature, stable, excellent vision engine registry, YAML-driven config
- **Cons**: Slower development, reluctant to accept contributions, GORM v1

## Community Consensus (HN 2025)
- Immich is the favorite for features and polish
- HomeGallery for minimal setups
- PhotoPrism for stability

---

## Extensibility Analysis

### Codebase Size Comparison

| Project | Backend LOC | Frontend LOC | ML LOC | Total |
|---------|-------------|--------------|--------|-------|
| Immich | ~83k (TS) | ~20k (Svelte) + 140k (Dart mobile) | ~2.3k (Python) | ~245k |
| HomeGallery | ~40k (TS) | ~8k (React) | External API | ~48k |
| PhotoPrism | ~70k (Go) | ~15k (Vue) | Bundled TF | ~85k |

### Extensibility Scores

| Criteria | Immich | HomeGallery | PhotoPrism |
|----------|--------|-------------|------------|
| Code Organization | 9/10 | 8/10 | 8/10 |
| Plugin/Extension System | 5/10 (emerging) | **9/10** (first-class) | 7/10 (vision registry) |
| API Design | 9/10 (OpenAPI) | 7/10 (type-driven) | 8/10 (Swagger) |
| ML/AI Integration | 8/10 | 6/10 (external) | **9/10** |
| Documentation | 7/10 | 6/10 | **9/10** |
| Test Infrastructure | 8/10 | 7/10 | 8/10 |
| **Overall Extensibility** | **8/10** | **7/10** | **8.5/10** (AI), 6.5/10 (general) |

---

## AI Features Deep Dive

### Immich AI Features
- **CLIP embeddings**: Visual + textual semantic search
- **Face recognition**: Detection + recognition with clustering
- **OCR**: English, Chinese (Simplified/Traditional), Japanese
- **Duplicate detection**: Visual similarity matching
- **Hardware**: CPU, CUDA, OpenVINO, RKNN, ROCm
- **Models**: All ONNX format (hardware-agnostic)

**Architecture**: Separate Python/FastAPI service communicates with NestJS
server via HTTP. Job queue (BullMQ) orchestrates ML tasks with 75+ job types.

### HomeGallery AI Features
- **Face detection**: FaceAPI.js (browser-side)
- **Similarity search**: Cosine similarity on embeddings
- **Object detection**: COCO-SSD via api.home-gallery.org
- **Embeddings**: MobileNet v1 via external API

**Architecture**: ML offloaded to public API (api.home-gallery.org). Local
processing via TensorFlow.js optional. Plugin system allows custom extractors.

### PhotoPrism AI Features
- **TensorFlow**: Nasnet labels, NSFW, FaceNet embeddings
- **Ollama**: Local LLMs (gemma3, qwen2.5vl, llama3.2-vision)
- **OpenAI**: GPT-5 vision for captions
- **Face detection**: Pigo (CPU) + ONNX SCRFD
- **Run modes**: auto, manual, on-index, on-demand, on-schedule

**Architecture**: Vision engine registry pattern with pluggable backends.
Config-driven via `vision.yml`. TensorFlow C bindings bundled.

---

## Recommendation: Easiest to Extend

### WINNER: HomeGallery (for simplicity + plugin system)

**Why HomeGallery is easiest:**
1. **First-class plugin system** with 3 extension types (Extractor, Database Mapper, Query)
2. **Smallest codebase** (~48k LOC vs 85k-245k)
3. **MIT license** (vs AGPL)
4. **Pure TypeScript** (no Go, no Dart, no Python)
5. **Plugin templates ready** (`npm run create -- --name my-plugin`)
6. **No database required** (file-based storage)

**Time to add a feature:**
- Query plugin: ~100 LOC, 1-2 hours
- Extractor plugin: ~200-400 LOC, 2-4 hours
- Full AI feature: 1-2 days

**Caveat**: ML is offloaded to external API. For local-only ML, need to fork
api-server or add extractors calling local models.

---

### RUNNER-UP: PhotoPrism (for AI extensibility)

**Why PhotoPrism for AI work:**
1. **Vision engine registry** - clean plugin pattern for inference backends
2. **Multiple engines supported** - TensorFlow, Ollama, OpenAI already integrated
3. **Excellent documentation** - CODEMAP.md (270 lines), AGENTS.md (445 lines)
4. **YAML-driven config** - no recompile for new models
5. **Reference implementations** - OpenAI (~660 LOC) and Ollama (~890 LOC) as templates

**Time to add a feature:**
- New TensorFlow model: 2-4 hours
- New cloud API engine: 8-16 hours
- New face detector: 24-40 hours

**Caveat**: Go required. GORM v1 is aging. No dynamic plugin loading.

---

### THIRD: Immich (for production + features)

**Why Immich last for extension ease:**
1. **Largest codebase** - 245k+ LOC across 4 languages
2. **Mobile client complexity** - 140k LOC Flutter/Dart
3. **Plugin system nascent** - only 2 trigger types (AssetCreate, PersonRecognized)
4. **Feature freezes** - some areas blocked for contributions

**But best if you need:**
- Production-ready system with mobile apps
- Active community and fast development
- Polished user experience out of the box

**Time to add a feature:**
- Threshold/parameter change: 1-3 days
- New ML model: 1-2 weeks
- Cross-platform feature: 2-4 weeks

---

## Final Verdict

| Goal | Choose |
|------|--------|
| **Quickest to extend** | HomeGallery |
| **Best for AI/ML work** | PhotoPrism |
| **Best production system** | Immich |
| **MIT license** | HomeGallery |
| **Smallest learning curve** | HomeGallery |
| **Most mature AI integration** | PhotoPrism |
| **Best mobile experience** | Immich |

**The choice**: **HomeGallery**, to prototype quickly with minimal overhead.
Its plugin system is well-designed and the codebase is manageable. For
sophisticated AI features, and accepting Go, **PhotoPrism** has the best AI
architecture.

---

## HomeGallery Plugins

### Existing Third-Party Plugins: **NONE**

The plugin system is new (experimental, API v0.9) and no community plugins
exist yet. All search results point only to the main repo.

### Built-in Plugin Templates

Located in `packages/plugin/templates/`:
- `vanilla/` - Plain JavaScript
- `typescript/` - Full TypeScript with build
- `single/` - Single-file plugin

### Plugin Extension Types (from `pluginSchemas.ts`)

```typescript
// 1. Extractor - process media during indexing
ExtractorSchema = {
  name: string,           // required
  phase: 'meta'|'raw'|'file',  // when to run
  create: Function,       // returns Transform stream
  tearDown?: Function     // cleanup
}

// 2. Database Mapper - transform extracted data
DatabaseSchema = {
  name: string,
  order?: number,         // execution order
  mapEntry: Function      // transform entry
}

// 3. Query - extend search capabilities
QuerySchema = {
  name: string,
  order?: number,
  textFn?: Function,      // text search function
  transformRules?: Array, // AST transforms
  queryHandler?: Function // custom query handler
}
```

### Create a Plugin

```bash
cd home-gallery
npm run create -- --name my-plugin --modules extractor,database,query
```

---

## HomeGallery Feature Gap Analysis

### Current AI Stack (api-server)
- **Embeddings**: MobileNet v1 (1024-dim vectors) - visual similarity only
- **Object detection**: COCO-SSD (80 classes)
- **Face detection**: FaceAPI.js (detection + age/gender/expression)
- **Backend**: TensorFlow.js (node/wasm/cpu)

### Missing vs Immich

| Feature | HomeGallery | Immich | Gap |
|---------|-------------|--------|-----|
| Text-to-image search | **No** | CLIP | Need CLIP |
| Visual similarity | MobileNet | CLIP | Upgrade to CLIP |
| Face clustering | **No** | Yes | Need clustering |
| OCR | **No** | Yes | Need OCR |
| Auto-captioning | **No** | No | Both lack |
| Local ML | External API only | Built-in | Need local option |
| Hardware accel | CPU/WASM only | CUDA/OpenVINO/ROCm | Need GPU support |

---

## Effort to Reach Immich Parity (Minimal Approach)

### Phase 1: CLIP Integration (Core Feature)
**Goal**: Text-to-image + better similarity search

**What to build**:
1. **CLIP Extractor Plugin** (~400 LOC)
   - Call local CLIP model (via ONNX or Python subprocess)
   - Store text+image embeddings in entry metadata

2. **CLIP Query Plugin** (~200 LOC)
   - `text:sunset beach` → encode text → cosine similarity
   - Replace MobileNet similarity with CLIP similarity

3. **Local API Server** (~500 LOC)
   - Fork `api-server`, replace MobileNet with CLIP
   - Add `/text-embed` endpoint for text queries

**Models**:
- `clip-vit-base-patch32` (ONNX, ~350MB)
- Or `MobileCLIP` for smaller footprint (~100MB)

**Effort**: 2-3 weeks for working prototype

### Phase 2: Face Clustering
**What to build**:
1. Store face embeddings (already done via FaceAPI)
2. Add clustering algorithm (DBSCAN or Chinese Whispers)
3. UI for grouping/naming people

**Effort**: 1-2 weeks

### Phase 3: OCR (Optional)
**What to build**:
1. OCR Extractor Plugin (Tesseract.js or PaddleOCR)
2. Store text in entry metadata
3. Make searchable via existing text search

**Effort**: 1 week

### Total Effort Estimate

| Phase | Feature | Effort | Complexity |
|-------|---------|--------|------------|
| 1 | CLIP text-to-image | 2-3 weeks | Medium |
| 2 | Face clustering | 1-2 weeks | Medium |
| 3 | OCR | 1 week | Low |
| **Total** | **Core parity** | **4-6 weeks** | |

### What You Keep (Minimality)
- No mobile app (web-only)
- No database (file-based)
- MIT license
- ~50k LOC (vs Immich 245k)
- Single language (TypeScript)
- Plugin architecture (extensible)

### What You Sacrifice
- No mobile auto-upload
- Smaller community
- Less polished UI
- Manual deployment of local ML

---

## CLIP Complete Replacement

### Can MobileNet be Fully Replaced? **YES**

**Changes needed** (~150 LOC, all in `api-server`):

| File | Action |
|------|--------|
| `src/tensorflow/models/clip.js` | NEW - CLIP loader |
| `src/tensorflow/index.js` | Change 3 imports |
| `src/model-config.js` | Add CLIP config |
| `src/routes.js` | Update model name |
| `package.json` | Swap dependencies |

**Embedding flow stays identical:**
```
Image → /embeddings → Model → Float[] → Storage → Query
```

**Dimension change:**
- MobileNet: 1024-dim
- CLIP ViT-B/32: 512-dim
- `browserEncoder()` handles any size (model-agnostic)

**After swap:** Must re-index all images.

### CLIP Library Options

| Library | Pros | Cons |
|---------|------|------|
| `@xenova/transformers` | Pure JS, easy | Slower |
| `onnxruntime-node` | Fast, ONNX | Setup complexity |
| Python subprocess | Full PyTorch CLIP | External process |

---

## UI Innovation Assessment

### Stack
- React + TypeScript
- Tailwind CSS v4 (utility classes + CSS vars)
- Zustand (state management)
- Vite (build)
- 42+ components

### Customization Difficulty: **MEDIUM**

**Easy:**
- Theme colors (`App.css` CSS variables)
- Add pages (`AppRoutes.tsx`)
- Toolbar buttons (`ViewNavBar.tsx`)
- Feature flags (`AppConfig.ts`)

**Medium:**
- Grid layouts (custom fluent algorithm)
- New media viewers
- Custom dialogs

**Hard:**
- Data model changes (`Entry` type pervasive)
- State management replacement
- Offline-first features

**No design system** - opportunity to build one.

---

## Captions + Narrative System

### Current State
- Captions **read-only** from EXIF `ImageDescription`
- **No edit UI** (only tags editable)
- **No narrative concept** (only auto-grouping RAW+JPG)

### Implementation: AI Captions with Narrative

**1. Narrative Storage** (add to `gallery.config.yml`):
```yaml
narratives:
  - dateRange: "2024-06-01/2024-06-15"
    title: "Summer Road Trip"
    context: "Two-week journey along California coast"
  - dateRange: "2024-12-24/2024-12-26"
    title: "Christmas 2024"
    context: "Family gathering at grandma's house"
```

**2. Database Mapper Plugin:**
```typescript
// plugins/narrative-caption/index.ts
export default {
  name: 'narrative-caption',
  order: 100,  // After IPTC mapper

  mapEntry: async (entry, media, config) => {
    if (media.description) return media  // Keep existing

    const narrative = findNarrative(media.date, config.narratives)
    const neighbors = getTemporalNeighbors(entry, 5)

    const caption = await llm.complete(`
      Album: ${narrative?.title || 'Unknown'}
      Context: ${narrative?.context || ''}

      Previous captions:
      ${neighbors.map(n => `- ${n.description}`).join('\n')}

      This photo:
      - Objects: ${media.objects?.map(o => o.class).join(', ')}
      - Faces: ${media.faces?.length || 0} people
      - Location: ${media.city}, ${media.country}
      - Date: ${media.date}

      Write a 1-2 sentence caption continuing the narrative:
    `)

    return { ...media, description: caption }
  }
}
```

**3. Caption Editor UI** (add to `Details.tsx`):
```tsx
const [editing, setEditing] = useState(false)
const [caption, setCaption] = useState(entry.description)

const saveCaption = async () => {
  await api.postEvent({
    type: 'setDescription',
    id: entry.id,
    value: caption
  })
  setEditing(false)
}
```

**4. Events System Extension** (`apply-events.ts`):
```typescript
case 'setDescription':
  data.description = action.value
  changed = true
  break
```

---

## Complete Feature Roadmap

| Feature | Effort | Files | Complexity |
|---------|--------|-------|------------|
| CLIP replacement | 1 week | 5 | Low |
| Text-to-image search | 1 week | 3 | Medium |
| AI captions (basic) | 1 week | 2 | Medium |
| Narrative extension | 2 weeks | 4 | Medium |
| Caption editor UI | 3 days | 3 | Low |
| UI design system | 2 weeks | 10+ | Medium |
| **Total** | **7-8 weeks** | | |
