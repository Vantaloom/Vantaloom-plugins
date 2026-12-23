"""独立插件仓的发布脚本，在插件仓根目录运行。所有插件仓共用，SDK 快照里叫 release.py。

bump     升版本号
tag      预检并推送版本标签，其余由 CI 完成
key      给这个仓生成签名密钥，由根密钥发证书
build    编译各平台的程序（CI 按 plan 分机器运行）
web      检查类型并构建界面
pack     组装、签名并逐包验签
npm      把签好的包包装成 npm 包
"""
import argparse
import gzip
import io
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import tarfile

HERE = Path(__file__).resolve().parent
SDK = HERE if (HERE / "sdk").is_dir() else HERE.parent  # 快照的根目录，或者主仓
MANIFEST = Path("plugin.json")
SIGNING = Path("signing.json")  # 公钥和证书，提交进仓库。有证书之前就在用的密钥由底座直接认，没有这个文件
OFFICIAL_KEYS = SDK / "sdk/go/pluginapi/official_keys.json"  # 底座认哪些密钥
PLATFORMS = ("windows-amd64", "windows-arm64", "linux-amd64", "linux-arm64", "darwin-amd64", "darwin-arm64")
RUST = {
    "windows-amd64": ("windows-latest", "x86_64-pc-windows-msvc"),
    "windows-arm64": ("windows-11-arm", "aarch64-pc-windows-msvc"),
    "linux-amd64": ("ubuntu-22.04", "x86_64-unknown-linux-gnu"),
    "linux-arm64": ("ubuntu-24.04-arm", "aarch64-unknown-linux-gnu"),
    # 一台 Intel Mac 测试原生目标并交叉编译 arm64，避免依赖 ARM 队列容量。
    "darwin-amd64": ("macos-26-intel", "x86_64-apple-darwin"),
    "darwin-arm64": ("macos-26-intel", "aarch64-apple-darwin"),
}
NPM_PLATFORM = {"windows": "win32", "linux": "linux", "darwin": "darwin", "amd64": "x64", "arm64": "arm64"}
VERSION = r"(?:0|[1-9]\d*)"
SEMVER = re.compile(rf"{VERSION}\.{VERSION}\.{VERSION}")
ROOT_KEY = Path(os.getenv("VTL_PLUGIN_ROOT_KEY") or Path.home() / ".vantaloom-signing" / "root.key")


def require(condition, error):
    if not condition:
        raise SystemExit(error)


def run(*args, **options):
    return subprocess.run([str(a) for a in args], check=True, **options)


def output(*args, **options):
    return subprocess.check_output([str(a) for a in args], encoding="utf-8", **options).strip()


def git(*args):
    return output("git", *args)


def read(path):
    return json.loads(Path(path).read_text(encoding="utf-8"))


def exe(platform):
    return ".exe" if platform.startswith("windows-") else ""


# --- 清单 ---

def members():
    """包里的插件：目录到清单。单个插件就是根目录，领域包是 plugins/<插件 ID>/。"""
    root = read(MANIFEST)
    if root.get("kind") != "suite":
        return {Path("."): root}
    found = {}
    for plugin in root["plugins"]:
        folder = Path("plugins") / plugin
        manifest = read(folder / "plugin.json")
        require(manifest["id"] == plugin, f"{folder}/plugin.json 的 id 应为 {plugin}")
        found[folder] = manifest
    return found


def programs():
    """要编译的程序：名字到源码目录。内核按 program（默认 plugin）找插件的程序，companions 由插件自己启动。"""
    needed = {}
    backends = [m for m in members().values() if m.get("routes") or m.get("provides") and has_code()]
    names = {m.get("program") or "plugin" for m in backends}
    for name in sorted(names):
        needed[name] = Path(".") if len(names) == 1 else Path("cmd") / name
    for folder, manifest in members().items():
        for companion in manifest.get("companions", []):
            needed[companion["name"]] = folder / companion["source"]
    return needed


def has_code():
    return Path("go.mod").is_file() or Path("Cargo.toml").is_file()


def interfaces():
    return [folder for folder in members() if (folder / "ui").is_dir()]


