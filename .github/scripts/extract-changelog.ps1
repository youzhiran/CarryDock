param(
    [string]$ChangelogPath = "CHANGELOG.md",
    [string]$Tag = "",
    [string]$Version = "",
    [string]$BuildNum = "",
    [string]$BuildTime = "",
    [string]$IsPrerelease = "false",
    [string]$Repository = "",
    [string]$OutputPath = "dist/release-notes.md"
)

Set-StrictMode -Version Latest
$ErrorActionPreference = "Stop"

$utf8NoBom = New-Object System.Text.UTF8Encoding($false)
$unreleasedZh = -join [char[]]@(0x672A, 0x53D1, 0x5E03)
$prereleaseNoticeLabel = -join [char[]]@(0x6CE8, 0x610F)
$prereleaseNoticeBody = -join [char[]]@(0xFF1A, 0x6B64, 0x7248, 0x672C, 0x4E3A, 0x6D4B, 0x8BD5, 0x7248, 0xFF0C, 0x672A, 0x7ECF, 0x9A8C, 0x8BC1, 0xFF0C, 0x8BF7, 0x8C28, 0x614E, 0x4F7F, 0x7528, 0x3002)
$prereleaseSinceHeadingPrefix = -join [char[]]@(0x9884, 0x53D1, 0x5E03, 0x66F4, 0x65B0, 0x65E5, 0x5FD7, 0xFF08, 0x81EA, 0x0020)
$prereleaseSinceHeadingSuffix = -join [char[]]@(0x0020, 0x4EE5, 0x6765, 0xFF09)
$prereleaseRecentHeading = -join [char[]]@(0x9884, 0x53D1, 0x5E03, 0x66F4, 0x65B0, 0x65E5, 0x5FD7, 0xFF08, 0x6700, 0x8FD1, 0x63D0, 0x4EA4, 0xFF09)
$noNewCommitsPrefix = -join [char[]]@(0x6682, 0x65E0, 0x65B0, 0x589E, 0x4EE3, 0x7801, 0x63D0, 0x4EA4)
$sameAsPrefix = -join [char[]]@(0xFF08, 0x4E0E, 0x0020)
$sameAsSuffix = -join [char[]]@(0x0020, 0x4E00, 0x81F4, 0xFF09)
$fullCompareLabel = -join [char[]]@(0x5B8C, 0x6574, 0x53D8, 0x66F4, 0x5BF9, 0x6BD4)

function Invoke-GitUtf8 {
    param([string[]]$GitArgs)
    $psi = New-Object System.Diagnostics.ProcessStartInfo
    $psi.FileName = "git"
    $escaped = foreach ($a in $GitArgs) {
        if ($a -match '[\s"]') {
            '"' + ($a -replace '"', '\"') + '"'
        } else {
            $a
        }
    }
    $psi.Arguments = [string]::Join(" ", $escaped)
    $psi.UseShellExecute = $false
    $psi.RedirectStandardOutput = $true
    $psi.RedirectStandardError = $true
    $psi.StandardOutputEncoding = $utf8NoBom
    $psi.StandardErrorEncoding = $utf8NoBom
    $psi.WorkingDirectory = (Get-Location).Path

    $proc = New-Object System.Diagnostics.Process
    $proc.StartInfo = $psi
    [void]$proc.Start()
    $stdout = $proc.StandardOutput.ReadToEnd()
    $stderr = $proc.StandardError.ReadToEnd()
    $proc.WaitForExit()
    return [PSCustomObject]@{
        ExitCode = $proc.ExitCode
        StdOut   = $stdout
        StdErr   = $stderr
    }
}

