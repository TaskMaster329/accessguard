#!/usr/bin/env bash
# Install AccessGuard on a bare Ubuntu/Debian host into /opt/accessguard.
#
# curl -fsSL https://raw.githubusercontent.com/TaskMaster329/accessguard/main/scripts/install.sh | sudo bash
#
# Env:
#   AG_INSTALL_DIR  AG_REPO_URL  AG_REPO_REF  AG_PUBLIC_HOST
#   AG_PORT  AG_HTTP_PORT  AG_SKIP_CLONE  AG_VERBOSE=1
set -euo pipefail

REPO_URL="${AG_REPO_URL:-https://github.com/TaskMaster329/accessguard.git}"
REPO_REF="${AG_REPO_REF:-main}"
INSTALL_DIR="${AG_INSTALL_DIR:-/opt/accessguard}"
PUBLIC_HOST="${AG_PUBLIC_HOST:-}"
AG_PORT="${AG_PORT:-443}"
AG_HTTP_PORT="${AG_HTTP_PORT:-80}"
VERBOSE="${AG_VERBOSE:-0}"
LOG_FILE="${AG_INSTALL_LOG:-/tmp/accessguard-install.log}"

STEP=0
TOTAL_STEPS=8
SPINNER_PID=""

if [[ -t 1 ]] && [[ "${TERM:-}" != "dumb" ]]; then
  C_RESET=$'\033[0m'; C_DIM=$'\033[2m'; C_BOLD=$'\033[1m'
  C_GREEN=$'\033[32m'; C_CYAN=$'\033[36m'; C_RED=$'\033[31m'; C_YELLOW=$'\033[33m'
else
  C_RESET='' C_DIM='' C_BOLD='' C_GREEN='' C_CYAN='' C_RED='' C_YELLOW=''
fi

banner() {
  echo
  echo "${C_CYAN}${C_BOLD} ╭──────────────────────────────────────────╮${C_RESET}"
  echo "${C_CYAN}${C_BOLD} │ AccessGuard Installer                    │${C_RESET}"
  echo "${C_CYAN}${C_BOLD} │ Centralized Access Approval              │${C_RESET}"
  echo "${C_CYAN}${C_BOLD} ╰──────────────────────────────────────────╯${C_RESET}"
  echo
  echo "  ${C_DIM}Quiet install · details → ${LOG_FILE}${C_RESET}"
  echo
}

die() {
  stop_spinner
  echo
  echo "  ${C_RED}${C_BOLD}✗ $1${C_RESET}" >&2
  if [[ -f "$LOG_FILE" ]]; then
    echo "  ${C_DIM}Last log lines:${C_RESET}" >&2
    tail -n 20 "$LOG_FILE" 2>/dev/null | sed 's/^/    /' >&2 || true
    echo "  ${C_DIM}Full log: ${LOG_FILE}${C_RESET}" >&2
  fi
  echo
  exit 1
}

stop_spinner() {
  if [[ -n "${SPINNER_PID}" ]] && kill -0 "$SPINNER_PID" 2>/dev/null; then
    kill "$SPINNER_PID" 2>/dev/null || true
    wait "$SPINNER_PID" 2>/dev/null || true
  fi
  SPINNER_PID=""
  printf '\r\033[K' 2>/dev/null || true
}

