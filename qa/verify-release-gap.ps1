# Proposed follow-up only: use a separate QA branch at 52a1d2f, no release.
$ErrorActionPreference='Stop'
if($env:OS -ne 'Windows_NT'){throw 'Native Windows required'}
$repo=(Resolve-Path (Join-Path $PSScriptRoot '..')).Path
$root=Join-Path $env:RUNNER_TEMP 'zg-release-gap'
$runtime=Join-Path $root 'runtime'
$samples=Join-Path $root 'samples'
$proof=Join-Path $root 'proof'
New-Item -ItemType Directory -Path $root,$runtime,$samples,$proof -Force|Out-Null
function AssertHash([string]$Path,[string]$Expected){
 $hash=(Get-FileHash -LiteralPath $Path -Algorithm SHA256).Hash.ToLowerInvariant()
 if($hash -ne $Expected){throw "HASH MISMATCH $Path : $hash"}
 Write-Output "HASH_OK $([IO.Path]::GetFileName($Path)) $hash"
}
$manifest=Get-Content -Raw (Join-Path $repo 'qa/psd16-candidate-manifest.json')|ConvertFrom-Json -AsHashtable
foreach($p in $manifest.files.Keys){AssertHash (Join-Path $repo $p) $manifest.files[$p]}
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
$p3=Join-Path $samples 'DisplayP3.zip'
Invoke-WebRequest 'https://registry.color.org/rgb-registry/profiles/DisplayP3.zip' -OutFile $p3
AssertHash $p3 '9e4bd457d5493382c34a852e9747f69a6a4fff45462f422dfb59e6051dcf1613'
$cmyk=Join-Path $samples 'cmyk.icc'
Invoke-WebRequest 'https://raw.githubusercontent.com/saucecontrol/Compact-ICC-Profiles/bdd84663061bc4ae95ca70decff54f581e27f702/profiles/CGATS001Compat-v2-micro.icc' -OutFile $cmyk
if((git hash-object $cmyk).Trim() -ne 'b5a73495bfc7509837b300800d8197d94e83fab7'){throw 'CMYK CC0 profile pin mismatch'}
AssertHash $cmyk '73e1ba37d2bad5bab2a964f40a9eed96209666efc067c3322626214bbef234a0'
python -m pip install --disable-pip-version-check Pillow==11.3.0
if($LASTEXITCODE -ne 0){throw 'Pillow setup failed'}
python (Join-Path $PSScriptRoot 'fixtures.py') --out $samples --display-zip $p3 --cmyk-icc $cmyk
if($LASTEXITCODE -ne 0){throw 'Synthetic fixture verification failed'}
# Published CC0 original byte-identical to raw.pixls.us ID4611; official GitHub
# release asset metadata id573673821 supplied independent SHA256 and exact size.
$raw=Join-Path $samples 'Canon-EOS-R.CR3'
Invoke-WebRequest 'https://github.com/tellodaniel/revelraw-sample-raw-files/releases/download/v1/Canon-EOS-R.CR3' -OutFile $raw
if((Get-Item -LiteralPath $raw).Length -ne 29045112){throw 'Canon sample size mismatch'}
AssertHash $raw 'cfd118af4477ef37538eb953421572a7a5c80694e59764049223107cc0c9ae83'
$env:CGO_ENABLED='0';$env:GOOS='windows';$env:GOARCH='amd64';$env:GOAMD64='v1'
$env:ZG_TEST_WINDOWS_CODEC=Join-Path $runtime 'codecs/photocraft-cli.exe'
$env:ZG_TEST_PHOTOCRAFT=$env:ZG_TEST_WINDOWS_CODEC
$env:ZG_TEST_CMYK_JPEG=Join-Path $samples 'cmyk-patches.jpg'
$env:ZG_TEST_PORTRAIT=Join-Path $samples 'oriented-rgb.jpg'
$env:ZHUIGUANG_TEST_PORTRAIT=$env:ZG_TEST_PORTRAIT
$env:ZHUIGUANG_TEST_RAW=$raw
$env:ZHUIGUANG_TEST_P3_PSD=Join-Path $samples 'display-p3.psd'
$env:ZHUIGUANG_TEST_P3_ICC=Join-Path $samples 'display-p3.icc'
$env:ZHUIGUANG_PSD_PROOF_DIR=$proof
# Go test binary itself must sit beside codecs/raw, because rawRebuildHelper()
# checks os.Executable() sibling path on Windows. Merely setting env will FAIL.
Push-Location (Join-Path $repo 'source')
try{
 $candidate=Join-Path $runtime '追光看图.exe'
 go build -buildvcs=false -trimpath -ldflags='-H windowsgui -s -w' -o $candidate .
 if($LASTEXITCODE -ne 0){throw 'Candidate build failed'}
 AssertHash $candidate '7339a9fb97586253e868d0162b799a5f249da02e8aba43e3201771ce70775a98'
 $testExe=Join-Path $runtime 'gap-tests.exe'
 go test -c -buildvcs=false -o $testExe .
 if($LASTEXITCODE -ne 0){throw 'Test compile failed'}
 $required=@('TestPinnedWindowsCodecVerifiesExactRelease','TestPSD16ExternalDisplayP3Fixture','TestOriginalOrientedPortraitMetadata','TestPortraitICCForTIFFAndBMP','TestPublicCameraRAWOriginalView','TestStudioPhotoCraftRealEngine','TestStudioPhotoCraftRealICC','TestStudioProBatchSkipsHandTunedAndLocked')
 $regex='^('+($required -join '|')+')$'
 $log=Join-Path $proof 'release-gap-tests.log'
 & $testExe '-test.v' '-test.count=1' "-test.run=$regex" '-test.timeout=10m'|Tee-Object -FilePath $log
 if($LASTEXITCODE -ne 0){throw 'Gap tests failed'}
 foreach($t in $required){if(-not (Select-String -LiteralPath $log -Pattern ('^--- PASS: '+[regex]::Escape($t)+' \('))){throw "Missing explicit gap pass $t"}}
 if(Select-String -LiteralPath $log -Pattern '^--- SKIP:'){throw 'Required gap skipped'}
 AssertHash (Join-Path $proof 'display-p3.png') '03c6f2ee74fb82aca2b4108e6981e4a2143e81cabc367b67a6f9783e1c4a5b31'
 AssertHash (Join-Path $proof 'display-p3.tif') '112ff66c70dec2f38713050c7d6d0b418ce79c8f61728d5bdd70e479298331e0'
 Write-Output 'REQUIRED_8_GAPS_PASS; native portable codecs verified; no artifact publishing'
 # Repack candidate solely in runner temp, omit test executable, and re-open it.
 Remove-Item -LiteralPath $testExe -Force
 $package=Join-Path $root 'candidate-package.zip'
 Compress-Archive -Path (Join-Path $runtime '*') -DestinationPath $package -CompressionLevel Optimal
 $opened=Join-Path $root 'candidate-reopened'
 Expand-Archive -LiteralPath $package -DestinationPath $opened
 AssertHash (Join-Path $opened '追光看图.exe') '7339a9fb97586253e868d0162b799a5f249da02e8aba43e3201771ce70775a98'
 foreach($p in $pins.Keys){AssertHash (Join-Path $opened $p) $pins[$p]}
 Write-Output 'REOPENED_PACKAGE_NATIVE_PE_AND_7_RUNTIME_PINS_OK'

}finally{Pop-Location}
