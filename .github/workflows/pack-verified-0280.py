from hashlib import sha256
from pathlib import Path
from zipfile import ZIP_DEFLATED, ZipFile
from urllib.request import urlopen

root = Path.cwd()
dist = root / 'dist'
dist.mkdir(exist_ok=True)
proof = root / 'native-proof'
raw = root / 'raw-native'
exo = proof / '追光看图.exe'
mat = proof / 'matting'
docs = root / 'docs'
out = root / 'licenses'
out.mkdir(exist_ok=True)

def checked(path, expected):
    body = path.read_bytes()
    assert sha256(body).hexdigest() == expected, path
    return body

pins = {
    raw / 'dcraw_emu.exe': 'e616f9d176b7abf20c1046e79da86c10ad65c6a56500052c0e43bbfe85c6ad55',
    raw / 'libraw.dll': '94b2ad5ea4a4080dbb07b7ab644e1ddccbb9911166ea35fac71276454f608434',
    mat / 'ort.wasm.min.js': '65e09376df69107e881b5c34d2d37aed333a366b6d941073ec518168e269b87d',
    mat / 'ort-wasm-simd-threaded.mjs': '30dd851d9c00622940500f71ddd2ff8820c5cb65270816080175b958705385a8',
    mat / 'ort-wasm-simd-threaded.wasm': '71aef04959c5c1b6de461b6538e2058e306610034a85aad2742d0c7fd4533fe4',
    mat / 'modnet-portrait.onnx': '07c308cf0fc7e6e8b2065a12ed7fc07e1de8febb7dc7839d7b7f15dd66584df9',
}
assert exo.open('rb').read(2) == b'MZ'
for path, expected in pins.items():
    checked(path, expected)

up = {
'LibRaw-4d9bd21-upstream-source.tar.gz': ('https://codeload.github.com/LibRaw/LibRaw/tar.gz/4d9bd21acdf328c23479d71417e74c61def00040','615b43ed5ace1fbd937782eda30c11135aa9e29f7eecf88aee928a0cd01a0a22'),
'ONNXRuntime-LICENSE.txt': ('https://raw.githubusercontent.com/microsoft/onnxruntime/v1.22.0/LICENSE','2f07c72751aed99790b8a4869cf2311df85a860b22ded05fa22803587a48922c'),
'ONNXRuntime-ThirdPartyNotices.txt': ('https://raw.githubusercontent.com/microsoft/onnxruntime/v1.22.0/ThirdPartyNotices.txt','e9e90971a8e75a9a8ac0c6412e29c1202d079998389915aa485f46c816c3b4cc'),
'MODNet-LICENSE.txt': ('https://raw.githubusercontent.com/ZHKKKe/MODNet/28165a451e4610c9d77cfdf925a94610bb2810fb/LICENSE','c71d239df91726fc519c6eb72d318ec65820627232b2f796219e87dcf35d0ab4'),
}
for name, (url, expected) in up.items():
    target = out / name
    if not target.exists():
        with urlopen(url, timeout=30) as res:
            data=res.read(12 * 1024 * 1024 + 1)
        assert len(data) <= 12 * 1024 * 1024 and sha256(data).hexdigest() == expected, name
        target.write_bytes(data)
    checked(target, expected)
(out/'追光新增组件说明.txt').write_text(
    'LibRaw library source commit 4d9bd21acdf328c23479d71417e74c61def00040. Full source and licenses are in the TAR archive. '
    'For the native portable build, use MSVC x64; in Makefile.msvc replace /MD by /MT on the COPT definition, create bin/lib/object, then nmake /f Makefile.msvc bin\\dcraw_emu.exe. No other upstream source change was made.\n'
    'MODNet portrait model (Zhanghan Ke et al., Apache-2.0) is from the authors’ project https://github.com/ZHKKKe/MODNet ; '
    'the linked converted model is mirrored by HivisionIDPhotos.\n'
    'ONNX Runtime Web 1.22.0, Microsoft, MIT and accompanying ThirdPartyNotices. '
    'Portable package embeds the verified JS/WASM/model bytes locally.\n',encoding='utf-8')

newdocs=['证件照.md','Nikon-NEF.md']
newshots=['id-photo-workflow.webp','id-photo-template.webp','id-photo-matte.webp']
windows=dist/'Zhuiguang-v0.28.0-Windows-x64.zip'
source=dist/'Zhuiguang-v0.28.0-Source.zip'
with ZipFile(root/'baseline.zip') as old, ZipFile(windows,'w',ZIP_DEFLATED,compresslevel=6) as dst:
    for f in old.infolist():
        n=f.filename
        if n in {'追光看图.exe','使用说明.txt'} or n.startswith(('codecs/raw/','codecs/matting/','授权说明/LibRaw-')): continue
        dst.writestr(f,old.read(f))
    dst.write(exo,'追光看图.exe')
    for p in pins:
        section='raw' if p.parent==raw else 'matting'
        dst.write(p,'codecs/'+section+'/'+p.name)
    for n in newdocs:
        dst.write(docs/n,n)
    for n in newshots:
        dst.write(docs/'screenshots'/n,'screenshots/'+n)
    for p in sorted(out.iterdir()):
        if p.is_file(): dst.write(p,'授权说明/'+p.name)
    dst.writestr('使用说明.txt','追光看图 v0.28.0\n完整解压后双击 追光看图.exe。请保留 codecs。\n证件照、抠图和模板：证件照.md\nNikon NEF 原始显影：Nikon-NEF.md\n')
with ZipFile(source,'w',ZIP_DEFLATED,compresslevel=7) as dst:
    for p in [root/'README.md',root/'BUILD.md',*sorted((root/'source').rglob('*')),*sorted(docs.rglob('*'))]:
        if p.is_file():
            dst.write(p,p.relative_to(root))
    for p in sorted(out.iterdir()):
        if p.is_file(): dst.write(p,'third-party/'+p.name)
with ZipFile(windows) as z:
    assert not z.testzip() and z.read('追光看图.exe')==exo.read_bytes()
    for p,h in pins.items():
        n='codecs/'+('raw' if p.parent==raw else 'matting')+'/'+p.name
        assert sha256(z.read(n)).hexdigest()==h,n
    for n in newshots:
        assert z.read('screenshots/'+n)[:4]==b'RIFF'
with ZipFile(source) as z:
    assert not z.testzip() and {'source/idphoto_matte.go','source/web/id-matte-worker.js','source/rebuild_raw_batch.go'}.issubset(z.namelist())
print('EXE',sha256(exo.read_bytes()).hexdigest())