def check_manifest(doc):
    missing = [key for key in ("id", "name", "version", "api", "publisher", "summary", "description", "category") if not doc.get(key)]
    require(not missing, "plugin.json 缺少 " + "、".join(missing))
    for folder, manifest in {Path("."): doc, **members()}.items():
        english = manifest.get("translations", {}).get("en", {})
        missing = [key for key in ("name", "summary", "description") if not english.get(key)]
        require(not missing, f"{(folder / 'plugin.json').as_posix()} 的 translations.en 缺少 " + "、".join(missing))
    require(isinstance(doc.get("permissions"), list), "plugin.json 的 permissions 要写成数组，没有就写 []")
    require(doc["publisher"] == "Vantaloom" and doc.get("official") is True, "publisher 应为 Vantaloom，official 应为 true")
    require(Path("LICENSE").is_file(), "缺少 LICENSE")
    require(programs() or interfaces() or any((f / "web").is_dir() for f in members()), "既没有程序也没有界面")
    require(not programs() or has_code(), "清单里有后端，仓库里没有 go.mod 或 Cargo.toml")


# --- 版本 ---

def bump(kind, current):
    values = list(map(int, current.split(".")))
    index = ("major", "minor", "patch").index(kind)
    values[index] += 1
    values[index+1:] = [0] * (2 - index)
    new = ".".join(map(str, values))
    # Preserve the author's formatting and any unrelated manifest changes.
    text = MANIFEST.read_bytes().decode()
    result, count = re.subn(r'("version"\s*:\s*")' + re.escape(current) + '"',
                            lambda match: match[1] + new + '"', text)
    require(count == 1 and json.loads(result)["version"] == new, "版本字段必须唯一")
    MANIFEST.write_bytes(result.encode())
    print(current, "->", new)


def tag_release(repo, tag, apply):
    require(not git("status", "--porcelain"), "请先提交修改")
    require(git("branch", "--show-current") == "main", "请切换到 main")
    info = json.loads(output("gh", "api", "repos/" + repo))  # 不登录的查询每小时只有 60 次
    require(info["visibility"] == "public" and info["full_name"] == repo and not info["fork"],
            "只允许在对应的公开插件仓发版")
    for args in ([], ["--push"]):
        url = git("remote", "get-url", *args, "origin")
        require(url.removesuffix(".git").replace(":", "/").endswith("github.com/" + repo),
                "origin 与插件仓不一致")
    check_signing_key(read(MANIFEST)["id"])
    head = git("rev-parse", "HEAD")
    refs = git("ls-remote", "--refs", "origin", "refs/heads/main", "refs/tags/v*")
    remote = {ref: sha for sha, ref in (line.split() for line in refs.splitlines())}
    require(remote.get("refs/heads/main") == head, "本地与远端 main 不一致")
    released = {tuple(map(int, ref.removeprefix("refs/tags/v").split("."))): ref for ref in remote
                if SEMVER.fullmatch(ref.removeprefix("refs/tags/v"))}
    if released:
        last = max(released)
        require(last < tuple(map(int, tag[1:].split("."))), "远端已有同版或更高版本 " + ".".join(map(str, last)))
        if interfaces():  # 别的插件引用着的模块不能少东西
            git("fetch", "--quiet", "--no-tags", "origin", released[last])
            run("node", SDK / "sdk/web/check.mjs", "--since", remote[released[last]])
    print(repo, tag, head)
    # 从主仓运行时，先让公开的 SDK 快照跟上，CI 用的才是本机验证过的那份。
    if (HERE / "plugin_sdk.py").is_file():
        import plugin_sdk
        plugin_sdk.sync(push=apply)
    if apply:
        run("git", "push", "origin", f"{head}:refs/tags/{tag}")


# --- 签名密钥 ---