function Build-PrereleaseNotesFromGit {
    param(
        [string]$CurrentTag,
        [string]$Repo
    )

    # 1. Prefer the nearest ancestor stable tag (v* without '-') excluding CurrentTag
    $baseTag = ""
    $describeStableArgs = @("describe", "--tags", "--abbrev=0", "--match", "v*", "--exclude", "*-*")
    if (-not [string]::IsNullOrWhiteSpace($CurrentTag)) {
        $describeStableArgs += @("--exclude", $CurrentTag)
    }
    $describeStableArgs += "HEAD"
    $res = Invoke-GitUtf8 -GitArgs $describeStableArgs
    if ($res.ExitCode -eq 0 -and -not [string]::IsNullOrWhiteSpace($res.StdOut)) {
        $baseTag = $res.StdOut.Trim()
    }

    # 2. Fallback to any nearest ancestor v* tag excluding CurrentTag
    if ([string]::IsNullOrWhiteSpace($baseTag)) {
        $describeAnyArgs = @("describe", "--tags", "--abbrev=0", "--match", "v*")
        if (-not [string]::IsNullOrWhiteSpace($CurrentTag)) {
            $describeAnyArgs += @("--exclude", $CurrentTag)
        }
        $describeAnyArgs += "HEAD"
        $res = Invoke-GitUtf8 -GitArgs $describeAnyArgs
        if ($res.ExitCode -eq 0 -and -not [string]::IsNullOrWhiteSpace($res.StdOut)) {
            $baseTag = $res.StdOut.Trim()
        }
    }

    # 3. Collect commit entries (prefer --no-merges, fallback to including merges if empty)
    $rawLog = ""
    if (-not [string]::IsNullOrWhiteSpace($baseTag)) {
        $range = "$baseTag..HEAD"
        $logRes = Invoke-GitUtf8 -GitArgs @("-c", "i18n.logOutputEncoding=utf-8", "log", "--no-merges", "--pretty=format:%h%x09%s", $range)
        if ($logRes.ExitCode -eq 0) {
            $rawLog = $logRes.StdOut
        }
        if ([string]::IsNullOrWhiteSpace($rawLog)) {
            $logRes = Invoke-GitUtf8 -GitArgs @("-c", "i18n.logOutputEncoding=utf-8", "log", "--pretty=format:%h%x09%s", $range)
            if ($logRes.ExitCode -eq 0) {
                $rawLog = $logRes.StdOut
            }
        }
    } else {
        $logRes = Invoke-GitUtf8 -GitArgs @("-c", "i18n.logOutputEncoding=utf-8", "log", "-n", "30", "--no-merges", "--pretty=format:%h%x09%s", "HEAD")
        if ($logRes.ExitCode -eq 0) {
            $rawLog = $logRes.StdOut
        }
    }

    $commitLines = New-Object System.Collections.Generic.List[string]
    if (-not [string]::IsNullOrWhiteSpace($rawLog)) {
        foreach ($line in ($rawLog -split "`r?`n")) {
            if ([string]::IsNullOrWhiteSpace($line)) {
                continue
            }
            $parts = $line -split "`t", 2
            if ($parts.Count -eq 2) {
                $hash = $parts[0].Trim()
                $subject = $parts[1].Trim()
                if (-not [string]::IsNullOrWhiteSpace($subject)) {
                    $commitLines.Add("- $subject (``$hash``)")
                }
            } else {
                $commitLines.Add("- $($line.Trim())")
            }
        }
    }

    $bodyLines = New-Object System.Collections.Generic.List[string]
    $bodyLines.Add("> **$prereleaseNoticeLabel**$prereleaseNoticeBody")
    $bodyLines.Add("")
    if (-not [string]::IsNullOrWhiteSpace($baseTag)) {
        $bodyLines.Add("### $prereleaseSinceHeadingPrefix``$baseTag``$prereleaseSinceHeadingSuffix")
    } else {
        $bodyLines.Add("### $prereleaseRecentHeading")
    }
    $bodyLines.Add("")

    if ($commitLines.Count -gt 0) {
        foreach ($cl in $commitLines) {
            $bodyLines.Add($cl)
        }
    } else {
        if (-not [string]::IsNullOrWhiteSpace($baseTag)) {
            $bodyLines.Add("- $noNewCommitsPrefix$sameAsPrefix``$baseTag``$sameAsSuffix")
        } else {
            $bodyLines.Add("- $noNewCommitsPrefix")
        }
    }

    if (-not [string]::IsNullOrWhiteSpace($Repo) -and -not [string]::IsNullOrWhiteSpace($baseTag) -and -not [string]::IsNullOrWhiteSpace($CurrentTag) -and $CurrentTag.StartsWith("v")) {
        $escapedBase = [System.Uri]::EscapeDataString($baseTag)
        $escapedCur = [System.Uri]::EscapeDataString($CurrentTag)
        $bodyLines.Add("")
        $bodyLines.Add("**$fullCompareLabel**: https://github.com/$Repo/compare/$escapedBase...$escapedCur")
    }

    return [PSCustomObject]@{
        BaseTag = $baseTag
        Count   = $commitLines.Count
        Body    = ([string]::Join("`n", $bodyLines)).Trim()
    }
}

