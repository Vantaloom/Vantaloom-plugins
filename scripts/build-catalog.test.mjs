import assert from "node:assert/strict"
import test from "node:test"
import { buildCatalog } from "./build-catalog.mjs"

const digest = "sha256:" + "a".repeat(64)
const names = ["windows-amd64", "windows-arm64", "linux-amd64", "linux-arm64", "darwin-amd64", "darwin-arm64"]

function github(repos) {
  return async url => {
    const [, slug] = url.match(/Vantaloom\/(plugin-[a-z-]+)/)
    const repo = repos[slug]
    if (!repo) throw new Error("HTTP 404")
    if (url.endsWith("/plugin.json")) return { name: slug, publisher: "Vantaloom", ...repo }
    const tag = "v" + repo.version
    const assets = [...names.slice(0, repo.platforms ?? 6).map(p => `${slug}-${tag}-${p}.vtlx`), "plugin.json"]
    return { tag_name: tag, published_at: "2026-12-23T00:00:00Z", assets: assets.map(name => ({ name, digest, size: 5, browser_download_url: `https://github.com/Vantaloom/${slug}/${name}` })) }
  }
}

test("takes the latest release of each official repository and keeps what it cannot read", async () => {
  const repo = slug => `https://github.com/Vantaloom/${slug}`
  const sources = [repo("plugin-files"), repo("plugin-gone"), repo("plugin-partial"), repo("plugin-new-gone"), "https://github.com/someone/plugin-notes"]
  const previous = [{ id: "official.gone", version: "1.0.0", repositoryUrl: repo("plugin-gone") }, { id: "official.removed", repositoryUrl: repo("plugin-removed") }]
  const { catalog, problems } = await buildCatalog(sources, previous, github({
    "plugin-files": { id: "official.files", version: "3.3.0", kind: "suite", plugins: ["builtin.git-repos"], replaces: ["official.git"], translations: { en: { name: "Files" } },
      pluginInfo: { "builtin.git-repos": { name: "Git 仓库", translations: { en: { name: "Git repositories" } } } } },
    "plugin-partial": { id: "official.partial", version: "1.0.0", platforms: 5 },
  }))
  assert.deepEqual(catalog.plugins.map(p => p.id), ["official.files", "official.gone"])
  assert.equal(problems.length, 3)
  const [files] = catalog.plugins
  assert.equal(files.platformAssets["linux-arm64"], "https://github.com/Vantaloom/plugin-files/releases/download/v3.3.0/plugin-files-v3.3.0-linux-arm64.vtlx")
  assert.equal(files.platformSha256["darwin-amd64"], "a".repeat(64))
  assert.deepEqual([files.kind, files.plugins, files.replaces, files.official], ["suite", ["builtin.git-repos"], ["official.git"], true])
  assert.equal(files.translations.en.name, "Files")
  assert.deepEqual(files.pluginInfo, { "builtin.git-repos": { name: "Git 仓库", translations: { en: { name: "Git repositories" } } } })
})
