# Release Checklist

Reveries is not ready for release while any item below is open.

- [x] Pin the TypeScript oracle runtime and lock dependencies.
- [x] Replace the Node ML package with a locked FastAPI service.
- [x] Preserve and test semantic, visual-similarity, and face model spaces.
- [x] Make migration nondestructive.
- [ ] Complete the Go backend and CLI port.
- [ ] Pass differential fixtures for every command and persisted format.
- [ ] Preserve extractor, database, query, and server plugin capabilities in
  the compiled Go registry.
- [ ] Propagate asynchronous extraction failures to a nonzero CLI exit.
- [ ] Pass full Node, Go, Python, and browser integration suites.
- [ ] Run real SigLIP, DETR, YuNet, and SFace adapter tests.
- [ ] Build both production images from clean contexts.
- [ ] Start the stack with production-sized data and verify graceful shutdown.
- [ ] Pre-create `/srv/data/reveries` with the deployment UID/GID.
- [ ] Verify memory, disk, health checks, and restart behavior on the target.
- [ ] Update README and migration docs to the final Go commands.
- [ ] Commit a clean, evidence-backed deployment checkpoint.
