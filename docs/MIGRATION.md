# Add SigLIP embeddings to a Reveries library

SigLIP semantic vectors supplement HomeGallery similarity data.
Keep legacy `similarity-embeddings.json`, `similarityHash`, and legacy face descriptors.
The browser can use those representations where compatible semantic data is unavailable.
See [similarity mapping](../packages/database/src/media/similarity.js) and [browser similarity](../packages/webapp/src/plugin/similarQueryPlugin.ts).

These steps use the main checkout's **Node CLI**. The Go executable accepts only `serve` and cannot perform the migration pipeline.
The main Go server also lacks the text-embedding route. A Node reference can verify semantic parity during development.
That check does not make semantic text search available on the Go product server.
[INSTALL.md](../INSTALL.md) supplies source paths, container mounts, and inference configuration.

## Inspect before writing

Back up the configured storage, source indices, database, event file, and configuration.
Manual tag events cannot be reconstructed from embedding files.

Run the read-only helper from the repository root with the actual storage directory:

```sh
./scripts/migrate-to-siglip.sh /srv/data/reveries_dev/storage
```

The helper counts legacy and semantic artifacts and prints suggested commands.
It does not delete, validate, or modify artifacts. It does not read the gallery configuration.
Without an argument, it uses `GALLERY_STORAGE` or `~/.cache/home-gallery/storage`.
Those defaults can differ from an instance's real storage path.
Source: [migration helper](../scripts/migrate-to-siglip.sh).

## Prepare inference and generate missing artifacts

Configure either the combined Python app or the split service plugins as described in [inference setup](../INSTALL.md#configure-inference).
For split services, register both URLs and disable duplicate built-in extraction stages.
Keep `extractor.apiServer.url` configured for semantic text requests.

Check `/ready` from the same network as the extractor. A host loopback URL and a container loopback URL name different processes.
A host-run embeddings service can be checked with:

```sh
curl --fail http://127.0.0.1:3001/ready
```

After building the Node workspace, set `GALLERY_CONFIG` to the real **host-path** configuration and run from the repository root:

```sh
export GALLERY_CONFIG=/srv/data/reveries_dev/config/gallery.config.yml
node gallery.js extract
node gallery.js database create
```

If the configuration contains container paths, use the Compose batch commands in [INSTALL.md](../INSTALL.md#populate-the-catalogue) instead.
Passing only `--storage` does not supply indices, an inference endpoint, or the intended database destination.
The helper's printed `gallery` commands assume an installed or bundled Node CLI and otherwise valid configuration.

The [built-in extractor](../packages/extractor/src/extract/image/api-server.js) skips an entry when its semantic artifact already exists.
The [remote adapter](../packages/plugin/src/manager/remote/remotePlugin.ts) uses the same suffix-presence rule.
Missing artifacts can be generated on a rerun. An earlier run without inference does not require deleting unrelated files.

If an existing semantic artifact is invalid or uses unwanted weights, copy it into a backup before removing that specific artifact from active storage.
Re-extract the affected source data and rebuild the catalogue.
Do not delete legacy similarity artifacts or the whole storage directory as a blanket retry.
A present artifact is not proof that its contents are correct.

## Verify the mixed library

Inspect representative `semantic-embeddings.json` files for `model: "siglip"`, a string `version`, and finite numeric `data`.
Inspect rebuilt entries for `semanticEmbedding.schema: 1`, `encoding: "float32"`, and `dimensions` equal to vector length.
Check the extraction log and each service failure manifest. Extraction can exit zero despite inference failures.
A preview count proves preview generation only.

Browser semantic queries require compatible model, version, and dimensions.
The project compatibility rule also requires the same checkpoint revision.
The current [SigLIP adapter](../inference-api/siglip.py) omits revision from its reported version, so retain deployment-level revision records.
Do not treat equal wire versions as proof that separately downloaded checkpoints match.

During mixed coverage:

- Browser similar-image queries prefer compatible semantic vectors and can fall back to paired legacy hashes.
- Semantic text queries exclude entries without compatible semantic vectors.
- Face queries compare descriptor-model identities and default missing identities to `face-api`.
- Adding semantic data does not add captions, named people, or collections.

For parity development against a separately running Node reference, test a text query and inspect ranking, not merely the response status:

```sh
curl --fail -H 'Content-Type: application/json' \
  -d '{"text":"sunset at beach"}' http://127.0.0.1:3000/text-embed
curl --fail --get --data-urlencode 'q=semantic:"sunset at beach"' \
  http://127.0.0.1:3000/api/database.json
```

Node watches a replaced database. Go needs a restart after rebuilding, but still cannot serve semantic text search in this baseline.
For rollback, restore a coherent backup and the matching inference configuration.
Keep the event log containing accepted tags. Browser site data is a cache, not a backup of server writes.

[Verification gates](../ARCHITECTURE.md#verification-gates) distinguish unit fixtures, deployed checks, and the remaining real-model evidence requirement.
