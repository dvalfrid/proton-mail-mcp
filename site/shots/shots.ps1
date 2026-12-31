#!/usr/bin/env pwsh
# Captures the setup wizard's five steps and the app's Status, Settings and
# About pages, light and dark, into site/img, from
# site/shots/main.go (the real page with invented data). Windows only. Run
# from the repository root after changing the wizard's page:
#
#   ./site/shots/shots.ps1
#
# With -Review <folder>, captures the states the website doesn't show
# (consent, withdrawing, a changed certificate) into that folder instead.
param([string] $Review)
$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.Drawing
Add-Type @"
using System; using System.Runtime.InteropServices;
public static class Shot {
  [DllImport("user32.dll", CharSet=CharSet.Unicode)] public static extern IntPtr FindWindowW(string c, string t);
  [DllImport("user32.dll")] public static extern bool IsWindowVisible(IntPtr h);
  [StructLayout(LayoutKind.Sequential)] public struct RECT { public int L, T, R, B; }
  [DllImport("user32.dll")] public static extern bool GetClientRect(IntPtr h, out RECT r);
  [DllImport("user32.dll")] public static extern bool PrintWindow(IntPtr h, IntPtr hdc, uint f);
  [DllImport("user32.dll")] public static extern bool SetProcessDpiAwarenessContext(IntPtr v);
}
"@
[Shot]::SetProcessDpiAwarenessContext([IntPtr](-4)) | Out-Null

$exe = Join-Path ([IO.Path]::GetTempPath()) 'pmcp-shots.exe'
& go build -o $exe site/shots/main.go
if ($LASTEXITCODE -ne 0) { throw 'build failed' }
$to = if ($Review) { $Review } else { Join-Path $PWD 'site/img' }
New-Item -ItemType Directory -Force $to | Out-Null
$shots = @{ '0' = 'wizard-welcome'; '1' = 'wizard-bridge'; '2' = 'wizard-account'; '3' = 'wizard-claude'; '4' = 'wizard-done'
    'status' = 'app-status'; 'settings' = 'app-settings'; 'about' = 'app-about' }
$names = '0', '1', '2', '3', '4', 'status', 'settings', 'about'
if ($Review) {
    $names = 'bridge-updated', '3', 'claude-yes', 'done-no', 'status-ask', 'status-off', 'status-not-added', 'status-one-app', 'status-down', 'status-smtp', 'status-cert', 'status-suspect', 'status-login', 'settings-ask', 'settings-off', 'settings-withdraw'
    foreach ($n in $names) { if (-not $shots[$n]) { $shots[$n] = $n } }
}
try {
    foreach ($mode in 'light', 'dark') {
        foreach ($step in $names) {
            $p = Start-Process $exe -ArgumentList $step, $mode -PassThru
            $sw = [Diagnostics.Stopwatch]::StartNew(); $h = [IntPtr]::Zero
            while ($sw.ElapsedMilliseconds -lt 10000) {
                $h = [Shot]::FindWindowW([NullString]::Value, 'pmcp-shot')
                if ($h -ne [IntPtr]::Zero -and [Shot]::IsWindowVisible($h)) { break }
                Start-Sleep -Milliseconds 50
            }
            if ($h -eq [IntPtr]::Zero) { throw "no window for step $step" }
            Start-Sleep -Milliseconds 2500 # load, the step, its animation
            $r = New-Object Shot+RECT; [Shot]::GetClientRect($h, [ref]$r) | Out-Null
            $bmp = New-Object System.Drawing.Bitmap $r.R, $r.B
            $g = [System.Drawing.Graphics]::FromImage($bmp); $hdc = $g.GetHdc()
            [Shot]::PrintWindow($h, $hdc, 3) | Out-Null # PW_CLIENTONLY | PW_RENDERFULLCONTENT
            $g.ReleaseHdc($hdc); $g.Dispose()
            $out = Join-Path $to "$($shots[$step])-$mode.png"
            $bmp.Save($out, [System.Drawing.Imaging.ImageFormat]::Png); $bmp.Dispose()
            Stop-Process -Id $p.Id
            "$out ($($r.R)x$($r.B))"
        }
    }
} finally {
    Remove-Item $exe -ErrorAction SilentlyContinue
}
