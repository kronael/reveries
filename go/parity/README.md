# Common parity slice

Oracle: `.port-go` commit `cc15cb37e210e296dc4be627d3d0267c078e039e`
under Node 22.23.2 and the production `dev-cli build` output.

| TypeScript source | Go counterpart | Differential component |
|---|---|---|
| `packages/common/src/utils/SemVer.ts` | `internal/common/semver.go` | `common.semver` |
| `packages/common/src/utils/GalleryFileType.ts` | `internal/common/gallery_file_type.go` | `common.gallery-file-type` |

`number_utils.go` contains only the JavaScript numeric coercion and formatting
seams shared by those direct translations. `common.test.mjs` imports the actual
compiled classes, pins their build hashes, and invokes `dist/parity` over JSON.
