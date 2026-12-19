// scripts/validate-registry.mjs — Automated PR & CI schema validator for `Vantaloom-plugins`.
import fs from "node:fs"
import path from "node:path"
import { fileURLToPath } from "node:url"

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..")
const VALID_CATEGORIES = new Set(["channel", "expert", "tool", "bot", "panel", "pack"])
const REPO_URL_RE = /^(https?:\/\/|git@|ssh:\/\/|git:\/\/)\S+/i
const SEMVER_RE = /^\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?$/
const SHA256_RE = /^[a-f0-9]{64}$/i
const PLATFORM_SPECIFIC_URL_RE = /-(windows|linux|darwin)-(amd64|arm64)\.vtlx$/i

const errors = []
const seenIds = new Set()

const policyPath = path.join(ROOT, "registry-policy.json")
if (!fs.existsSync(policyPath)) {
  errors.push("Missing registry-policy.json")
}
const policy = fs.existsSync(policyPath) ? JSON.parse(fs.readFileSync(policyPath, "utf8")) : {}

function validateDir(dirPath, requireOpenSource) {
  if (!fs.existsSync(dirPath)) return 0
  const files = fs.readdirSync(dirPath).filter((f) => f.endsWith(".json"))
  for (const file of files) {
    const full = path.join(dirPath, file)
    let item
    try {
      item = JSON.parse(fs.readFileSync(full, "utf8"))
    } catch (err) {
      errors.push(`${file}: invalid JSON (${err.message})`)
      continue
    }
    if (!item.id || typeof item.id !== "string") errors.push(`${file}: missing string 'id'`)
    if (seenIds.has(item.id)) errors.push(`${file}: duplicate plugin id '${item.id}' across catalog`)
    seenIds.add(item.id)
    if (!item.name) errors.push(`${file}: missing 'name'`)
    if (!item.version || !SEMVER_RE.test(item.version)) errors.push(`${file}: invalid semver '${item.version}'`)
    if (!VALID_CATEGORIES.has(item.category)) errors.push(`${file}: invalid category '${item.category}'`)

    const assetKeys = item.platformAssets && typeof item.platformAssets === "object"
      ? Object.keys(item.platformAssets)
      : []
    const shaMap = item.platformSha256 && typeof item.platformSha256 === "object"
      ? item.platformSha256
      : null

    if (!item.downloadUrl && assetKeys.length === 0) {
      errors.push(`${file}: requires 'downloadUrl' or non-empty 'platformAssets'`)
    }
    if (assetKeys.length > 0 && item.downloadUrl && PLATFORM_SPECIFIC_URL_RE.test(String(item.downloadUrl))) {
      errors.push(`${file}: omit platform-specific top-level 'downloadUrl' when 'platformAssets' is defined`)
    }

    if (assetKeys.length > 0) {
      if (!shaMap || Object.keys(shaMap).length === 0) {
        errors.push(`${file}: 'platformAssets' requires matching non-empty 'platformSha256'`)
      } else {
        for (const k of assetKeys) {
          if (!item.platformAssets[k] || typeof item.platformAssets[k] !== "string") {
            errors.push(`${file}: empty asset URL for platform '${k}'`)
          }
          if (!shaMap[k] || !SHA256_RE.test(String(shaMap[k]))) {
            errors.push(`${file}: missing or invalid 64-hex 'platformSha256.${k}'`)
          }
        }
      }
    } else if (!item.sha256 || !SHA256_RE.test(String(item.sha256))) {
      errors.push(`${file}: universal 'downloadUrl' requires valid 64-hex 'sha256'`)
    }

    if (requireOpenSource) {
      if (!item.repositoryUrl || !REPO_URL_RE.test(item.repositoryUrl)) {
        errors.push(`${file}: open-source channel requires a valid 'repositoryUrl'`)
      }
      if (!item.license) {
        errors.push(`${file}: open-source channel requires 'license' (e.g. GPL-3.0-or-later)`)
      }
    }
  }
  return files.length
}

const openCount = validateDir(path.join(ROOT, "catalog", "open-source"), true)
const directDir = path.join(ROOT, "catalog", "direct-binaries")
const directJsonFiles = fs.existsSync(directDir) ? fs.readdirSync(directDir).filter((f) => f.endsWith(".json")) : []

if (!policy.allowDirectBinaryChannel && directJsonFiles.length > 0) {
  errors.push(
    `catalog/direct-binaries contains ${directJsonFiles.length} JSON file(s) while registry-policy.json has allowDirectBinaryChannel=false`
  )
} else if (policy.allowDirectBinaryChannel) {
  validateDir(directDir, false)
}

if (errors.length > 0) {
  console.error(`[validate-registry] FAILED with ${errors.length} error(s):`)
  for (const e of errors) console.error(`  - ${e}`)
  process.exit(1)
}
console.log(`[validate-registry] OK (${openCount} open-source plugin entries verified; directBinaryUnlocked=${Boolean(policy.allowDirectBinaryChannel)}).`)
