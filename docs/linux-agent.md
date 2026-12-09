# Linux: раскатка агента AccessGuard

Пошаговая инструкция для Ubuntu 22.04/24.04 и Debian 11/12/13.

## Что получится

1. systemd-сервис `accessguard-agent`
2. Unix-socket `/var/run/accessguard/agent.sock`
3. PAM-модуль `pam_accessguard.so` для SSH и/или локального login
4. Fail Closed: без APPROVED от сервера вход запрещён

---

## Предварительные условия

На **сервере AccessGuard** уже сделано:

1. Устройство создано в UI (OS = linux).
2. Сгенерирован **Enrollment Token** (показывается один раз).
3. У пользователя настроен канал уведомлений (Telegram/Email).
4. Хост видит сервер по HTTPS (DNS или `/etc/hosts`).

На **клиентском Linux**:

- root / sudo
- исходящий HTTPS до сервера (прокси — опционально)
- `git`, `golang-go` ≥ 1.22 **или** готовый бинарник
- `build-essential`, `libpam0g-dev` для PAM

---

## Способ A — скрипт установки (рекомендуется)

На целевом хосте:

```bash
# 1) Скачать репозиторий (или только scripts — через curl)
curl -fsSL https://raw.githubusercontent.com/TaskMaster329/accessguard/main/scripts/install-agent-linux.sh -o /tmp/install-agent-linux.sh
chmod +x /tmp/install-agent-linux.sh

# 2) Запуск
sudo AG_SERVER_URL='https://accessguard.example.local' \
     AG_ENROLLMENT_TOKEN='PASTE_TOKEN_HERE' \
     AG_INSECURE_TLS='1' \
     bash /tmp/install-agent-linux.sh
```

Параметры:

| Env | Описание | Пример |
|-----|----------|--------|
| `AG_SERVER_URL` | URL центрального сервера | `https://accessguard.corp.local` |
| `AG_ENROLLMENT_TOKEN` | One-time token из панели | |
| `AG_INSECURE_TLS` | `1` если self-signed без CA | `1` |
| `AG_CA_BUNDLE` | путь к корпоративному CA PEM | `/etc/ssl/certs/corp-ca.pem` |
| `AG_PROXY_URL` | HTTP proxy | `http://proxy:8080` |
| `AG_BREAKGLASS_USER` | локальный аварийный логин | `ag-breakglass` |
| `AG_INSTALL_PAM` | ставить PAM (`1`/`0`) | `1` (по умолчанию) |
| `AG_PAM_SSHD` | править `/etc/pam.d/sshd` | `1` |
| `AG_REPO_DIR` | откуда брать исходники | клон во временный каталог |

После скрипта:

1. В админке устройство → **Approve**
2. `sudo systemctl status accessguard-agent`
3. Проверка без SSH (создаёт approval на сервере):

```bash
sudo /usr/local/bin/accessguard-agent -config /etc/accessguard/agent.json \
  -test-login -username "$USER" -auth-type linux_ssh
```

4. В Device → **Пользователи хоста**: привязать локальный login (и root) к AccessGuard user с Telegram
5. Проверить **новый** SSH (текущую сессию не закрывать!)

---

## Способ B — вручную

### 1. Сборка агента

```bash
sudo apt-get update
sudo apt-get install -y golang-go git make gcc libpam0g-dev

git clone --depth 1 https://github.com/TaskMaster329/accessguard.git /tmp/accessguard
cd /tmp/accessguard/agent
go build -o accessguard-agent ./cmd/agent
sudo install -m 0755 accessguard-agent /usr/local/bin/accessguard-agent
```

### 2. Конфиг и enroll

```bash
sudo mkdir -p /etc/accessguard /var/run/accessguard
sudo chmod 0750 /etc/accessguard

sudo tee /etc/accessguard/agent.json >/dev/null <<'EOF'
{
  "server_url": "https://accessguard.example.local",
  "ca_bundle": "",
  "proxy_url": "",
  "enrollment_token": "PASTE_TOKEN_HERE",
  "device_id": "",
  "device_token": "",
  "state_dir": "/etc/accessguard",
  "agent_version": "0.1.18",
  "os_family": "linux",
  "insecure_tls": true
}
EOF
sudo chmod 0600 /etc/accessguard/agent.json

# Регистрация (одноразово)
sudo /usr/local/bin/accessguard-agent -config /etc/accessguard/agent.json -enroll
```

После успешного enroll в `agent.json` появятся `device_id` и `device_token`, `enrollment_token` очистится.

### 3. Approve в админке

Устройства → ваше устройство → **Approve**.