spin_while() {
  local msg="$1"
  local frames=('⠋' '⠙' '⠹' '⠸' '⠼' '⠴' '⠦' '⠧' '⠇' '⠏')
  local i=0
  while true; do
    printf '\r  %s%s%s  %s%s%s' "$C_CYAN" "${frames[i]}" "$C_RESET" "$C_DIM" "$msg" "$C_RESET"
    i=$(( (i + 1) % ${#frames[@]} ))
    sleep 0.08
  done
}

begin_step() {
  STEP=$((STEP + 1))
  local msg="$1"
  stop_spinner
  if [[ "$VERBOSE" == "1" ]]; then
    echo "  ${C_CYAN}…${C_RESET} [${STEP}/${TOTAL_STEPS}] ${msg}"
  else
    spin_while "[${STEP}/${TOTAL_STEPS}] ${msg}" &
    SPINNER_PID=$!
    disown "$SPINNER_PID" 2>/dev/null || true
  fi
}

ok_step() {
  local msg="${1:-done}"
  stop_spinner
  echo "  ${C_GREEN}✓${C_RESET} [${STEP}/${TOTAL_STEPS}] ${msg}"
}

run_quiet() {
  local fail_msg="$1"
  shift
  {
    echo
    echo "──── $(date -Is) :: $*"
    if [[ "$VERBOSE" == "1" ]]; then
      "$@"
    else
      "$@" >>"$LOG_FILE" 2>&1
    fi
  } || die "$fail_msg"
}

need_root() {
  [[ "${EUID}" -eq 0 ]] || die "Run as root: sudo bash"
}

detect_public_host() {
  if [[ -n "$PUBLIC_HOST" ]]; then
    echo "$PUBLIC_HOST"
    return
  fi
  local ip
  ip="$(hostname -I 2>/dev/null | awk '{print $1}')" || true
  if [[ -z "$ip" ]]; then
    ip="$(ip -4 route get 1.1.1.1 2>/dev/null | awk '{for(i=1;i<=NF;i++) if($i=="src"){print $(i+1); exit}}')" || true
  fi
  echo "${ip:-localhost}"
}

rand_secret() { openssl rand -hex 24; }
rand_hex32() { openssl rand -hex 32; }

step_prereqs() {
  begin_step "Checking system"
  [[ -f /etc/os-release ]] || die "Unsupported OS (need Ubuntu/Debian)"
  # shellcheck source=/dev/null
  . /etc/os-release
  case "${ID:-}" in
    ubuntu|debian) ;;
    *) die "Unsupported distro '${ID:-unknown}' (need Ubuntu/Debian)" ;;
  esac
  : >"$LOG_FILE"
  chmod 600 "$LOG_FILE" 2>/dev/null || true
  ok_step "System ready (${ID} ${VERSION_CODENAME:-})"
}

step_docker() {
  begin_step "Installing Docker"
  if command -v docker >/dev/null 2>&1 && docker compose version >/dev/null 2>&1; then
    ok_step "Docker already installed"
    return
  fi
  # shellcheck source=/dev/null
  . /etc/os-release
  export DEBIAN_FRONTEND=noninteractive
  run_quiet "Failed to update package index" apt-get update -y
  run_quiet "Failed to install prerequisites" apt-get install -y ca-certificates curl gnupg git openssl
  install -m 0755 -d /etc/apt/keyrings
  if [[ ! -f /etc/apt/keyrings/docker.asc ]]; then
    run_quiet "Failed to download Docker GPG key" \
      curl -fsSL "https://download.docker.com/linux/${ID}/gpg" -o /etc/apt/keyrings/docker.asc
    chmod a+r /etc/apt/keyrings/docker.asc
  fi
  echo \
    "deb [arch=$(dpkg --print-architecture) signed-by=/etc/apt/keyrings/docker.asc] https://download.docker.com/linux/${ID} ${VERSION_CODENAME} stable" \
    > /etc/apt/sources.list.d/docker.list
  run_quiet "Failed to refresh Docker apt repo" apt-get update -y
  run_quiet "Failed to install Docker Engine" \
    apt-get install -y docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin
  run_quiet "Failed to start Docker" systemctl enable --now docker
  ok_step "Docker Engine installed"
}

step_sources() {
  begin_step "Downloading AccessGuard"
  if [[ "${AG_SKIP_CLONE:-0}" == "1" ]]; then
    [[ -d "$INSTALL_DIR/deploy" ]] || die "AG_SKIP_CLONE=1 but ${INSTALL_DIR}/deploy is missing"
    ok_step "Using existing files"
    return
  fi
  if [[ -d "$INSTALL_DIR/.git" ]]; then
    run_quiet "Failed to update repository" \
      bash -c "git -C '$INSTALL_DIR' fetch --depth 1 origin '$REPO_REF' && git -C '$INSTALL_DIR' checkout -q FETCH_HEAD"
    ok_step "Updated to ${REPO_REF}"
  else
    mkdir -p "$(dirname "$INSTALL_DIR")"
    local preserve=""
    if [[ -d "$INSTALL_DIR/data" ]]; then
      preserve="$(mktemp -d /tmp/ag-data.XXXXXX)"
      mv "$INSTALL_DIR/data" "$preserve/data"
      [[ -d "$INSTALL_DIR/backups" ]] && mv "$INSTALL_DIR/backups" "$preserve/backups"
    fi
    rm -rf "$INSTALL_DIR"
    run_quiet "Failed to download repository" \
      git clone --depth 1 --branch "$REPO_REF" "$REPO_URL" "$INSTALL_DIR"
    if [[ -n "$preserve" && -d "$preserve/data" ]]; then
      rm -rf "$INSTALL_DIR/data"
      mv "$preserve/data" "$INSTALL_DIR/data"
      [[ -d "$preserve/backups" ]] && mv "$preserve/backups" "$INSTALL_DIR/backups"
      rm -rf "$preserve"
    fi
    ok_step "Downloaded (${REPO_REF})"
  fi
  mkdir -p "$INSTALL_DIR/data/updates" "$INSTALL_DIR/backups"
  # Git on Windows/WSL often checks out *.sh without +x — restore immediately.
  # Also chown data/ for API container USER nobody (65534) so update.requested works.
  bash "$INSTALL_DIR/scripts/fix-perms.sh" || chmod a+x "$INSTALL_DIR/scripts"/*.sh 2>/dev/null || true
  if [[ -d "$INSTALL_DIR/.git" ]]; then
    git -C "$INSTALL_DIR" rev-parse HEAD > "$INSTALL_DIR/data/installed.commit" || true
    chmod 0664 "$INSTALL_DIR/data/installed.commit" 2>/dev/null || true
  fi
  bash "$INSTALL_DIR/scripts/fix-perms.sh" 2>/dev/null || true
}

step_config() {
  begin_step "Writing configuration"
  local ef="$INSTALL_DIR/deploy/.env"
  local efx="$INSTALL_DIR/deploy/.env.example"
  [[ -f "$efx" ]] || die "Missing ${efx}"

  if [[ ! -f "$ef" ]]; then
    umask 077
    cp "$efx" "$ef"
    sed -i "s|^POSTGRES_PASSWORD=.*|POSTGRES_PASSWORD=$(rand_secret)|" "$ef"
    sed -i "s|^JWT_SECRET=.*|JWT_SECRET=$(rand_secret)|" "$ef"
    sed -i "s|^SECRETS_MASTER_KEY=.*|SECRETS_MASTER_KEY=$(rand_hex32)|" "$ef"
    BOOT_PW="Ag-$(rand_secret | cut -c1-16)!"
    if grep -q '^BOOTSTRAP_ADMIN_PASSWORD=' "$ef"; then
      sed -i "s|^BOOTSTRAP_ADMIN_PASSWORD=.*|BOOTSTRAP_ADMIN_PASSWORD=${BOOT_PW}|" "$ef"
    else
      echo "BOOTSTRAP_ADMIN_PASSWORD=${BOOT_PW}" >> "$ef"
    fi
    echo "$BOOT_PW" > "$INSTALL_DIR/data/initial_admin_password.txt"
    chmod 600 "$INSTALL_DIR/data/initial_admin_password.txt"
    sed -i "s|^AG_PORT=.*|AG_PORT=${AG_PORT}|" "$ef" || echo "AG_PORT=${AG_PORT}" >> "$ef"
    if grep -q '^AG_HTTP_PORT=' "$ef"; then
      sed -i "s|^AG_HTTP_PORT=.*|AG_HTTP_PORT=${AG_HTTP_PORT}|" "$ef"
    else
      echo "AG_HTTP_PORT=${AG_HTTP_PORT}" >> "$ef"
    fi
    if [[ -n "$PUBLIC_HOST" ]]; then
      if grep -q '^AG_PUBLIC_HOST=' "$ef"; then
        sed -i "s|^AG_PUBLIC_HOST=.*|AG_PUBLIC_HOST=${PUBLIC_HOST}|" "$ef"
      else
        echo "AG_PUBLIC_HOST=${PUBLIC_HOST}" >> "$ef"
      fi
      local pub="https://${PUBLIC_HOST}"
      if [[ "${AG_PORT}" != "443" ]]; then
        pub="https://${PUBLIC_HOST}:${AG_PORT}"
      fi
      if grep -q '^PUBLIC_BASE_URL=' "$ef"; then
        sed -i "s|^PUBLIC_BASE_URL=.*|PUBLIC_BASE_URL=${pub}|" "$ef"
      else
        echo "PUBLIC_BASE_URL=${pub}" >> "$ef"
      fi
    fi
    if grep -q '^GITHUB_REPO=' "$ef"; then
      sed -i "s|^GITHUB_REPO=.*|GITHUB_REPO=TaskMaster329/accessguard|" "$ef"
    else
      echo "GITHUB_REPO=TaskMaster329/accessguard" >> "$ef"
    fi
    chmod 600 "$ef"
  else
    if [[ -n "$PUBLIC_HOST" ]]; then
      if grep -q '^AG_PUBLIC_HOST=' "$ef"; then
        sed -i "s|^AG_PUBLIC_HOST=.*|AG_PUBLIC_HOST=${PUBLIC_HOST}|" "$ef"
      else
        echo "AG_PUBLIC_HOST=${PUBLIC_HOST}" >> "$ef"
      fi
    fi
  fi

  AG_PUBLIC_HOST="${PUBLIC_HOST:-${AG_PUBLIC_HOST:-accessguard.local}}" \
    bash "$INSTALL_DIR/scripts/ensure-tls-cert.sh"

  ok_step "Configuration ready"
}

step_service() {
  begin_step "Registering system service"
  bash "$INSTALL_DIR/scripts/fix-perms.sh" || chmod a+x "$INSTALL_DIR/scripts"/*.sh 2>/dev/null || true
  chown -R 65534:65534 "$INSTALL_DIR/data" "$INSTALL_DIR/backups" 2>/dev/null || true
  chmod 0775 "$INSTALL_DIR/data" "$INSTALL_DIR/backups" 2>/dev/null || true
  install -m 0644 "$INSTALL_DIR/packaging/systemd/accessguard.service" /etc/systemd/system/accessguard.service
  install -m 0644 "$INSTALL_DIR/packaging/systemd/accessguard-update.service" /etc/systemd/system/accessguard-update.service
  install -m 0644 "$INSTALL_DIR/packaging/systemd/accessguard-update.path" /etc/systemd/system/accessguard-update.path
  if [[ "$INSTALL_DIR" != "/opt/accessguard" ]]; then
    sed -i "s|/opt/accessguard|${INSTALL_DIR}|g" /etc/systemd/system/accessguard.service
    sed -i "s|/opt/accessguard|${INSTALL_DIR}|g" /etc/systemd/system/accessguard-update.service
    sed -i "s|/opt/accessguard|${INSTALL_DIR}|g" /etc/systemd/system/accessguard-update.path
  fi
  run_quiet "Failed to reload systemd" systemctl daemon-reload
  run_quiet "Failed to enable service" systemctl enable accessguard.service
  run_quiet "Failed to enable update watcher" systemctl enable --now accessguard-update.path
  ok_step "Service registered"
}

step_build_start() {
  begin_step "Building images"
  run_quiet "Failed to build images" bash "$INSTALL_DIR/scripts/systemd-exec.sh" build
  ok_step "Images built"

  begin_step "Starting AccessGuard"
  if systemctl is-active --quiet accessguard.service 2>/dev/null; then
    run_quiet "Failed to restart service" systemctl restart accessguard.service
  else
    run_quiet "Failed to start service" systemctl start accessguard.service
  fi
  ok_step "Service started"
}

step_ready() {
  begin_step "Waiting for health check"
  local i
  for i in $(seq 1 60); do
    if curl -fkSs "https://127.0.0.1:${AG_PORT}/api/health" >/dev/null 2>&1; then
      ok_step "AccessGuard is healthy (HTTPS)"
      return 0
    fi
    sleep 3
  done
  stop_spinner
  echo "  ${C_YELLOW}!${C_RESET} [${STEP}/${TOTAL_STEPS}] Health check timed out (stack may still be starting)"
  return 0
}

summary() {
  local host="$1"
  echo
  echo "  ${C_GREEN}${C_BOLD}╭──────────────────────────────────────────╮${C_RESET}"
  echo "  ${C_GREEN}${C_BOLD}│ Installation complete                    │${C_RESET}"
  echo "  ${C_GREEN}${C_BOLD}╰──────────────────────────────────────────╯${C_RESET}"
  echo
  echo "  ${C_BOLD}URL${C_RESET}      https://${host}:${AG_PORT}/"
  echo "  ${C_BOLD}TLS${C_RESET}      self-signed → ${INSTALL_DIR}/deploy/certs/"
  echo "  ${C_BOLD}Install${C_RESET}  ${INSTALL_DIR}"
  echo "  ${C_BOLD}Data${C_RESET}     ${INSTALL_DIR}/data"
  echo "  ${C_BOLD}Backups${C_RESET}  ${INSTALL_DIR}/backups"
  echo "  ${C_BOLD}Compose${C_RESET}  ${INSTALL_DIR}/deploy/.env"
  if [[ -f "$INSTALL_DIR/data/initial_admin_password.txt" ]]; then
    echo "  ${C_BOLD}Admin${C_RESET}    email from .env · password in data/initial_admin_password.txt"
  fi
  echo
  echo "  ${C_BOLD}Manage${C_RESET}"
  echo "  ${C_DIM}systemctl start|stop|restart|reload|status accessguard${C_RESET}"
  echo "  ${C_DIM}Updates: UI → Updates · or sudo ${INSTALL_DIR}/scripts/manual-update.sh${C_RESET}"
  echo "  ${C_DIM}Browser will warn about the self-signed certificate — that is expected.${C_RESET}"
  echo
}

main() {
  need_root
  banner
  trap 'stop_spinner' EXIT

  step_prereqs
  step_docker
  step_sources
  local host
  host="$(detect_public_host)"
  step_config
  step_service
  step_build_start
  step_ready
  summary "$host"
}

main "$@"
