#!/usr/bin/env python3
"""Build and reopen only the approved v0.28.2 package payload. No uploads."""
import argparse
import hashlib
import json
import os
from pathlib import Path, PurePosixPath
import re
import shutil
import stat
import subprocess
import zipfile

REPO = "https://github.com/zjhok906/Zhuiguang-Viewer"
OLD_W = "780637b2daa322e552fdb0d2ac56ddfb1e90e882c7a61a06e371f6dbae80d57c"
OLD_S = "cc162fc3f590ad16836fb59cb85c3279188d19399b2d476249b94b323d558ecf"
OLD_PE = "ca4e673ee7fd5b46adff27e09bf4c9353b5e5be44b51d62f6961868ca04fec31"
PE = "4c3060bea22dc07088442fd559e263d4da11c0495a9b39c9535e2fcd3aed90fc"  # Prior clean LF measurement; must reproduce.
ID_BLOB = "3f940e7c167e5dde5116ee1db94b6ccde7a18d27"
VERIFY = "3b93f89451fcc171eb1b5f492678315d103a0ba0"
REVIEWED = "9c2d2e90e24a0ed5fa4394eb31b63c86052164ef"
NEW_PREFIX = "Zhuiguang-v0.28.2-Source/"
OLD_PREFIX = "Zhuiguang-v0.28.1-Source/"
WIN_NAME = "Zhuiguang-v0.28.2-Windows-x64.zip"
SRC_NAME = "Zhuiguang-v0.28.2-Source.zip"
EXE = "追光看图.exe"
README = "README.md"
BUILD = "BUILD.md"
GUIDE = "docs/使用指南.md"
REPORT = "本版测试说明.md"
PATCH = "source/web/idphoto.js"
HARNESS = "source/qa-idphoto-units-windows.cjs"
NOTES = "RELEASE-NOTES-0.28.2.md"
FULL = f"{REPO}/actions/runs/51018636820"
RELEASE = f"{REPO}/releases/tag/v0.28.2"
SOURCE_LINK = f"{REPO}/releases/download/v0.28.2/{SRC_NAME}"
SOURCE_CHANGED = {README, BUILD, GUIDE, PATCH}
SOURCE_ADDED = {NOTES, HARNESS}
PORTABLE_ALLOWED = {EXE, README, BUILD, GUIDE, REPORT}
ASSETS = {
    "codecs/photocraft-cli.exe",
    "codecs/raw/dcraw_emu.exe", "codecs/raw/libraw.dll",
    "codecs/matting/modnet-portrait.onnx", "codecs/matting/ort.wasm.min.js",
    "codecs/matting/ort-wasm-simd-threaded.mjs", "codecs/matting/ort-wasm-simd-threaded.wasm",
}
LICENSES = {
    "Deep-Chat-MIT.txt", "LibRaw-4d9bd21-upstream-source.tar.gz", "MODNet-LICENSE.txt",
    "ONNXRuntime-LICENSE.txt", "ONNXRuntime-ThirdPartyNotices.txt",
    "PhotoCraft-ATTRIBUTION.md", "PhotoCraft-LICENSE-APACHE", "PhotoCraft-LICENSE-MIT",
    "PhotoCraft-NOTICE", "Pigo-MIT.txt", "追光新增组件说明.txt",
}
SOURCE_MUST = {
    "LICENSE", "source/CPAL-NOTICE.md", "source/studio-assets/PIGO-LICENSE.txt",
    "source/web/DEEP-CHAT-LICENSE.txt", "docs/Deep-Chat-MIT.txt",
    "README.md", "BUILD.md", "RELEASE-NOTES-0.28.1.md", "source/go.mod", "source/go.sum",
}
SHA_COMMAND = 'go build -buildvcs=false -trimpath -ldflags="-H windowsgui -s -w" -o'


def require(ok, message):
    if not ok:
        raise SystemExit(message)


def sha(stream):
    h = hashlib.sha256()
    for data in iter(lambda: stream.read(1024 * 1024), b""):
        h.update(data)
    return h.hexdigest()


def file_sha(path):
    with path.open("rb") as f:
        return sha(f)


def audited_index(z):
    seen, entries = set(), {}
    for i in z.infolist():
        n = i.filename.rstrip("/")
        fields = PurePosixPath(n).parts
        require(n and fields and n == "/".join(fields) and "\\" not in n
                and all(re.fullmatch(r'[^<>:"/\\|?*\x00-\x1f]+', part)
                        and part not in {".", ".."} and not part.endswith((" ", "."))
                        for part in fields), f"Unsafe ZIP path: {i.filename!r}")
        key = n.casefold()
        require(key not in seen, f"Duplicate ZIP path: {n}")
        seen.add(key)
        mode = stat.S_IFMT(i.external_attr >> 16)
        require(mode in (0, stat.S_IFREG, stat.S_IFDIR) and not i.flag_bits & 1,
                f"Unsupported ZIP item: {n}")
        if not i.is_dir():
            require(mode != stat.S_IFDIR, f"Directory without delimiter: {n}")
            entries[n] = i
    return entries