def issue_key(repo, plugin, apply):
    """私钥直接写进仓库的 Actions Secrets，不落盘，不显示。"""
    require(ROOT_KEY.is_file(), f"找不到根密钥 {ROOT_KEY}，可用 VTL_PLUGIN_ROOT_KEY 指定")
    require(not SIGNING.exists(), f"{SIGNING} 已存在。要换密钥先删掉它")
    print(f"给 {repo} 的 {plugin} 生成签名密钥，写入该仓的 VTLX_SIGNING_PRIVATE_KEY 和本地的 {SIGNING}")
    if not apply:
        return
    key = json.loads(output("go", "run", ".", "issue", "-root", ROOT_KEY, "-id", plugin, cwd=SDK / "tools/vtlx-pack",
                            env=dict(os.environ, GOWORK="off")))
    run("gh", "secret", "set", "VTLX_SIGNING_PRIVATE_KEY", "--repo", repo, input=key["privateKey"].encode())
    SIGNING.write_text(json.dumps({"publicKey": key["publicKey"], "certificate": key["certificate"]}, indent=2) + "\n",
                       encoding="utf-8", newline="\n")


def check_signing_key(plugin):
    """签名底座不认的话，用户装不上。打标签之前就要发现。"""
    signing = read(SIGNING) if SIGNING.is_file() else {}
    checked = subprocess.run(["go", "run", ".", "trusted", "-keys", str(OFFICIAL_KEYS.resolve()), "-id", plugin,
                              "-pub", signing.get("publicKey", ""), "-certificate", signing.get("certificate", "")],
                             cwd=SDK / "tools/vtlx-pack", env=dict(os.environ, GOWORK="off"), capture_output=True, encoding="utf-8")
    require(checked.returncode == 0, f"{plugin} 的签名密钥底座不认，先运行 key：{checked.stderr.strip()}")


# --- 编译 ---

def plan():
    """各平台的程序在哪种机器上编译。纯 Go 用一台机器交叉编译全部平台。"""
    if not programs():
        return []
    if Path("go.mod").is_file():
        return [{"name": "all", "os": "ubuntu-latest", "language": "go", "platforms": " ".join(PLATFORMS), "target": ""}]
    machines = {}
    for platform, (system, _) in RUST.items():  # 两个 macOS 版本用同一台 Mac，GitHub 上的 Mac 经常排不到
        machines.setdefault(system, []).append(platform)
    return [{"name": "-".join(platforms), "os": system, "language": "rust", "platforms": " ".join(platforms),
             "target": ",".join(RUST[p][1] for p in platforms)} for system, platforms in machines.items()]


def build(work, platforms):
    env = dict(os.environ, GOWORK="off", CGO_ENABLED="0")
    require("VTLX_SIGNING_PRIVATE_KEY" not in env, "编译时不能带着签名密钥")
    if Path("go.mod").is_file():
        run("go", "test", "-mod=readonly", "./...", env=env)
        for platform in platforms:
            system, arch = platform.split("-")
            for name, source in programs().items():
                run("go", "build", "-mod=readonly", "-buildvcs=false", "-trimpath",
                    "-ldflags=-s -w" + (" -H=windowsgui" if system == "windows" else ""),
                    "-o", program_file(work, platform, name), "./" + source.as_posix(), env=dict(env, GOOS=system, GOARCH=arch))
        return
    require(os.getenv("GITHUB_ACTIONS"), "Rust 插件只在 GitHub Actions 编译")
    for platform in platforms:
        target = RUST[platform][1]
        if platform != "darwin-arm64":  # 两个 macOS 包共用一台 Intel Mac，只运行原生测试
            run("cargo", "test", "--locked", "--target", target)
        run("cargo", "build", "--release", "--locked", "--target", target)
        metadata = json.loads(output("cargo", "metadata", "--no-deps", "--format-version", "1", "--locked"))
        built = [t["name"] for package in metadata["packages"] for t in package["targets"] if "bin" in t["kind"]]
        for name in programs():
            binary = name if name in built else built[0]
            require(name in built or len(built) == 1, f"Cargo.toml 里没有程序 {name}")
            shutil.copyfile(Path(metadata["target_directory"]) / target / "release" / (binary + exe(platform)), program_file(work, platform, name))


def program_file(work, platform, name):
    file = work / "programs" / platform / (name + exe(platform))
    file.parent.mkdir(parents=True, exist_ok=True)
    return file


