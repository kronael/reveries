# Migrating from MobileNet to SigLIP

SigLIP semantic embeddings supplement the existing MobileNet similarity data.
The migration does not delete legacy metadata: visual-similarity queries keep
working while new image/text vectors are generated.

Start the local inference service on port 49180, then inspect the configured storage:

```sh
./scripts/migrate-to-siglip.sh
```

The default is `~/.cache/home-gallery/storage`. Pass an explicit directory as
the first argument or set `GALLERY_STORAGE` when the gallery uses another
location. The script reports existing legacy and SigLIP records and prints the
exact extraction and database commands; it does not mutate files.

Run the printed commands only after `/embeddings/ready` succeeds:

```sh
curl --fail http://127.0.0.1:49180/embeddings/ready
reveries extract --storage /path/to/storage
reveries database create --storage /path/to/storage
```

During the mixed state:

- `similar:<id>` uses a compatible SigLIP vector when present and otherwise
  falls back to the legacy similarity hash.
- semantic text searches use only image vectors with the same model, revision,
  and dimension as the text vector.
- face search compares only matching descriptor models.

Keep a normal backup of gallery storage before any large extraction. Do not
delete `*-similarity-embeddings.json`; those files are the compatibility path
for existing libraries.
