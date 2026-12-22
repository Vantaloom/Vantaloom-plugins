"""在独立插件仓目录里运行。bump 与 tag 适用全部插件，build 与 pack 供 official.* 插件的 CI 使用。"""
import argparse
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
from urllib.request import urlopen

SDK = Path(__file__).resolve().parent
MANIFEST = Path("plugin.json")
PLATFORMS = ("windows-amd64", "windows-arm64", "linux-amd64", "linux-arm64", "darwin-amd64", "darwin-arm64")
VERSION = r"(?:0|[1-9]\d*)"
SEMVER = re.compile(rf"{VERSION}\.{VERSION}\.{VERSION}")


def require(condition, error):
    if not condition:
        raise SystemExit(error)


def git(*args):
    return subprocess.check_output(["git", *args], text=True).strip()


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
    with urlopen("https://api.github.com/repos/" + repo, timeout=30) as response:
        info = json.load(response)
    require(info["visibility"] == "public" and info["full_name"] == repo and not info["fork"],
            "只允许在对应的公开插件仓发版")
    for args in ([], ["--push"]):
        url = git("remote", "get-url", *args, "origin")
        require(url.removesuffix(".git").replace(":", "/").endswith("github.com/" + repo),
                "origin 与插件仓不一致")
    head = git("rev-parse", "HEAD")
    refs = git("ls-remote", "--refs", "origin", "refs/heads/main", "refs/tags/v*")
    remote = {ref: sha for sha, ref in (line.split() for line in refs.splitlines())}
    require(remote.get("refs/heads/main") == head, "本地与远端 main 不一致")
    for ref in remote:
        version = ref.removeprefix("refs/tags/v")
        if SEMVER.fullmatch(version):
            require(tuple(map(int, version.split("."))) < tuple(map(int, tag[1:].split("."))),
                    f"远端已有同版或更高版本 {version}")
    print(repo, tag, head)
    # 从主仓运行时，先让公开的 SDK 快照跟上，CI 编译用的才是本机验证过的那份。
    if Path("go.mod").is_file() and (SDK / "plugin_sdk.py").is_file():
        import plugin_sdk
        plugin_sdk.sync(push=apply)
    if apply:
        subprocess.run(["git", "push", "origin", f"{head}:refs/tags/{tag}"], check=True)


def build(work):
    work.mkdir(parents=True)
    env = dict(os.environ, GOWORK="off", CGO_ENABLED="0")
    env.pop("VTLX_SIGNING_PRIVATE_KEY", None)
    subprocess.run(["go", "test", "-mod=readonly", "./..."], env=env, check=True)
    packer = work / ("pack.exe" if os.name == "nt" else "pack")
    subprocess.run(["go", "build", "-trimpath", "-o", packer, "."],
                   cwd=SDK / "tools/vtlx-pack", env=env, check=True)
    for platform in PLATFORMS:
        system, arch = platform.split("-")
        stage = work / platform
        binary = stage / "bin" / platform / ("plugin.exe" if system == "windows" else "plugin")
        binary.parent.mkdir(parents=True)
        subprocess.run(["go", "build", "-mod=readonly", "-buildvcs=false", "-trimpath",
                        "-ldflags=-s -w" + (" -H=windowsgui" if system == "windows" else ""), "-o", binary, "."],
                       env=dict(env, GOOS=system, GOARCH=arch), check=True)
        if system == "windows":
            manifest = json.loads(MANIFEST.read_bytes())
            resources = [{"path": str(binary.resolve()), "description": "Vantaloom · " + manifest["name"],
                          "version": manifest["version"]}]
            subprocess.run(["go", "run", "."], cwd=SDK / "tools/windows-resources",
                           input=json.dumps(resources).encode(), env=env, check=True)
        for name in ("plugin.json", "LICENSE"):
            shutil.copyfile(name, stage / name)
        shutil.copytree("web", stage / "web")


def pack(work, slug, tag):
    require(os.environ.get("VTLX_SIGNING_PRIVATE_KEY"), "缺少 VTLX_SIGNING_PRIVATE_KEY")
    packer = work / ("pack.exe" if os.name == "nt" else "pack")
    out = work / "out"
    out.mkdir()
    for platform in PLATFORMS:
        file = out / f"{slug}-{tag}-{platform}.vtlx"
        stage = work / platform
        require((stage / "plugin.json").read_bytes() == MANIFEST.read_bytes(), "构建后清单发生变化")
        report = json.loads(subprocess.check_output([packer, "pack", "-src", stage, "-out", file]))
        subprocess.run([packer, "verify", "-file", file, "-pub", report["signerPublicKey"]],
                       check=True, stdout=subprocess.DEVNULL)
        print(file.name, report["sha256"])
    shutil.copyfile(MANIFEST, out / "plugin.json")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    commands = parser.add_subparsers(dest="cmd", required=True)
    commands.add_parser("bump").add_argument("level", choices=("major", "minor", "patch"))
    commands.add_parser("tag").add_argument("--apply", action="store_true")
    for name in ("build", "pack"):
        command = commands.add_parser(name)
        command.add_argument("tag")
        command.add_argument("work", type=Path)
    args = parser.parse_args()
    doc = json.loads(MANIFEST.read_bytes())
    version = doc["version"]
    require(SEMVER.fullmatch(version), "需要正式版本号 x.y.z")
    require(re.fullmatch(r"(official|builtin)\.[a-z0-9-]+", doc["id"]), "插件 ID 无效")
    slug = "plugin-" + doc["id"].split(".")[1]
    if doc["id"].startswith("builtin."):
        require(args.cmd in ("bump", "tag"), "builtin.* 插件由各仓自己的工作流构建")
        slug = Path.cwd().name  # 仓名可以比插件 ID 短，如 plugin-browser
    repo = "Vantaloom/" + slug
    tag = "v" + version
    if args.cmd == "bump":
        bump(args.level, version)
    elif args.cmd == "tag":
        tag_release(repo, tag, args.apply)
    else:
        require(tag == args.tag and os.getenv("GITHUB_REPOSITORY", repo) == repo,
                "仓库、插件 ID 或标签不匹配")
        if args.cmd == "build":
            build(args.work.resolve())
        else:
            pack(args.work.resolve(), slug, tag)


if __name__ == "__main__":
    main()
