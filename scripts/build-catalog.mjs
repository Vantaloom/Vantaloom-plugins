// 从各官方插件仓的最新正式版生成插件目录，格式与 Hub 的 /api/plugins 相同。Hub 连不上时，Vantaloom 从这里查官方插件的新版本。
// 某个仓库这次读不到或不合规，就保留它在上一份目录里的条目。
import fs from "node:fs"
import { pathToFileURL } from "node:url"

const PLATFORMS = ["windows-amd64", "windows-arm64", "linux-amd64", "linux-arm64", "darwin-amd64", "darwin-arm64"]
const PUBLISHED = "https://raw.githubusercontent.com/Vantaloom/Vantaloom-plugins/catalog/plugins.json"

export async function buildCatalog(sources, previous, get) {
  const plugins = [], problems = []
  for (const url of sources) {
    const slug = url.match(/^https:\/\/github\.com\/Vantaloom\/(plugin-[a-z0-9-]+)$/)?.[1]
    if (!slug) continue // 社区插件没有官方签名，只从 Hub 分发
    try {
      plugins.push(await latest(slug, get))
    } catch (error) {
      problems.push(`${slug}: ${error.message}`)
      const kept = previous.find(p => p.repositoryUrl === url)
      if (kept) plugins.push(kept)
    }
  }
  plugins.sort((a, b) => (a.id < b.id ? -1 : 1))
  return { catalog: { count: plugins.length, plugins }, problems }
}

async function latest(slug, get) {
  const source = `https://github.com/Vantaloom/${slug}`
  const release = await get(`https://api.github.com/repos/Vantaloom/${slug}/releases/latest`)
  const tag = release.tag_name
  if (!/^v\d+\.\d+\.\d+$/.test(tag)) throw new Error(`标签应形如 v1.2.3，最新的是 ${tag}`)
  const asset = name => {
    const found = release.assets.find(a => a.name === name)
    if (!/^sha256:[0-9a-f]{64}$/.test(found?.digest) || !(found.size > 0)) throw new Error(`${tag} 缺少附件 ${name}`)
    return found
  }
  const packages = PLATFORMS.map(platform => [platform, asset(`${slug}-${tag}-${platform}.vtlx`)])
  const manifest = await get(asset("plugin.json").browser_download_url)
  if (!/^(official|builtin|core)\.[a-z0-9-]+$/.test(manifest.id) || `v${manifest.version}` !== tag) {
    throw new Error(`${tag} 的清单写的是 ${manifest.id} ${manifest.version}`)
  }
  const each = pick => Object.fromEntries(packages.map(([platform, a]) => [platform, pick(a)]))
  return {
    id: manifest.id, name: manifest.name, version: manifest.version, author: manifest.publisher, official: true,
    category: manifest.category, summary: manifest.summary, description: manifest.description, permissions: manifest.permissions,
    contributes: manifest.provides, api: manifest.api, kind: manifest.kind, plugins: manifest.plugins, requires: manifest.requires,
    replaces: manifest.replaces, translations: manifest.translations, pluginInfo: manifest.pluginInfo,
    frontendEntry: manifest.frontend?.entry, repositoryUrl: source, releaseTag: tag,
    updatedAt: release.published_at, bytes: Math.max(...packages.map(([, a]) => a.size)),
    platformAssets: each(a => `${source}/releases/download/${tag}/${a.name}`),
    platformSha256: each(a => a.digest.slice(7)), platformBytes: each(a => a.size),
  }
}

async function get(url) {
  const headers = { Accept: "application/json" }
  if (process.env.GITHUB_TOKEN && url.startsWith("https://api.github.com/")) headers.Authorization = `Bearer ${process.env.GITHUB_TOKEN}`
  const response = await fetch(url, { headers, signal: AbortSignal.timeout(30000) })
  if (!response.ok) throw Object.assign(new Error(`${new URL(url).host} 返回 HTTP ${response.status}`), { status: response.status })
  return response.json()
}

if (import.meta.url === pathToFileURL(process.argv[1] ?? "").href) {
  const sources = JSON.parse(fs.readFileSync(new URL("../sources.json", import.meta.url), "utf8"))
  const previous = await get(PUBLISHED).then(c => c.plugins, error => {
    if (error.status === 404) return [] // 第一次生成
    throw error
  })
  const { catalog, problems } = await buildCatalog(sources, previous, get)
  for (const problem of problems) console.error(process.env.GITHUB_ACTIONS ? `::warning::${problem}` : problem)
  if (!catalog.count) throw new Error("一个插件都没有取到")
  fs.writeFileSync(process.argv[2], JSON.stringify(catalog, null, 2) + "\n")
  console.log("%d plugins", catalog.count)
}
