param([Parameter(Mandatory)][string]$Destination)
$ErrorActionPreference = 'Stop'
$archiveName = 'AvaMedia-FFmpeg-9.0.2-win-x64.zip'
$expected = 'fe0bda3cb4f3f287323a7149e04b2bab14eeb4ab0813888252a7d173da342cc9'
$work = Join-Path $env:RUNNER_TEMP 'acaycut-ffmpeg'
$archive = Join-Path $work $archiveName
New-Item -ItemType Directory -Path $work,$Destination -Force | Out-Null
gh release download media-v1.1.101 --repo mcxen/AvaMedia --pattern $archiveName --dir $work --clobber
if ($LASTEXITCODE -ne 0) { throw 'Could not download the pinned FFmpeg archive.' }
if ((Get-FileHash $archive -Algorithm SHA256).Hash.ToLowerInvariant() -ne $expected) { throw 'FFmpeg archive checksum mismatch.' }
$expanded = Join-Path $work 'expanded'
Expand-Archive -LiteralPath $archive -DestinationPath $expanded -Force
$ffmpeg = Get-ChildItem $expanded -Filter ffmpeg.exe -File -Recurse | Select-Object -First 1
$ffprobe = Get-ChildItem $expanded -Filter ffprobe.exe -File -Recurse | Select-Object -First 1
if (!$ffmpeg -or !$ffprobe) { throw 'FFmpeg or FFprobe missing from the pinned archive.' }
$runtime = $ffmpeg.Directory.FullName
Copy-Item (Join-Path $runtime '*') $Destination -Recurse -Force
Copy-Item (Join-Path $PSScriptRoot '..\THIRD-PARTY-NOTICES.md') (Join-Path $Destination 'THIRD-PARTY-NOTICES.md') -Force
