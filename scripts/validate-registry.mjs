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

const dirs = ["open-source"]
if (!read("registry-policy.json").allowDirectBinaryChannel) dirs.push("direct-binaries")
for (const dir of dirs) {
  const path = new URL("../catalog/" + dir + "/", import.meta.url)
  if (fs.existsSync(path) && fs.readdirSync(path).some(file => file.endsWith(".json"))) {
    throw new Error("Submit repository URLs in sources.json only")
  }
}
console.log("Verified %d repositories", sources.length)