def build_web(work):
    """界面装进 work/web，目录结构和插件仓一致。"""
    tools = SDK / "sdk/web"
    require((tools / "node_modules").is_dir(), f"先运行 npm install --prefix {tools}")
    if Path("package-lock.json").is_file():
        run(shutil.which("npm"), "ci", "--ignore-scripts")
    tests = sorted(file for folder in (Path("."), *interfaces()) for file in (folder / "ui").rglob("*.test.ts"))
    if tests:
        run("node", "--import", (tools / "test.mjs").as_uri(), "--test", *dict.fromkeys(tests))
    run("node", tools / "check.mjs")
    for folder in interfaces():
        run("node", tools / "node_modules/typescript/bin/tsc", "-p", folder)
        run("node", tools / "build.mjs", cwd=folder)
        shutil.copytree(folder / "web", work / "web" / folder / "web")


# --- 打包 ---

def pack(work, slug, tag):
    require(os.environ.get("VTLX_SIGNING_PRIVATE_KEY"), "缺少 VTLX_SIGNING_PRIVATE_KEY")
    signing = read(SIGNING) if SIGNING.is_file() else {}
    env = dict(os.environ, GOWORK="off")
    packer = work / ("pack.exe" if os.name == "nt" else "pack")
    run("go", "build", "-trimpath", "-o", packer, ".", cwd=SDK / "tools/vtlx-pack", env=env)
    out = work / "out"
    out.mkdir()
    for platform in PLATFORMS:
        stage = work / "stage" / platform
        for folder, manifest in {Path("."): read(MANIFEST), **members()}.items():
            (stage / folder).mkdir(parents=True, exist_ok=True)
            shutil.copyfile(folder / "plugin.json", stage / folder / "plugin.json")
            built = work / "web" / folder / "web"
            if folder in interfaces():
                require(built.is_dir(), f"{folder} 的界面没有构建")
                shutil.copytree(built, stage / folder / "web")
            elif (folder / "web").is_dir():
                shutil.copytree(folder / "web", stage / folder / "web")
            entry = (manifest.get("frontend") or {}).get("entry")
            require(not entry or (stage / folder / entry).is_file(), f"{folder} 没有 {entry}")
        shutil.copyfile("LICENSE", stage / "LICENSE")
        for name in programs():
            file = stage / "bin" / platform / (name + exe(platform))
            file.parent.mkdir(parents=True, exist_ok=True)
            shutil.copyfile(program_file(work, platform, name), file)
        if exe(platform) and programs():
            brand_windows_programs(stage / "bin" / platform, env)
        file = out / f"{slug}-{tag}-{platform}.vtlx"
        report = json.loads(output(packer, "pack", "-src", stage, "-out", file, "-certificate", signing.get("certificate", "")))
        require(signing.get("publicKey", report["signerPublicKey"]) == report["signerPublicKey"], f"签名密钥和 {SIGNING} 对不上")
        run(packer, "verify", "-file", file, "-keys", OFFICIAL_KEYS, stdout=subprocess.DEVNULL)
        print(file.name, report["sha256"])
    (out / "plugin.json").write_text(json.dumps(release_manifest(), ensure_ascii=False, indent=2) + "\n", encoding="utf-8", newline="\n")


def release_manifest():
    """Release 附件里的清单。领域包另外写明整个包提供什么能力、还要别处提供什么，初始化时按它排安装顺序；
    还有里面各插件的名字，装之前市场就能显示。"""
    doc = read(MANIFEST)
    if doc.get("kind") == "suite":
        said = ("name", "summary")
        doc["pluginInfo"] = {m["id"]: {
            **{key: m[key] for key in said if key in m},
            "translations": {language: {key: text[key] for key in said if key in text} for language, text in m.get("translations", {}).items()},
        } for m in members().values()}
        provides, needs = ({name for m in members().values() for name in m.get(key, [])} for key in ("provides", "inject"))
        doc.update(provides=sorted(provides), inject=sorted(needs - provides))
    return doc


