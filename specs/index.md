| Spec | Status | Summary |
|------|--------|---------|
| [0/1-gallery-prior-art.md](0/1-gallery-prior-art.md) | reference | Immich/HomeGallery/PhotoPrism sweep that chose the fork base |
| [1/1-python-inference-api.md](1/1-python-inference-api.md) | partial | Python inference services and semantic-search boundary |
| [2/1-go-gallery-port.md](2/1-go-gallery-port.md) | active — plugin section superseded by 3/2 | Faithful Go backend, CLI, and compiled extensions |
| [3/1-product-architecture.md](3/1-product-architecture.md) | proposed | Target topology, Go-as-server cutover gates, fail-closed persistence contract |
| [3/2-plugins-as-microservices.md](3/2-plugins-as-microservices.md) | planned | Plugin-as-HTTP-service contract: pull registration from a URL, closed hook set, per-hook schema; supersedes 2's compiled-only exclusivity |
| [3/3-semantic-search-quality.md](3/3-semantic-search-quality.md) | proposed | RV35 server-side reachability fix + RV34 real-weights evidence gate for existing SigLIP search; captioning design parked in a deferred section |
| [3/4-mcp-gallery-server.md](3/4-mcp-gallery-server.md) | proposed | Agent control surface: search/tag/collections over the existing HTTP API; blocked on RV35 for real search ranking |