def stream_member(in_zip, info, out_zip, target, git_mode=0o100644):
    zi = zipfile.ZipInfo(target, date_time=(2026, 12, 22, 0, 0, 0))
    zi.create_system = 3
    zi.external_attr = git_mode << 16
    zi.compress_type = zipfile.ZIP_DEFLATED
    zi.file_size = info.file_size
    with in_zip.open(info) as r, out_zip.open(zi, "w") as w:
        shutil.copyfileobj(r, w, 1024 * 1024)


def write_bytes(out_zip, path, data):
    zi = zipfile.ZipInfo(path, date_time=(2026, 12, 22, 0, 0, 0))
    zi.create_system = 3
    zi.external_attr = 0o100644 << 16
    zi.compress_type = zipfile.ZIP_DEFLATED
    out_zip.writestr(zi, data)


def leaf_map(z, index):
    result = {}
    for name, i in index.items():
        with z.open(i) as stream:
            result[name] = (i.file_size, sha(stream))
    return result


def verified_extract(z, index, target):
    target.mkdir()
    for name, i in index.items():  # Uses only already-audited names, no ZIP symlinks.
        dst = target.joinpath(*name.split("/"))
        dst.parent.mkdir(parents=True, exist_ok=True)
        with z.open(i) as src, dst.open("xb") as f:
            shutil.copyfileobj(src, f, 1024 * 1024)


def git_tree(repo, ref):
    result = {}
    for row in subprocess.check_output(["git", "-C", str(repo), "ls-tree", "-r", "-z", ref]).split(b"\0"):
        if row:
            data, name = row.split(b"\t", 1)
            mode, kind, blob = data.decode("ascii").split()
            if kind == "blob":
                result[name.decode("utf-8")] = (int(mode, 8), blob)
    return result


def git_blob(data):
    # Git object identity check; SHA-256 separately protects the distribution ZIPs.
    return hashlib.sha1(f"blob {len(data)}\0".encode("ascii") + data).hexdigest()