def brand_windows_programs(folder, env):
    doc = read(MANIFEST)
    resources = [{"path": str(file.resolve()), "description": "Vantaloom · " + doc["name"], "version": doc["version"]}
                 for file in sorted(folder.iterdir())]
    run("go", "run", ".", cwd=SDK / "tools/windows-resources", input=json.dumps(resources).encode(),
        env={k: v for k, v in env.items() if k != "VTLX_SIGNING_PRIVATE_KEY"})


# --- npm ---

def npm_name(slug):
    return "@vantaloom/" + slug


def npm_packages(work, slug, tag):
    """每个平台一个版本，里面是同一个 .vtlx。同样的输入得到同样的包，重跑时才能核对是不是同一份。"""
    doc, folder = read(MANIFEST), work / "npm"
    folder.mkdir()
    for platform in PLATFORMS:
        system, arch = (NPM_PLATFORM[part] for part in platform.split("-"))
        package = work / "out" / f"{slug}-{tag}-{platform}.vtlx"
        version = f"{doc['version']}-{system}-{arch}"
        meta = {"name": npm_name(slug), "version": version, "description": doc["summary"], "license": "GPL-3.0-or-later",
                "repository": {"type": "git", "url": f"git+https://github.com/Vantaloom/{slug}.git"},
                "os": [system], "cpu": [arch], "files": [package.name]}
        raw = io.BytesIO()
        with tarfile.open(fileobj=raw, mode="w", format=tarfile.USTAR_FORMAT) as archive:
            for name, data in (("package.json", json.dumps(meta, ensure_ascii=False, indent=2).encode()), (package.name, package.read_bytes())):
                entry = tarfile.TarInfo("package/" + name)
                entry.size, entry.mode = len(data), 0o644
                archive.addfile(entry, io.BytesIO(data))
        # 包里的 .vtlx 已经压缩过，这里不再压。
        (folder / f"{slug}-{version}.tgz").write_bytes(gzip.compress(raw.getvalue(), compresslevel=0, mtime=0))
    return folder


# --- 命令 ---

def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    commands = parser.add_subparsers(dest="cmd", required=True)
    commands.add_parser("bump").add_argument("level", choices=("major", "minor", "patch"))
    for name in ("tag", "key"):
        commands.add_parser(name).add_argument("--apply", action="store_true")
    commands.add_parser("plan").add_argument("tag")
    for name in ("build", "web", "pack", "npm"):
        command = commands.add_parser(name)
        command.add_argument("tag")
        command.add_argument("work", type=Path)
        if name == "build":
            command.add_argument("--platforms", nargs="+", choices=PLATFORMS, default=PLATFORMS)
    args = parser.parse_args()
    doc = read(MANIFEST)
    version = doc["version"]
    require(SEMVER.fullmatch(version), "需要正式版本号 x.y.z")
    require(re.fullmatch(r"(official|builtin)\.[a-z0-9-]+", doc["id"]), "插件 ID 无效")
    slug, tag = Path.cwd().name, "v" + version  # 仓名可以和插件 ID 不同，如 plugin-browser
    require(re.fullmatch(r"plugin-[a-z0-9-]+", slug), "目录名应与仓库名一致：plugin-…")
    repo = "Vantaloom/" + slug
    if args.cmd == "bump":
        return bump(args.level, version)
    if args.cmd == "key":
        return issue_key(repo, doc["id"], args.apply)
    check_manifest(doc)
    if args.cmd == "tag":
        return tag_release(repo, tag, args.apply)
    require(tag == args.tag and os.getenv("GITHUB_REPOSITORY", repo) == repo, "仓库或标签与清单不一致")
    if args.cmd == "plan":
        print("machines=" + json.dumps(plan()))
        print("web=" + json.dumps(bool(interfaces())))
        return
    work = args.work.resolve()
    work.mkdir(parents=True, exist_ok=True)
    {"build": lambda: build(work, args.platforms), "web": lambda: build_web(work),
     "pack": lambda: pack(work, slug, tag), "npm": lambda: print(npm_packages(work, slug, tag))}[args.cmd]()


if __name__ == "__main__":
    main()
