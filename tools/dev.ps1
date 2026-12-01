# zweb-server dev orchestrator (Windows)
# Usage:
#   .\tools\dev.cmd                    # 推荐：绕过 PowerShell 执行策略，一键起前后端
#   .\tools\dev.cmd start -Docker      # 可选：先 docker compose up MySQL/Redis
#   .\tools\dev.cmd start -SkipBuild   # 跳过 go build，直接用 bin\zws-server.exe
#   .\tools\dev.cmd start -NoBrowser   # 不自动打开浏览器
#   .\tools\dev.cmd start -Detached    # 后台运行、不跟随日志（Ctrl+C 不停止）
#   .\tools\dev.cmd stop | status | restart | check
#
# 说明：
#   - 后端 :18091（go build -> bin\zws-server.exe，读取 configs\config.yaml）
#   - 前端 :18092（Vite，/api 代理到 :18091）
#   - ZMS 媒体服务器不由此脚本托管，请另行启动。
#   - 日志：.dev\logs\*.log；进程状态：.dev\state.json

param(
    [Parameter(Position = 0)]
    [ValidateSet("start", "stop", "status", "restart", "check")]
    [string]$Action = "start",
    [switch]$Docker,
    [switch]$Detached,
    [switch]$NoBrowser,
    [switch]$Quiet,
    [switch]$RequireDeps,
    [switch]$SkipDepsCheck,
    [switch]$SkipBuild,
    [string]$Config = "configs\config.yaml"
)

$ErrorActionPreference = "Stop"
$Root = Split-Path $PSScriptRoot -Parent
$DevDir = Join-Path $Root ".dev"
$StateFile = Join-Path $DevDir "state.json"
$LogDir = Join-Path $DevDir "logs"
$BackendPort = 18091
$FrontendPort = 18092
$env:GOTOOLCHAIN = "local"

function Write-Title($msg) {
    Write-Host ""
    Write-Host "== $msg ==" -ForegroundColor Cyan
}

function Ensure-DevDir {
    foreach ($d in @($DevDir, $LogDir)) {
        if (-not (Test-Path $d)) { New-Item -ItemType Directory -Path $d -Force | Out-Null }
    }
}

function Get-DevState {
    if (-not (Test-Path $StateFile)) { return $null }
    try { return Get-Content $StateFile -Raw | ConvertFrom-Json } catch { return $null }
}

function Save-DevState($state) {
    Ensure-DevDir
    $state | ConvertTo-Json | Set-Content -Path $StateFile -Encoding UTF8
}

function Test-ProcessAlive([int]$ProcessId) {
    if ($ProcessId -le 0) { return $false }
    return $null -ne (Get-Process -Id $ProcessId -ErrorAction SilentlyContinue)
}

function Get-ListenerPids([int]$port) {
    $pids = @()
    try {
        $pids = @(Get-NetTCPConnection -LocalPort $port -State Listen -ErrorAction SilentlyContinue |
            Select-Object -ExpandProperty OwningProcess -Unique)
    } catch { }
    return @($pids | Where-Object { $_ -gt 0 })
}

function Stop-PortListeners {
    param([int[]]$Ports)
    foreach ($port in $Ports) {
        foreach ($procId in (Get-ListenerPids $port)) {
            Stop-ProcessTree ([int]$procId) "port:$port" | Out-Null
        }
    }
}

function Stop-ProcessTree([int]$ProcessId, [string]$label) {
    if (-not (Test-ProcessAlive $ProcessId)) { return $false }
    & taskkill /PID $ProcessId /T /F 2>$null | Out-Null
    Write-Host "  stopped $label (pid $ProcessId)" -ForegroundColor Gray
    return $true
}

function Stop-AllDev {
    $st = Get-DevState
    if ($st) {
        if ($st.frontend) { Stop-ProcessTree ([int]$st.frontend) "frontend" | Out-Null }
        if ($st.backend) { Stop-ProcessTree ([int]$st.backend) "backend" | Out-Null }
    }
    # Start-Process 记录的常是 cmd/go 包装进程；真正监听的是 node / server 子进程
    Stop-PortListeners @($BackendPort, $FrontendPort)
    Remove-Item $StateFile -Force -ErrorAction SilentlyContinue
}

