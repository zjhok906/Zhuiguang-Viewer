# Reused fixture preparation and actual old successful native browser paths.
$ErrorActionPreference='Stop'
$repo=(Resolve-Path (Join-Path $PSScriptRoot '..')).Path
$root=Join-Path $env:RUNNER_TEMP 'zg-release-gap'
# Runtime is already verified, and candidate PE rebuilt by verify-release-gap.ps1.
Push-Location (Join-Path $repo 'source')
try {
if(Test-Path 'build/win'){throw 'isolated checkout expected, unexpected existing build/win'}
New-Item -ItemType Directory -Force -Path 'build'|Out-Null
Copy-Item -LiteralPath (Join-Path $root 'candidate-reopened') -Destination 'build/win' -Recurse
$exe=(Resolve-Path 'build/win/追光看图.exe').Path
if((Get-FileHash $exe).Hash.ToLowerInvariant() -ne '7339a9fb97586253e868d0162b799a5f249da02e8aba43e3201771ce70775a98'){throw 'browser PE hash differs'}
$env:ZG_FIXTURE=(go mod download -json github.com/esimov/pigo@v1.4.6 | ConvertFrom-Json).Dir
if($LASTEXITCODE -ne 0 -or !$env:ZG_FIXTURE){throw 'Missing fixture module'}
$env:ZG_FIXTURE=Join-Path $env:ZG_FIXTURE 'testdata/sample.jpg'
if((Get-FileHash $env:ZG_FIXTURE).Hash -ne '09ee4f7085e1eee6f48d3a2b11791c4c008e2dc0c6b2b2462067104e3030915e'){throw 'Fixture mismatch'}
$env:ZG_FIXTURE_DIR="$root/samples"
@'
import os
from pathlib import Path
from PIL import Image
source = Image.open(os.environ['ZG_FIXTURE']).convert('RGB')
tile = source.resize((960, 1200), Image.Resampling.LANCZOS)
dest = Path(os.environ['ZG_FIXTURE_DIR'])
single = Image.new('RGB', (1600, 2300), (225, 228, 235))
single.paste(tile, (320, 400))
single.save(dest/'single.jpg', quality=94)
group = Image.new('RGB', (2800, 2100), (225, 228, 235))
group.paste(tile, (300, 360))
group.paste(tile, (1550, 460))
group.save(dest/'group.jpg', quality=94)
'@ | python -
if($LASTEXITCODE -ne 0){throw 'Fixture composition failed'}
Invoke-WebRequest 'https://raw.githubusercontent.com/scikit-image/scikit-image/v0.25.2/skimage/data/astronaut.png' -OutFile "$root/samples/nasa.png"
if((Get-FileHash "$root/samples/nasa.png").Hash -ne '88431cd9653ccd539741b555fb0a46b61558b301d4110412b5bc28b5e3ea6cb5'){throw 'Public matte photo hash mismatch'}
@'
from pathlib import Path
from PIL import Image
import os
p=Path(os.environ['ZG_FIXTURE_DIR'])
im=Image.open(p/'nasa.png').convert('RGB').crop((105,0,350,306)).resize((980,1224),Image.Resampling.LANCZOS)
canvas=Image.new('RGB',(1400,1670),(201,193,180))
canvas.paste(im,(188,220))
canvas.save(p/'NASA-demo.jpg',quality=94)
'@ | python -
if($LASTEXITCODE -ne 0){throw 'Matte test photo preparation failed'}
npm install --no-save --ignore-scripts playwright@1.62.1
if($LASTEXITCODE -ne 0){throw 'Playwright setup failed'}
$env:ZG_TEST_EDGE="${env:ProgramFiles(x86)}\Microsoft\Edge\Application\msedge.exe"
if(-not (Test-Path $env:ZG_TEST_EDGE)){throw 'Windows Edge not available'}
$env:ZG_CHROME=$env:ZG_TEST_EDGE
$env:ZG_ID_GROUP="$root/samples/group.jpg"
$env:ZG_BIN=(Resolve-Path 'build/win/追光看图.exe').Path
$env:ZG_TEST_PHOTOCRAFT='bundled'
$env:ZG_TEST_DECODER_FIXTURE="$root/samples/decoder-fixture.tif"
[IO.File]::WriteAllBytes($env:ZG_TEST_DECODER_FIXTURE,[Convert]::FromBase64String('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'))
node qa-idphoto.cjs "$root/samples/single.jpg"
if($LASTEXITCODE -ne 0){throw 'Certificate workflow failed'}
$nikon=@{
  '6617'='c13a8675294456b9c979e6c1e556951654f35377b2870af2874bfb556f21ce40'
  '6616'='82df041542b8d328738443bb5ff3373b396e406ecc8cbe7dc3b35252790c53e7'
  '6618'='ea8b093cd11c946c5eeb501b775859e8e617ce1d79577abc41b233c339e4004c'
}
foreach($id in $nikon.Keys){
  $f="$root/samples/$id.NEF"
  Invoke-WebRequest "https://raw.pixls.us/getfile.php/$id/nice/Nikon%20-%20Z%208%20-%208bit%208bit%20compressed%20%283%3A2%29.NEF" -OutFile $f
  if((Get-FileHash $f).Hash -ne $nikon[$id]){throw "Nikon sample hash mismatch: $id"}
}
$env:ZG_RAW_QA_SCREENSHOT="$root/proof/raw-batch.png"
node qa-raw-batch.cjs $env:ZG_BIN "$root/samples" $env:ZG_TEST_EDGE snapshot
if($LASTEXITCODE -ne 0){throw 'Combined native RAW workflow failed'}
node qa-id-matte.cjs "$root/samples/NASA-demo.jpg" "$root/proof/id-photo-matte.png"
if($LASTEXITCODE -ne 0){throw 'Offline person matting workflow failed'}
foreach($f in @('qa-workflow.cjs','qa-replace.cjs','qa-control.cjs','qa-studio.cjs','qa-model.cjs','qa-buttons.cjs','qa-menus.cjs')){
  Write-Output "RUN $f"
  node $f "$root/samples/single.jpg"
  if($LASTEXITCODE -ne 0){throw "FAILED $f"}
}
Get-FileHash $env:ZG_BIN | Format-List


Write-Output 'RELEASE_CANDIDATE_UI_PATHS_PASS (no artifact publishing)'
}finally{Pop-Location}