function Normalize-VersionKey {
    param([string]$Raw)
    if ([string]::IsNullOrWhiteSpace($Raw)) {
        return ""
    }
    $s = $Raw.Trim()
    if ($s -match '^\[([^\]]+)\]') {
        $s = $Matches[1].Trim()
    } else {
        $s = ($s -split '\s+-\s+|\s+', 2)[0].Trim()
    }
    if ($s -match '^[vV](?=\d)') {
        $s = $s.Substring(1)
    }
    return $s
}

function Strip-HtmlCommentsAndTrim {
    param([string[]]$Lines)
    if (-not $Lines -or $Lines.Count -eq 0) {
        return ""
    }
    $joined = [string]::Join("`n", $Lines)
    $withoutComments = [regex]::Replace($joined, '<!--[\s\S]*?-->', '')
    $cleanLines = $withoutComments -split "`r?`n"

    $start = 0
    while ($start -lt $cleanLines.Count -and [string]::IsNullOrWhiteSpace($cleanLines[$start])) {
        $start++
    }
    $end = $cleanLines.Count - 1
    while ($end -ge $start -and [string]::IsNullOrWhiteSpace($cleanLines[$end])) {
        $end--
    }
    if ($start -gt $end) {
        return ""
    }
    return ([string]::Join("`n", $cleanLines[$start..$end])).Trim()
}

$sections = @()
if (Test-Path -LiteralPath $ChangelogPath) {
    $allLines = [System.IO.File]::ReadAllLines((Resolve-Path -LiteralPath $ChangelogPath).Path, $utf8NoBom)
    $currentKey = $null
    $currentHeading = $null
    $currentLines = New-Object System.Collections.Generic.List[string]

    foreach ($line in $allLines) {
        if ($line -match '^##\s+(.+?)\s*$') {
            if ($null -ne $currentKey) {
                $sections += [PSCustomObject]@{
                    Key     = $currentKey
                    Heading = $currentHeading
                    Body    = Strip-HtmlCommentsAndTrim -Lines $currentLines.ToArray()
                }
            }
            $currentHeading = $Matches[1].Trim()
            $currentKey = Normalize-VersionKey -Raw $currentHeading
            $currentLines.Clear()
        } elseif ($null -ne $currentKey) {
            $currentLines.Add($line)
        }
    }
    if ($null -ne $currentKey) {
        $sections += [PSCustomObject]@{
            Key     = $currentKey
            Heading = $currentHeading
            Body    = Strip-HtmlCommentsAndTrim -Lines $currentLines.ToArray()
        }
    }
}

$cleanTag = Normalize-VersionKey -Raw $Tag
$cleanVer = Normalize-VersionKey -Raw $Version
$fullVer = if (-not [string]::IsNullOrWhiteSpace($cleanVer) -and -not [string]::IsNullOrWhiteSpace($BuildNum)) {
    "$cleanVer+$BuildNum"
} else {
    $cleanVer
}