function Test-PortsDown {
    param([int[]]$Ports)
    $up = @()
    foreach ($p in $Ports) {
        if (Test-TcpPortOpen $p) { $up += $p }
    }
    return $up
}

function Test-TcpPortOpen([int]$port) {
    # Vite(node) 在 Windows 常把 localhost 绑到 IPv6 ::1，这里 v4/v6 都试，避免误判端口没起来。
    foreach ($h in @("127.0.0.1", "::1")) {
        try {
            $c = New-Object System.Net.Sockets.TcpClient
            $c.Connect($h, $port)
            $c.Close()
            return $true
        } catch { }
    }
    return $false
}

function Wait-TcpPort([int]$port, [int]$timeoutSec = 90) {
    $deadline = (Get-Date).AddSeconds($timeoutSec)
    while ((Get-Date) -lt $deadline) {
        if (Test-TcpPortOpen $port) { return $true }
        Start-Sleep -Milliseconds 800
    }
    return $false
}

function Ensure-Config {
    $cfgPath = Join-Path $Root $Config
    if (Test-Path $cfgPath) { return $cfgPath }
    Write-Error "缺少 $Config —— 请先 cp configs/config.example.yaml configs/config.yaml 并填好数据库密码"
}

function Ensure-FrontendDeps {
    if (Test-Path (Join-Path $Root "frontend\node_modules")) { return }
    Write-Title "npm install (首次)"
    Push-Location (Join-Path $Root "frontend")
    & npm install --registry=https://registry.npmmirror.com
    if ($LASTEXITCODE -ne 0) { Pop-Location; Write-Error "npm install 失败" }
    Pop-Location
}

function Ensure-BackendBuilt {
    param([switch]$SkipBuild)
    $binDir = Join-Path $Root "bin"
    $exe = Join-Path $binDir "zws-server.exe"
    if ($SkipBuild) {
        if (-not (Test-Path $exe)) {
            Write-Error "bin\zws-server.exe 不存在 —— 去掉 -SkipBuild 重新构建"
        }
        return $exe
    }
    if (-not (Test-Path $binDir)) { New-Item -ItemType Directory -Path $binDir -Force | Out-Null }
    Write-Title "Building backend (go build)"
    Push-Location $Root
    & go build -o $exe ./cmd/server
    if ($LASTEXITCODE -ne 0) { Pop-Location; Write-Error "go build 失败" }
    Pop-Location
    Write-Host "Backend built: $exe" -ForegroundColor Green
    return $exe
}

function Test-LocalDeps {
    param([switch]$Quiet)
    $mysql = Test-TcpPortOpen 3306
    $redis = Test-TcpPortOpen 6379
    if (-not $Quiet) {
        Write-Title "Dependencies (MySQL / Redis)"
        if ($mysql) { Write-Host "  MySQL :3306  OK" -ForegroundColor Green }
        else { Write-Host "  MySQL :3306  not reachable" -ForegroundColor Yellow }
        if ($redis) { Write-Host "  Redis :6379  OK" -ForegroundColor Green }
        else { Write-Host "  Redis :6379  not reachable" -ForegroundColor Yellow }
    }
    return @{ MySql = $mysql; Redis = $redis; Ok = ($mysql -and $redis) }
}

function Show-DepsHints {
    Write-Host ""
    Write-Host "  MySQL/Redis 未就绪？" -ForegroundColor Yellow
    Write-Host "    A) 本地安装 —— 启动 MySQL(:3306) + Redis(:6379)，并确认 configs/config.yaml"
    Write-Host "    B) 有 Docker ——  .\tools\dev.cmd start -Docker"
    Write-Host "    C) 仅检查  ——  .\tools\dev.cmd check"
}

