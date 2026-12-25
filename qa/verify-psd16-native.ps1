$ErrorActionPreference='Stop'
if($env:OS -ne 'Windows_NT'){throw 'requires actual native Windows runner'}
$root=(Resolve-Path (Join-Path $PSScriptRoot '..')).Path
$manifest=Get-Content -Raw (Join-Path $PSScriptRoot 'psd16-candidate-manifest.json') | ConvertFrom-Json -AsHashtable
$proof=Join-Path $env:RUNNER_TEMP 'psd16-exact-candidate'
New-Item -ItemType Directory -Path $proof -Force | Out-Null
$got=@{}
# Check every source byte including embedded web assets, support assets and tests,
# as well as absence of extra source files that could alter compilation.
foreach($p in $manifest.files.Keys){
  $file=Join-Path $root $p
  if(-not (Test-Path -LiteralPath $file -PathType Leaf)){throw "missing $p"}
  $h=(Get-FileHash -LiteralPath $file -Algorithm SHA256).Hash.ToLowerInvariant()
  if($h -ne $manifest.files[$p]){throw "SHA mismatch $p"}
  $got[$p]=$h
}
$all=@(Get-ChildItem -LiteralPath (Join-Path $root 'source') -File -Recurse | ForEach-Object { [IO.Path]::GetRelativePath($root,$_.FullName).Replace([IO.Path]::DirectorySeparatorChar,[char]'/') })
$expected=@($manifest.files.Keys | Where-Object {$_ -like 'source/*'})
if($null -ne (Compare-Object ($all|Sort-Object) ($expected|Sort-Object))){throw 'unexpected files in source'}
Write-Output "EXACT_SOURCE_OK $($got.Count) $($manifest.candidate_source_zip_sha256)"
$env:CGO_ENABLED='0';$env:GOOS='windows';$env:GOARCH='amd64';$env:GOAMD64='v1'
$env:ZHUIGUANG_PSD_PROOF_DIR=$proof
Push-Location (Join-Path $root 'source')
try {
  $envInfo=go env GOOS GOARCH CGO_ENABLED
  if($LASTEXITCODE -ne 0 -or ($envInfo -join ',') -ne 'windows,amd64,0'){throw 'wrong native target'}
  $ver=go version
  if($LASTEXITCODE -ne 0 -or $ver -notmatch 'go1\.24\.13 windows/amd64'){throw 'wrong Go runtime'}
  Write-Output $ver
  $testlog=Join-Path $proof 'go-test.jsonl'
  go test -json -count=1 -buildvcs=false ./... | Tee-Object -FilePath $testlog
  if($LASTEXITCODE -ne 0){throw 'native Go suite failed'}
  $records=@(Get-Content -LiteralPath $testlog | ForEach-Object {$_ | ConvertFrom-Json})
  $required=@('TestPSD16RGBExactBatchProfile','TestPSD16RGBExactTIFF','TestPSD16MalformedICCExplicitFailure','TestRegressionPSDOriginalPrecisionAndNotPlaceholder','TestRegressionPSDRebuildSimpleRasterWithoutMerged','TestIndReviewTransparentPSD','TestIndReviewZipStreaming','TestIndReviewICCStructure','TestIndReviewSizeBounds','TestIndReviewSavedSelectionNotTransparency','TestIndReviewMergedTransparencyMarkers','TestIndReviewGlobalTagPadding','TestIndReviewGlobalTagPaddingInvalid','TestIndReviewGlobalMaskOmitted')
  foreach($name in $required){
    if(-not ($records | Where-Object {$_.Test -eq $name -and $_.Action -eq 'pass'})){throw "required native test absent or skipped: $name"}
  }
  $skips=@($records|Where-Object {$_.Action -eq 'skip' -and $_.Test}|ForEach-Object {$_.Test})
  Write-Output "REQUIRED_14_PASS; explicit optional skips: $($skips -join ', ')"
  foreach($format in @('png','tif')){
    $out=Join-Path $proof "transparent.$format"
    if(-not (Test-Path -LiteralPath $out)){throw "missing independently compared $format"}
    $hash=(Get-FileHash -LiteralPath $out).Hash.ToLowerInvariant()
    $expectedHash=$manifest["fixture_"+$format+"_sha256"]
    if($hash -ne $expectedHash){throw "independently compared binary $format differs; investigate pixels/ICC before shipping"}
    Write-Output "EXACT_OUTPUT $format $hash"
  }
  $exe=Join-Path $proof 'candidate.exe'
  go build -buildvcs=false -trimpath -ldflags='-H windowsgui -s -w' -o $exe .
  if($LASTEXITCODE -ne 0){throw 'native PE build failed'}
  $pe=(Get-FileHash -LiteralPath $exe).Hash.ToLowerInvariant()
  if($pe -ne $manifest.candidate_pe_sha256){throw "native PE differs from exact cross-build candidate; investigate LF and runtime flags: $pe"}
  Write-Output "EXACT_NATIVE_PE $pe"
  node (Join-Path $PSScriptRoot 'verify-psd16-loopback.cjs') $exe (Join-Path $root 'transparent.psd') $proof
  if($LASTEXITCODE -ne 0){throw 'native executable loopback failed'}
  Write-Output 'NATIVE_CANDIDATE_QA_COMPLETE; no release/artifact publishing.'
} finally {
  Pop-Location
}
