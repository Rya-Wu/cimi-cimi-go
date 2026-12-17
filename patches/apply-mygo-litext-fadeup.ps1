# Applies Litext-style fade-up and per-unit fade stagger to the resolved
# egoist/mygo module. Re-run after `go mod download` refreshes mygo.
$ErrorActionPreference = "Stop"
$root = Join-Path $env:USERPROFILE "go\pkg\mod\github.com\egoist\mygo@v0.8.4-0.20261108082913-9233663736ca\ui\markdown"
$spans = Join-Path $root "spans.go"
$reveal = Join-Path $root "reveal.go"
foreach ($f in @($spans, $reveal)) {
  if (-not (Test-Path $f)) { throw "missing $f" }
  attrib -R $f | Out-Null
}

$src = Get-Content -Raw -LiteralPath $spans
$src = $src.Replace("BaselineShift = -(1 - alpha) * 3.5", "BaselineShift = -(1 - alpha) * 6")
$needle = @'
		sp.Color = sp.Color.Alpha(alpha)
		sp.Background = sp.Background.Alpha(alpha)
	}
	if sb.fade != nil {
'@
$insert = @'
		sp.Color = sp.Color.Alpha(alpha)
		sp.Background = sp.Background.Alpha(alpha)
		// Rise into place while fading in (Litext LTXFadeUpAnimator-style).
		sp.BaselineShift = -(1 - alpha) * 6
	}
	if sb.fade != nil {
'@
if ($src -notmatch 'BaselineShift = -\(1 - alpha\) \* 6') {
  if (-not $src.Contains($needle)) { throw "spans.go pattern not found" }
  $src = $src.Replace($needle, $insert)
}
$utf8 = New-Object System.Text.UTF8Encoding $false
[System.IO.File]::WriteAllText($spans, $src, $utf8)

$rev = Get-Content -Raw -LiteralPath $reveal
$old = @'
		age := now.Sub(marks[lo-1].t)
		a := float32(age) / float32(fade)
		// Quantized, so that the spans of text alike stay one.
		return min(1, float32(int(easeOut(a)*16))/16)
'@
$new = @'
		base := marks[lo-1].at
		age := now.Sub(marks[lo-1].t)
		// Stagger units that arrived in the same frame so the leading edge
		// is a gradient, not one alpha for the whole batch (Litext ~14ms,
		// capped at ~160ms).
		if src > base && base >= 0 && base < len(rs.src) && src <= len(rs.src) {
			units := utf8.RuneCountInString(rs.src[base:src])
			delay := time.Duration(units) * 14 * time.Millisecond
			if delay > 160*time.Millisecond {
				delay = 160 * time.Millisecond
			}
			age -= delay
		}
		a := float32(age) / float32(fade)
		// 32 levels, matching Litext alphaLevels.
		return min(1, float32(int(easeOut(a)*32))/32)
'@
if ($rev -notmatch 'easeOut\(a\)\*32') {
  if (-not $rev.Contains($old)) { throw "reveal.go fadeAt pattern not found" }
  $rev = $rev.Replace($old, $new)
}
[System.IO.File]::WriteAllText($reveal, $rev, $utf8)
Write-Host "applied Litext fade-up and stagger"