def main():
    pa = argparse.ArgumentParser()
    for a in ("root", "repo", "old_windows", "old_source", "tracked_archive", "compiled_pe", "report_template"):
        pa.add_argument(a, type=Path)
    a = pa.parse_args()
    for path, expected in ((a.old_windows, OLD_W), (a.old_source, OLD_S)):
        require(file_sha(path) == expected, f"SHA-256 mismatch: {path.name}")
    head = subprocess.check_output(["git", "-C", str(a.repo), "rev-parse", "HEAD"], text=True).strip()
    require(head == REVIEWED, f"Wrong reviewed release tree commit: {head}")
    t = git_tree(a.repo, head)
    cand = git_tree(a.repo, VERIFY)
    require(t.get(PATCH, (None, None))[1] == ID_BLOB, "Corrected idphoto.js blob mismatch")
    require({p:v for p,v in t.items() if p.startswith("source/")} ==
            {p:v for p,v in cand.items() if p.startswith("source/")}, "Runtime/source tree differs from proven QA candidate")
    package = a.root / "packages"
    package.mkdir()
    src, win = package / SRC_NAME, package / WIN_NAME
    with zipfile.ZipFile(a.old_source) as old, zipfile.ZipFile(a.tracked_archive) as tracks:
        orig, archived = audited_index(old), audited_index(tracks)
        require(len(orig) == 130 and all(n.startswith(OLD_PREFIX) for n in orig), "Official source layout changed")
        prior = {n[len(OLD_PREFIX):] for n in orig}
        require(SOURCE_MUST <= prior and not prior & SOURCE_ADDED, "Unexpected official source members")
        select = prior | SOURCE_ADDED
        require(select == set(archived) == set(t), "Unexpected or missing tracked archive / Git tree member")
        changes = set()
        with zipfile.ZipFile(src, "w", compression=zipfile.ZIP_DEFLATED, compresslevel=6) as out:
            for p in sorted(select):
                data = tracks.read(p)
                require(git_blob(data) == t[p][1], f"Git blob / archive differs: {p}")
                require(t[p][0] in (0o100644, 0o100755), f"Unexpected source mode: {p}")
                if p in prior and data != old.read(OLD_PREFIX+p):
                    changes.add(p)
                stream_member(tracks, archived[p], out, NEW_PREFIX+p, t[p][0])
        require(changes == SOURCE_CHANGED, f"Unexpected / missing source changes {changes!r}")
        readme, build = tracks.read(README), tracks.read(BUILD)
        guide, release_notes = tracks.read(GUIDE), tracks.read(NOTES)
        require(FULL in readme.decode() and SHA_COMMAND in build.decode(), "README QA link or proved BUILD command missing")
        require("0.28.2" in release_notes.decode() and FULL in release_notes.decode(), "Release note identity/evidence missing")
        pinned_blobs = {p:t[p][1] for p in select}
    dest_source, dest_windows = a.root/"reopened-source", a.root/"reopened-windows"
    with zipfile.ZipFile(src) as z:
        index = audited_index(z)
        require(set(index) == {NEW_PREFIX+p for p in select}, "Final source archive membership mismatch")
        for p in sorted(select):
            require(git_blob(z.read(NEW_PREFIX+p)) == pinned_blobs[p], f"Reopened source blob changed: {p}")
        verified_extract(z,index,dest_source)
    # The only PE producer is the verified extraction of the final LF Source ZIP.
    require(not a.compiled_pe.exists(), "Refuse to reuse a pre-existing PE")
    source_dir = dest_source / NEW_PREFIX.rstrip("/") / "source"
    for p in sorted(select):
        require(git_blob((dest_source / NEW_PREFIX.rstrip("/") / p).read_bytes()) == pinned_blobs[p],
                f"On-disk LF build input changed: {p}")
    goenv = {**os.environ, "GOOS":"windows", "GOARCH":"amd64", "CGO_ENABLED":"0", "GOTOOLCHAIN":"local"}
    version = subprocess.check_output(["go","version"],cwd=source_dir,env=goenv,text=True).strip()
    require(version.startswith("go version go1.24.13 "), f"Wrong Go toolchain: {version}")
    print(f"FORMAL_LF_SOURCE_SHA256={file_sha(src)} INPUTS={len(select)} {version}",flush=True)
    subprocess.run(["go","build","-buildvcs=false","-trimpath","-ldflags=-H windowsgui -s -w",
                    "-o",str(a.compiled_pe.resolve()),"."],cwd=source_dir,env=goenv,check=True)
    actual = file_sha(a.compiled_pe)
    require(actual == PE, f"Strict LF PE reproducibility check failed: measured {actual}, expected {PE}")
    print(f"FORMAL_LF_REBUILT_PE_SHA256={actual} (reproduces independent prior LF measurement)",flush=True)
    win_readme = readme.replace(b"(source)", f"({SOURCE_LINK})".encode(), 1)
    require(win_readme != readme and SOURCE_LINK in win_readme.decode(), "Portable README complete-source link missing")
    win_report = a.report_template.read_bytes()
    require(all(s in win_report.decode() for s in (FULL,SOURCE_LINK,"注册表","本机")), "Portable test note incomplete")
    with zipfile.ZipFile(a.old_windows) as old:
        index = audited_index(old)
        require(len(index) == 61 and PORTABLE_ALLOWED <= set(index) and ASSETS <= set(index), "Official Windows structure drift")
        require({"授权说明/"+n for n in LICENSES} <= set(index), "Required dependency notices absent")
        require({"LICENSE", "source/CPAL-NOTICE.md"} <= set(index), "Required CPAL materials absent")
        old_inventory = leaf_map(old, index)
        require(old_inventory[EXE][1] == OLD_PE != PE, "Unexpected original released PE")
        overlay = {EXE:a.compiled_pe.read_bytes(), README:win_readme, BUILD:build, GUIDE:guide, REPORT:win_report}
        with zipfile.ZipFile(win, "w", compression=zipfile.ZIP_DEFLATED, compresslevel=6) as out:
            for p in sorted(index):
                if p in overlay:
                    write_bytes(out,p,overlay[p])
                else:
                    stream_member(old,index[p],out,p)
    with zipfile.ZipFile(win) as z:
        index = audited_index(z)
        require(set(index) == set(old_inventory), "Final Windows member paths differ")
        now = leaf_map(z,index)
        changed = {p for p in now if now[p] != old_inventory[p]}
        require({EXE,README,BUILD,REPORT} <= changed <= PORTABLE_ALLOWED, f"Unexpected / missing portable changes: {changed!r}")
        require(now[EXE][1] == PE, "Reopened Windows PE mismatch")
        for p,data in overlay.items():
            require(now[p] == (len(data),hashlib.sha256(data).hexdigest()), f"Reviewed overlay differs: {p}")
        verified_extract(z,index,dest_windows)
    checksum = f"{file_sha(win)}  {WIN_NAME}\n{file_sha(src)}  {SRC_NAME}\n"
    (package/"SHA256SUMS.txt").write_bytes(checksum.encode("ascii"))
    manifest = {"commit":head,"prior_runtime_source_tree":VERIFY,"built_from":"final LF Source ZIP extraction","exe_sha256":PE,"correction_blob":ID_BLOB,
                "windows_change_allowlist":sorted(PORTABLE_ALLOWED),"windows_changed":sorted(changed),
                "windows_paths":now,"source_git_blobs":pinned_blobs}
    (a.root/"path-audit.json").write_text(json.dumps(manifest,indent=2,ensure_ascii=False),encoding="utf-8")
    print(checksum, end="")
    for name, (size, digest) in sorted(now.items()):
        print(f"WINDOWS_MEMBER {digest} {size} {name}")
    for name in sorted(pinned_blobs):
        print(f"SOURCE_GIT_BLOB {pinned_blobs[name]} {name}")
    print(json.dumps({"candidate_commit":head,"source_count":len(select),"windows_count":len(now),
                      "windows_changed":sorted(changed),"source_changed":sorted(changes),
                      "source_added":sorted(SOURCE_ADDED)},ensure_ascii=False))


if __name__ == "__main__":
    main()
