import fs from "node:fs"

const read = name => JSON.parse(fs.readFileSync(new URL("../" + name, import.meta.url), "utf8"))
const sources = read("sources.json")
if (!Array.isArray(sources)) throw new Error("sources.json must be an array")

const seen = new Set()
for (const url of sources) {
  if (typeof url !== "string" || !/^https:\/\/github\.com\/[A-Za-z0-9][A-Za-z0-9-]*\/[A-Za-z0-9_][A-Za-z0-9._-]*$/.test(url) || /\.git$/i.test(url)) {
    throw new Error("Expected a public GitHub repository URL without .git")
  }
  const key = url.toLowerCase()
  if (seen.has(key)) throw new Error("Duplicate repository " + url)
  seen.add(key)
}

const openSource = new URL("../catalog/open-source/", import.meta.url)
if (fs.existsSync(openSource) && fs.readdirSync(openSource).some(file => file.endsWith(".json"))) {
  throw new Error("Submit repository URLs in sources.json only")
}

const VALID_CATEGORIES = new Set(["channel", "expert", "tool", "bot", "panel", "pack"])
const SEMVER_RE = /^\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?$/
const SHA256_RE = /^[a-f0-9]{64}$/i
const PLATFORM_SPECIFIC_URL_RE = /-(windows|linux|darwin)-(amd64|arm64)\.vtlx$/i

const ids = new Set()
const direct = new URL("../catalog/direct-binaries/", import.meta.url)
const enabled = read("registry-policy.json").allowDirectBinaryChannel === true
if (fs.existsSync(direct)) {
  for (const file of fs.readdirSync(direct).filter(name => name.endsWith(".json"))) {
    if (!enabled) throw new Error("Direct binary channel is disabled")
    const item = read("catalog/direct-binaries/" + file)
    if (typeof item.id !== "string" || !item.id || ids.has(item.id) || !item.name ||
        !SEMVER_RE.test(item.version) || !VALID_CATEGORIES.has(item.category)) {
      throw new Error(file + " has missing, duplicate or invalid metadata")
    }
    ids.add(item.id)
    const assets = Object.entries(item.platformAssets ?? {})
    if (assets.length && PLATFORM_SPECIFIC_URL_RE.test(item.downloadUrl)) {
      throw new Error(file + " has a platform-specific default download")
    }
    const downloads = assets.map(([key, url]) => [url, item.platformSha256?.[key]])
    if (!assets.length || item.downloadUrl) downloads.push([item.downloadUrl, item.sha256])
    for (const [url, digest] of downloads) {
      if (typeof url !== "string" || !url || typeof digest !== "string" || !SHA256_RE.test(digest)) {
        throw new Error(file + " requires a URL and SHA-256 per download")
      }
    }
  }
}
if (process.argv.includes("--check-public")) {
  const headers = { Accept: "application/vnd.github+json" }
  if (process.env.GITHUB_TOKEN) headers.Authorization = "Bearer " + process.env.GITHUB_TOKEN
  for (const url of sources) {
    const repo = new URL(url).pathname
    const res = await fetch("https://api.github.com/repos" + repo, {
      headers, redirect: "error", signal: AbortSignal.timeout(15000),
    })
    if (!res.ok) throw new Error(url + " returned HTTP " + res.status)
    const info = await res.json()
    if (info.visibility !== "public" || info.html_url !== url) {
      throw new Error("Expected the canonical URL of a public repository: " + url)
    }
  }
}
console.log("Verified %d repositories", sources.length)