function Ensure-LocalDeps {
    if ($SkipDepsCheck) { return }
    $deps = Test-LocalDeps
    if ($deps.Ok) { return }
    Show-DepsHints
    if ($RequireDeps) {
        Write-Error "MySQL/Redis 必需（-RequireDeps）。请先修复依赖，或用 -Docker。"
    }
    Write-Host ""
    Write-Host "  继续启动（DB 未就绪时后端可能起不来）..." -ForegroundColor Gray
    if (-not $Detached) {
        $ans = Read-Host "继续? [y/N]"
        if ($ans -notmatch '^[yY]') { exit 0 }
    }
}

function Test-DockerAvailable {
    if (-not (Get-Command docker -ErrorAction SilentlyContinue)) { return $false }
    & docker info 2>$null | Out-Null
    return $LASTEXITCODE -eq 0
}

function Start-DockerDeps {
    if (-not (Test-DockerAvailable)) {
        Write-Error "Docker 不可用（未安装或守护进程未启动）。可改用本地 MySQL/Redis，或启动 Docker Desktop 后重试。"
    }
    $dockerDir = Join-Path $Root "docker"
    if (-not (Test-Path $dockerDir)) {
        Write-Warning "docker/ 目录不存在，跳过 -Docker（请自行准备 MySQL/Redis）"
        return
    }
    Write-Title "Docker: MySQL + Redis"
    Push-Location $dockerDir
    & docker compose up -d
    if ($LASTEXITCODE -ne 0) { Pop-Location; Write-Error "docker compose up 失败" }
    Pop-Location
    Write-Host "Waiting for MySQL :3306 ..."
    if (Wait-TcpPort 3306 120) { Write-Host "MySQL ready" -ForegroundColor Green }
    else { Write-Warning "MySQL :3306 尚未就绪 —— 检查 docker logs" }
    if (Wait-TcpPort 6379 30) { Write-Host "Redis ready" -ForegroundColor Green }
    else { Write-Warning "Redis :6379 尚未就绪" }
}

