# Direct-Binary Channel (`catalog/direct-binaries/`)

By default, the official `Vantaloom-plugins` registry enforces **100% open-source transparency**:

- `registry-policy.json` sets `"allowDirectBinaryChannel": false`.
- Public plugins register their GitHub repository in `sources.json`. Hub imports the manifest and platform assets from each published release.
- While `"allowDirectBinaryChannel": false`, CI rejects and the Vantaloom runtime ignores JSON files placed in `catalog/direct-binaries/`.

## Unlocking on Private / Enterprise Forks

If you fork `Vantaloom-plugins` to distribute internal or closed-source `.vtlx` packages via direct HTTPS download URLs:

1. Edit `registry-policy.json` in your fork:
   ```json
   {
     "registryKind": "vantaloom-plugins-v1",
     "allowDirectBinaryChannel": true
   }
   ```
2. Add `<plugin-id>.json` files under `catalog/direct-binaries/` pointing `downloadUrl` (or `platformAssets`) directly to your signed `.vtlx` URLs and SHA-256 digests (`repositoryUrl` is optional in this channel).
3. Add your forked Git repository URL in Vantaloom under **Extensions -> Plugin Settings -> Update Sources**.
