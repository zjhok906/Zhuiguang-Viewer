from pathlib import Path
from zipfile import ZipFile, ZIP_DEFLATED
from hashlib import sha256

root = Path.cwd()
out = root / "dist"
out.mkdir(exist_ok=True)
exe, = (root / "native").rglob("追光看图.exe")
assert exe.read_bytes()[:2] == b"MZ"
print("verified.exe sha256", sha256(exe.read_bytes()).hexdigest())
docroot = root / "docs"
newdoc = ["排版出片.md", "助手操作.md", "自动验收-v0.27.1.md"]
screen = [docroot / "screenshots" / n for n in ["04-size-package.webp", "05-layout-grid.webp", "06-output-proof.webp", "07-relink-job.webp"]]
windows = out / "Zhuiguang-v0.27.1-Windows-x64.zip"
source = out / "Zhuiguang-v0.27.1-Source.zip"
with ZipFile(root / "baseline.zip") as old, ZipFile(windows, "w", ZIP_DEFLATED, compresslevel=5) as dst:
    for item in old.infolist():
        n = item.filename
        if n == "追光看图.exe" or n in ["使用说明.txt", "验收说明.txt", "助手操作.md"] or n.startswith("验证/"):
            continue
        dst.writestr(n, old.read(item))
    dst.write(exe, "追光看图.exe")
    dst.writestr("使用说明.txt", "追光看图 v0.27.1\n完整解压后双击 追光看图.exe。请保留 codecs。\n新版图文步骤：排版出片.md\n")
    for n in newdoc:
        dst.write(docroot / n, n)
    for f in screen:
        dst.write(f, "screenshots/" + f.name)
with ZipFile(source, "w", ZIP_DEFLATED, compresslevel=7) as dst:
    for p in [root / "README.md", root / "BUILD.md", *sorted((root / "source").rglob("*")), *sorted(docroot.rglob("*"))]:
        if p.is_file():
            dst.write(p, p.relative_to(root))
with ZipFile(windows) as z:
    assert not z.testzip() and z.read("追光看图.exe") == exe.read_bytes()
with ZipFile(source) as z:
    assert not z.testzip() and "source/studio_workflow.go" in z.namelist()