$isPre = $false
if (-not [string]::IsNullOrWhiteSpace($IsPrerelease)) {
    $isPre = $IsPrerelease.Trim().Equals("true", [System.StringComparison]::OrdinalIgnoreCase)
} elseif ($Version.Contains("-") -or $BuildNum.Contains("-") -or $Tag.Contains("-")) {
    $isPre = $true
}

$matchedSection = $null
$matchedLabel = "fallback"

if ($isPre) {
    $gitNotes = Build-PrereleaseNotesFromGit -CurrentTag $Tag -Repo $Repository
    $matchedSection = [PSCustomObject]@{
        Key  = if (-not [string]::IsNullOrWhiteSpace($gitNotes.BaseTag)) { "git-log:$($gitNotes.BaseTag)..HEAD($($gitNotes.Count))" } else { "git-log:recent($($gitNotes.Count))" }
        Body = $gitNotes.Body
    }
}

if (-not $matchedSection) {
    # 1. Exact match against full tag or Version+BuildNum
    $exactCandidates = @()
    if (-not [string]::IsNullOrWhiteSpace($cleanTag)) { $exactCandidates += $cleanTag }
    if (-not [string]::IsNullOrWhiteSpace($fullVer)) { $exactCandidates += $fullVer }
    foreach ($cand in $exactCandidates) {
        $hit = $sections | Where-Object { $_.Key -ieq $cand -and -not [string]::IsNullOrWhiteSpace($_.Body) } | Select-Object -First 1
        if ($hit) {
            $matchedSection = $hit
            break
        }
    }

    # 2. Match short version (exact Version or unique Version+* entry)
    if (-not $matchedSection -and -not [string]::IsNullOrWhiteSpace($cleanVer)) {
        $hit = $sections | Where-Object { $_.Key -ieq $cleanVer -and -not [string]::IsNullOrWhiteSpace($_.Body) } | Select-Object -First 1
        if (-not $hit) {
            $prefix = "$cleanVer+"
            $prefixHits = @($sections | Where-Object { $_.Key.StartsWith($prefix, [System.StringComparison]::OrdinalIgnoreCase) -and -not [string]::IsNullOrWhiteSpace($_.Body) })
            if ($prefixHits.Count -eq 1) {
                $hit = $prefixHits[0]
            }
        }
        if ($hit) {
            $matchedSection = $hit
        }
    }

    # 3. Fallback to non-empty Unreleased section
    if (-not $matchedSection) {
        $matchedSection = $sections | Where-Object {
            ($_.Key -ieq "unreleased" -or $_.Key -eq $unreleasedZh) -and -not [string]::IsNullOrWhiteSpace($_.Body)
        } | Select-Object -First 1
    }
}

$displayVersion = if (-not [string]::IsNullOrWhiteSpace($fullVer)) {
    $fullVer
} elseif (-not [string]::IsNullOrWhiteSpace($cleanTag)) {
    $cleanTag
} else {
    "dev"
}

$metaLines = New-Object System.Collections.Generic.List[string]
$metaLines.Add("- Version: $displayVersion")
if (-not [string]::IsNullOrWhiteSpace($BuildTime)) {
    $metaLines.Add("- Build Time: $BuildTime")
}

if ($matchedSection) {
    $finalContent = $matchedSection.Body + "`n`n---`n`n### Build Info`n" + ([string]::Join("`n", $metaLines)) + "`n"
} else {
    $finalContent = "CarryDock Windows Release (MyGo Native UI)`n" + ([string]::Join("`n", $metaLines)) + "`n"
}

$outDir = Split-Path -Parent $OutputPath
if (-not [string]::IsNullOrWhiteSpace($outDir) -and -not (Test-Path -LiteralPath $outDir)) {
    New-Item -ItemType Directory -Force -Path $outDir | Out-Null
}
[System.IO.File]::WriteAllText($OutputPath, $finalContent, $utf8NoBom)
$matchedLabel = if ($matchedSection) { $matchedSection.Key } else { "fallback" }
Write-Host ("Generated release notes at {0} (matched={1})" -f $OutputPath, $matchedLabel)
