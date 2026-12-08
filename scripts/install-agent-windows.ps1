# AccessGuard Windows agent install + enroll
# Example:
#   .\install-agent-windows.ps1 -ServerUrl 'https://accessguard.example.local' -EnrollmentToken 'TOKEN' -InsecureTLS:$true
param(
  [Parameter(Mandatory = $true)][string]$ServerUrl,
  [Parameter(Mandatory = $true)][string]$EnrollmentToken,
  [bool]$InsecureTLS = $true,
  [string]$RepoUrl = "https://github.com/TaskMaster329/accessguard.git",
  [string]$InstallDir = "C:\Program Files\AccessGuard",
  [string]$DataDir = "C:\ProgramData\AccessGuard"
)

$ErrorActionPreference = "Stop"

function Require-Admin {
  $id = [Security.Principal.WindowsIdentity]::GetCurrent()
  $p = New-Object Security.Principal.WindowsPrincipal($id)
  if (-not $p.IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)) {
    throw "Run PowerShell as Administrator"
  }
}

Require-Admin

if (-not (Get-Command go -ErrorAction SilentlyContinue)) {
  Write-Host "Go toolchain not found. Install Go 1.22+ from https://go.dev/dl/ and re-run." -ForegroundColor Yellow
  throw "go.exe missing"
}

$tmp = Join-Path $env:TEMP ("accessguard-src-" + [guid]::NewGuid().ToString("n"))
New-Item -ItemType Directory -Force -Path $tmp | Out-Null
try {
  Write-Host "==> Cloning sources"
  git clone --depth 1 $RepoUrl $tmp
  Push-Location (Join-Path $tmp "agent")
  Write-Host "==> Building agent"
  go build -o accessguard-agent.exe ./cmd/agent
  New-Item -ItemType Directory -Force -Path $InstallDir, $DataDir | Out-Null
  Copy-Item .\accessguard-agent.exe (Join-Path $InstallDir "accessguard-agent.exe") -Force
  Pop-Location

  $cfgPath = Join-Path $DataDir "agent.json"
  $cfg = @{
    server_url       = $ServerUrl.TrimEnd("/")
    ca_bundle        = ""
    proxy_url        = ""
    enrollment_token = $EnrollmentToken
    device_id        = ""
    device_token     = ""
    state_dir        = $DataDir
    agent_version    = "0.1.0"
    os_family        = "windows"
    insecure_tls     = [bool]$InsecureTLS
  } | ConvertTo-Json -Depth 5
  Set-Content -Path $cfgPath -Value $cfg -Encoding UTF8

  Write-Host "==> Enrolling"
  & (Join-Path $InstallDir "accessguard-agent.exe") -config $cfgPath -enroll

  $bin = Join-Path $InstallDir "accessguard-agent.exe"
  $svc = Get-Service -Name AccessGuardAgent -ErrorAction SilentlyContinue
  if (-not $svc) {
    New-Service -Name AccessGuardAgent `
      -BinaryPathName "`"$bin`" -config `"$cfgPath`"" `
      -DisplayName "AccessGuard Agent" `
      -StartupType Automatic | Out-Null
  }
  Start-Service AccessGuardAgent -ErrorAction SilentlyContinue

  Write-Host ""
  Write-Host "OK: agent installed and enrolled."
  Write-Host "Next: Admin UI -> Devices -> Approve this device"
  Write-Host "Config: $cfgPath"
}
finally {
  Remove-Item -Recurse -Force $tmp -ErrorAction SilentlyContinue
}