function Start-BackgroundLogged {
    param(
        [string]$Tag,
        [string]$FileName,
        [string[]]$ArgumentList,
        [string]$WorkingDirectory
    )
    $outLog = Join-Path $LogDir "$Tag.out.log"
    $errLog = Join-Path $LogDir "$Tag.err.log"
    foreach ($f in @($outLog, $errLog)) {
        if (Test-Path $f) { Remove-Item $f -Force }
    }
    return Start-Process -FilePath $FileName -ArgumentList $ArgumentList `
        -WorkingDirectory $WorkingDirectory `
        -RedirectStandardOutput $outLog -RedirectStandardError $errLog `
        -PassThru -WindowStyle Hidden
}

function Init-LogOffsetsToEnd {
    $script:LogOffsets = @{}
    Get-ChildItem $LogDir -Filter "*.log" -ErrorAction SilentlyContinue | ForEach-Object {
        $script:LogOffsets[$_.FullName] = [int64]$_.Length
    }
}

function Show-NewLogLines {
    Get-ChildItem $LogDir -Filter "*.log" -ErrorAction SilentlyContinue | ForEach-Object {
        $path = $_.FullName
        $tag = ($_.BaseName -replace '\.(out|err)$', '')
        if (-not $script:LogOffsets.ContainsKey($path)) { $script:LogOffsets[$path] = 0L }
        if ($_.Length -le $script:LogOffsets[$path]) { return }

        $fs = [System.IO.File]::Open($path, [IO.FileMode]::Open, [IO.FileAccess]::Read, [IO.FileShare]::ReadWrite)
        try {
            $null = $fs.Seek($script:LogOffsets[$path], [IO.SeekOrigin]::Begin)
            $reader = New-Object System.IO.StreamReader($fs, [Text.Encoding]::UTF8, $true)
            while ($null -ne ($line = $reader.ReadLine())) {
                if ($line -match '\S') { Write-Host "[$tag] $line" -ForegroundColor DarkGray }
            }
            $script:LogOffsets[$path] = $fs.Position
        } finally {
            $fs.Close()
        }
    }
}

function Do-Start {
    $existing = Get-DevState
    if ($existing -and ((Test-ProcessAlive ([int]$existing.backend)) -or (Test-ProcessAlive ([int]$existing.frontend)))) {
        Write-Host "已在运行。请用： .\tools\dev.cmd status | stop" -ForegroundColor Yellow
        return
    }
    Stop-AllDev
    Ensure-DevDir
    Ensure-Config | Out-Null
    Ensure-FrontendDeps
    if ($Docker) { Start-DockerDeps } else { Ensure-LocalDeps }

    $cfgRel = ($Config -replace '\\', '/')
    $backendExe = Ensure-BackendBuilt -SkipBuild:$SkipBuild

    Write-Title "Starting backend :$BackendPort"
    $backend = Start-BackgroundLogged -Tag "backend" -FileName $backendExe `
        -ArgumentList @("-config", $cfgRel) -WorkingDirectory $Root

    if (-not (Wait-TcpPort $BackendPort 60)) {
        Get-Content (Join-Path $LogDir "backend.err.log") -ErrorAction SilentlyContinue
        Stop-ProcessTree $backend.Id "backend"
        Write-Error "后端未能在 :$BackendPort 启动 —— 见 .dev\logs\backend.err.log"
    }
    Write-Host "Backend ready (pid $($backend.Id))" -ForegroundColor Green

    Write-Title "Starting frontend :$FrontendPort"
    # 直接启动 npm，存活判断以 :18092 端口为准，避免 cmd 包装进程先退出而误杀
    $frontendOut = Join-Path $LogDir "frontend.out.log"
    $frontendErr = Join-Path $LogDir "frontend.err.log"
    foreach ($f in @($frontendOut, $frontendErr)) {
        if (Test-Path $f) { Remove-Item $f -Force }
    }
    $npmCmd = Get-Command npm.cmd -ErrorAction SilentlyContinue
    if (-not $npmCmd) { $npmCmd = Get-Command npm -ErrorAction Stop }
    $prevBrowser = $env:BROWSER
    $env:BROWSER = "none"
    try {
        $frontend = Start-Process -FilePath $npmCmd.Source -ArgumentList @("run", "dev", "--", "--host", "127.0.0.1") `
            -WorkingDirectory (Join-Path $Root "frontend") `
            -RedirectStandardOutput $frontendOut -RedirectStandardError $frontendErr `
            -PassThru -WindowStyle Hidden
    } finally {
        if ($null -eq $prevBrowser) { Remove-Item Env:BROWSER -ErrorAction SilentlyContinue }
        else { $env:BROWSER = $prevBrowser }
    }
    if (-not (Wait-TcpPort $FrontendPort 120)) {
        Get-Content $frontendErr -ErrorAction SilentlyContinue
        Stop-ProcessTree $frontend.Id "frontend"
        Stop-ProcessTree $backend.Id "backend"
        Write-Error "前端未能在 :$FrontendPort 启动 —— 见 .dev\logs\frontend.err.log"
    }
    Write-Host "Frontend ready (pid $($frontend.Id))" -ForegroundColor Green

    $backendListenPid = if (($bk = (Get-ListenerPids $BackendPort | Select-Object -First 1))) { [int]$bk } else { [int]$backend.Id }
    $frontendListenPid = if (($fe = (Get-ListenerPids $FrontendPort | Select-Object -First 1))) { [int]$fe } else { [int]$frontend.Id }
    Save-DevState @{
        backend  = $backendListenPid
        frontend = $frontendListenPid
        started  = (Get-Date).ToString("o")
    }

    Write-Title "Dev stack running"
    Write-Host "  UI:    http://127.0.0.1:$FrontendPort"
    Write-Host "  API:   http://localhost:$BackendPort"
    Write-Host "  Logs:  $LogDir"
    Write-Host "  Stop:  .\tools\dev.cmd stop"
    Write-Host "  (ZMS 媒体服务器未托管，请另行启动)" -ForegroundColor DarkGray
    if (-not $NoBrowser) { Start-Process "http://127.0.0.1:$FrontendPort" }

    if ($Detached) {
        Write-Host "Detached —— 后台运行，可关闭本窗口。" -ForegroundColor Gray
        return
    }

    Write-Host ""
    if ($Quiet) {
        Write-Host "Quiet 模式 —— 日志在 $LogDir（Ctrl+C 停止全部）" -ForegroundColor Gray
    } else {
        Write-Host "仅显示新增日志（Ctrl+C 停止全部）。-Quiet 可静默。" -ForegroundColor Gray
        Init-LogOffsetsToEnd
    }
    $frontendDownStreak = 0
    $backendDownStreak = 0
    try {
        while ($true) {
            if (-not (Test-TcpPortOpen $BackendPort)) {
                $backendDownStreak++
                if ($backendDownStreak -ge 3) { Write-Warning "Backend 退出（:$BackendPort 已关闭）"; break }
            } else { $backendDownStreak = 0 }
            if (-not (Test-TcpPortOpen $FrontendPort)) {
                $frontendDownStreak++
                if ($frontendDownStreak -ge 3) { Write-Warning "Frontend 退出（:$FrontendPort 已关闭）"; break }
            } else { $frontendDownStreak = 0 }
            if (-not $Quiet) { Show-NewLogLines }
            Start-Sleep -Seconds 1
        }
    } finally {
        Stop-AllDev
    }
}

function Do-Status {
    $st = Get-DevState
    Write-Title "zweb-server dev status"
    if (-not $st) {
        Write-Host "  Not started via dev.ps1"
    } else {
        foreach ($row in @(
                @{ name = "backend"; pid = [int]$st.backend; port = $BackendPort },
                @{ name = "frontend"; pid = [int]$st.frontend; port = $FrontendPort }
            )) {
            if ($row.pid -le 0) { continue }
            $alive = Test-ProcessAlive $row.pid
            $portOk = Test-TcpPortOpen $row.port
            $s = if ($alive) { "running" } else { "stopped" }
            Write-Host ("  {0,-10} pid={1,-6} {2,-8} :{3} open={4}" -f $row.name, $row.pid, $s, $row.port, $portOk) `
                -ForegroundColor $(if ($alive) { "Green" } else { "Red" })
        }
    }
    Write-Host ""
    Write-Host "  http://127.0.0.1:$FrontendPort"
    if (Test-TcpPortOpen 8080) {
        Write-Host "  ZMS :8080 up (video ok)" -ForegroundColor Green
    } else {
        Write-Host "  ZMS :8080 down (预览不可用，需单独启动媒体服务器)" -ForegroundColor Yellow
    }
}

