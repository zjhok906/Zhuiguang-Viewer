$ErrorActionPreference='Stop'
if($env:OS -ne 'Windows_NT'){throw 'Native Windows required'}
$repo=(Resolve-Path (Join-Path $PSScriptRoot '..')).Path
$root=Join-Path $env:RUNNER_TEMP 'zg-v0284-final'
$runtime=Join-Path $root 'runtime'; $proof=Join-Path $root 'proof'; $helper=Join-Path $root 'helper'
New-Item -ItemType Directory -Path $runtime,$proof,$helper -Force|Out-Null
function AssertHash([string]$Path,[string]$Expected){
 $h=(Get-FileHash -LiteralPath $Path -Algorithm SHA256).Hash.ToLowerInvariant()
 if($h -ne $Expected){throw "HASH MISMATCH $Path $h"}
}
$manifest=Get-Content -Raw (Join-Path $repo 'qa/psd16-candidate-manifest.json')|ConvertFrom-Json -AsHashtable
$manifest.files['source/web/index.html']='273a98154ac44c8f41a9c009ee3f5527edd831824238023560795995ddedcc51'
foreach($p in $manifest.files.Keys){AssertHash (Join-Path $repo $p) $manifest.files[$p]}
$all=@(Get-ChildItem -LiteralPath (Join-Path $repo 'source') -File -Recurse|ForEach-Object{[IO.Path]::GetRelativePath($repo,$_.FullName).Replace([IO.Path]::DirectorySeparatorChar,[char]'/')})
$expected=@($manifest.files.Keys|Where-Object {$_ -like 'source/*'})
if($null -ne (Compare-Object ($all|Sort-Object) ($expected|Sort-Object))){throw 'Unexpected source tree'}
AssertHash (Join-Path $repo 'README.md') '8c97b1d0c0ee3b172e003348d5776ef84a1be8674ba2bd52d0ffe1762db093b4'
AssertHash (Join-Path $repo 'RELEASE-NOTES-0.28.4.md') '818a55059332546bbc0da59d91660c8e4a0c0d3632b340ee1010cc3c8a9d089e'
Write-Output 'EXACT_V0284_SOURCE: all prior 113 paths, only known about HTML change; docs pinned.'
$zip=Join-Path $root 'formal.zip'
Invoke-WebRequest 'https://github.com/zjhok906/Zhuiguang-Viewer/releases/download/v0.28.3/Zhuiguang-v0.28.3-Windows-x64.zip' -OutFile $zip
AssertHash $zip '0080cd7dd56c5af2bf0d4b105cd26121adff67dc09d5f60bcf6e144982959ee9'
Expand-Archive -LiteralPath $zip -DestinationPath $runtime
$pins=@{
'codecs/photocraft-cli.exe'='d8f8418cd896618dda44d313d6ab6deaf95a17c90aaedcbfacebf10b586f5849'
'codecs/raw/dcraw_emu.exe'='e616f9d176b7abf20c1046e79da86c10ad65c6a56500052c0e43bbfe85c6ad55'
'codecs/raw/libraw.dll'='94b2ad5ea4a4080dbb07b7ab644e1ddccbb9911166ea35fac71276454f608434'
'codecs/matting/modnet-portrait.onnx'='07c308cf0fc7e6e8b2065a12ed7fc07e1de8febb7dc7839d7b7f15dd66584df9'
'codecs/matting/ort-wasm-simd-threaded.mjs'='30dd851d9c00622940500f71ddd2ff8820c5cb65270816080175b958705385a8'
'codecs/matting/ort-wasm-simd-threaded.wasm'='71aef04959c5c1b6de461b6538e2058e306610034a85aad2742d0c7fd4533fe4'
'codecs/matting/ort.wasm.min.js'='65e09376df69107e881b5c34d2d37aed333a366b6d941073ec518168e269b87d'
}
foreach($p in $pins.Keys){AssertHash (Join-Path $runtime $p) $pins[$p]}
$env:CGO_ENABLED='0';$env:GOOS='windows';$env:GOARCH='amd64';$env:GOAMD64='v1'
$version=go version
if($LASTEXITCODE -ne 0 -or $version -notmatch 'go1\.24\.13 windows/amd64'){throw 'wrong Go version'}
$exe=Join-Path $runtime '追光看图.exe'
Push-Location (Join-Path $repo 'source')
try{
 go build -buildvcs=false -trimpath -ldflags='-H windowsgui -s -w' -o $exe .
 if($LASTEXITCODE -ne 0){throw 'Native v0.28.4 build failed'}
}finally{Pop-Location}
$hash=(Get-FileHash -LiteralPath $exe).Hash.ToLowerInvariant()
if($hash -eq $manifest.candidate_pe_sha256){throw 'Expected new embedded version to change PE'}
Write-Output "EXACT_V0284_NATIVE_PE $hash $((Get-Item -LiteralPath $exe).Length)"
# Temporary QA package, not release artifact: exact reopened PE and runtime pin.
$package=Join-Path $root 'candidate-v0284-qa.zip'
Compress-Archive -Path (Join-Path $runtime '*') -DestinationPath $package -CompressionLevel Optimal
$opened=Join-Path $root 'reopened'
Expand-Archive -LiteralPath $package -DestinationPath $opened
$finalExe=Join-Path $opened '追光看图.exe'
AssertHash $finalExe $hash
foreach($p in $pins.Keys){AssertHash (Join-Path $opened $p) $pins[$p]}
Write-Output 'V0284_REOPENED_PACKAGE_PE_AND_7_RUNTIME_PINS_OK'
# Reuse previously executed native loopback with the new version and hash,
# injecting a served-HTML assertion only in ephemeral test files.
$manifest.candidate_pe_sha256=$hash
$manifest|ConvertTo-Json -Depth 20|Set-Content -LiteralPath (Join-Path $helper 'psd16-candidate-manifest.json') -Encoding utf8NoBOM
$cjs=Get-Content -Raw -LiteralPath (Join-Path $repo 'qa/verify-psd16-loopback.cjs')
$needle='url=new URL(line);'
if($cjs.IndexOf($needle) -lt 0){throw 'prior exact loopback missing expected hook'}
$addition=@'
url=new URL(line); const html=await (await fetch(url,{signal:AbortSignal.timeout(12000)})).text(); assert.ok(html.includes('<p class="about-version">v0.28.4 · Windows 免安装版</p>')); assert.ok(!html.includes('v0.25 · Windows 免安装试用版')); console.log('NATIVE_ABOUT_V0284_OK');
'@
$cjs=$cjs.Replace($needle,$addition)
Set-Content -LiteralPath (Join-Path $helper 'verify-v0284.cjs') -Value $cjs -Encoding utf8NoBOM
node (Join-Path $helper 'verify-v0284.cjs') $finalExe (Join-Path $repo 'transparent.psd') $proof
if($LASTEXITCODE -ne 0){throw 'Native v0.28.4 reopened package loopback failed'}
Write-Output 'V0284_VERSION_ONLY_NATIVE_QA_COMPLETE; no release or artifact publishing'
