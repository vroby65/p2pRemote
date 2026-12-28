# p2pRemote changelog

## Unreleased
- Organize the active Linux/Pion host and browser viewer; remove unsupported legacy platforms, website and release automation from the working tree.
- English documentation is canonical. Installations use separate source-revision directories.
- Retain only the native ABI header; require Pion instead of the obsolete fallback transport.
- Rename the Go module directory from `poc/` to `host/`; preserve protocol identifiers and runtime behavior.

## 0.2.1 (source)
- Linux host with browser WebRTC viewer and revocable private share links.
- See [validation](docs/p2premote/VALIDATION.md).

The inherited TailRemote changelog remains in [Git history](https://github.com/vroby65/p2pRemote/blob/1aa2cf03cb71f5a2d273ef9e03dedeab66056b88/CHANGELOG.md).