### 4. systemd

```bash
sudo cp /tmp/accessguard/agent/linux/accessguard-agent.service /etc/systemd/system/
# при Break-Glass раскомментируйте Environment в unit или:
# sudo systemctl edit accessguard-agent
sudo systemctl daemon-reload
sudo systemctl enable --now accessguard-agent
sudo systemctl status accessguard-agent --no-pager
```

Проверка сокета:

```bash
ls -l /var/run/accessguard/agent.sock
```

### 5. PAM-модуль

```bash
cd /tmp/accessguard/integrations/linux-pam
make
sudo make install
# модуль обычно: /lib/x86_64-linux-gnu/security/pam_accessguard.so
```

#### SSH (`/etc/pam.d/sshd`)

Добавьте **после** проверки пароля (`pam_unix` / `pam_sss`):

```
auth     required pam_accessguard.so auth_type=linux_ssh
account  required pam_accessguard.so
```

Важно:

- Не закрывайте текущую SSH-сессию, пока не проверите новую.
- В `sshd_config`: `UsePAM yes`.
- Перезапуск: `sudo systemctl reload ssh` (или `ssh.service`).

#### Локальная консоль (`/etc/pam.d/login` или `common-auth`)

Осторожно: ошибка в `common-auth` может отрезать всех. Лучше точечно в `sshd` / отдельном сервисе.

Пример только для login:

```
auth required pam_accessguard.so auth_type=linux_local
```

### 6. Break-Glass (рекомендуется)

```bash
sudo useradd -m -s /bin/bash ag-breakglass
sudo passwd ag-breakglass   # длинный уникальный пароль, сохранить в сейф
```

В unit агента:

```bash
sudo systemctl edit accessguard-agent
```

```ini
[Service]
Environment=ACCESSGUARD_BREAKGLASS_USER=ag-breakglass
```

```bash
sudo systemctl daemon-reload
sudo systemctl restart accessguard-agent
```

Этот пользователь **не** идёт в Approval Engine; событие пишется локально и синкается на сервер.

---

## Проверка работы

### Успешный путь

1. `ssh user@host`
2. В админке **Запросы** появляется PENDING (или Telegram/Email).
3. Approve → SSH продолжает вход.
4. Deny → SSH отказ.

### Fail Closed

```bash
sudo systemctl stop accessguard   # на сервере
# или
sudo systemctl stop accessguard-agent  # на клиенте
```

Новый SSH-вход должен **провалиться**.

Вернуть сервисы и убедиться, что Approve снова работает.

---

## Типичные проблемы

| Симптом | Причина | Что сделать |
|---------|---------|-------------|
| enroll 403 | токен уже использован / истёк | новый token в UI |
| TLS error | self-signed | `insecure_tls: true` или `ca_bundle` |
| device not approved | забыли Approve | UI → Approve |
| PAM deny всегда | агент не запущен / нет socket | `systemctl status accessguard-agent` |
| SSH отвалился для всех | PAM сломан | консоль/Break-Glass, убрать строки pam_accessguard |

## Удаление / полный откат

Из Admin UI: **Devices → Удалить** — сервер шлёт агенту команду `uninstall` (heartbeat ~1 мин), агент:

1. Убирает строки `pam_accessguard` из `/etc/pam.d/sshd` (и login/common-* если были)
2. Останавливает сервис
3. `dpkg --purge accessguard-agent` + чистит `/etc/accessguard`

Вручную на хосте:

```bash
sudo /usr/bin/accessguard-agent -uninstall
# или
sudo bash scripts/uninstall-agent-linux.sh
```
| нет уведомлений | нет каналов у user | привязать Telegram/SMTP |

Логи агента:

```bash
journalctl -u accessguard-agent -f
```

---

## Обновление агента на хосте

Пока нет авто-роллаута пакетов с UI для Linux MSI-эквивалента:

```bash
cd /path/to/accessguard/agent
git pull
go build -o accessguard-agent ./cmd/agent
sudo install -m 0755 accessguard-agent /usr/local/bin/accessguard-agent
sudo systemctl restart accessguard-agent
```

Позже: check/download из `/api/v1/agent/updates/*` (серверный update channel).

---

## Файлы на хосте

| Путь | Назначение |
|------|------------|
| `/usr/local/bin/accessguard-agent` | бинарник |
| `/etc/accessguard/agent.json` | конфиг + credentials (0600) |
| `/etc/accessguard/breakglass_events.jsonl` | очередь BG-событий |
| `/var/run/accessguard/agent.sock` | IPC для PAM |
| `/etc/systemd/system/accessguard-agent.service` | unit |