function Do-Check {
    Test-LocalDeps | Out-Null
    Write-Host ""
    if (Test-DockerAvailable) {
        Write-Host "  Docker: available (用 -Docker 起 MySQL/Redis 容器)" -ForegroundColor Green
    } else {
        Write-Host "  Docker: not available —— 用本地 MySQL/Redis，或安装 Docker Desktop" -ForegroundColor Yellow
    }
    $deps = @{ MySql = (Test-TcpPortOpen 3306); Redis = (Test-TcpPortOpen 6379) }
    if (-not ($deps.MySql -and $deps.Redis)) { Show-DepsHints }
}

Set-Location $Root
switch ($Action) {
    "start" { Do-Start }
    "stop" {
        Write-Title "Stopping zweb-server (API :$BackendPort, UI :$FrontendPort)"
        Stop-AllDev
        $still = Test-PortsDown @($BackendPort, $FrontendPort)
        if ($still.Count -eq 0) { Write-Host "Done." -ForegroundColor Green }
        else { Write-Warning "端口仍占用: $($still -join ', ') —— 请用管理员权限或手动结束" }
        if (Test-TcpPortOpen 8080) {
            Write-Host "  :8080 仍在运行（ZMS）—— 本脚本不管理媒体服务器，如需停止请单独处理" -ForegroundColor Yellow
        }
    }
    "status" { Do-Status }
    "restart" { Stop-AllDev; Do-Start }
    "check" { Do-Check }
}
