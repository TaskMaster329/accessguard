# Агент: .deb установка, TG-привязка, обновление

Всё для Linux идёт через пакет **`accessguard-agent_*.deb`**.

## 0. Обновить сервер AccessGuard

```bash
cd /opt/accessguard
sudo bash scripts/manual-update.sh   # ≥ v0.1.18
```

---

## 1. Поставить агент (.deb)

```bash
sudo AG_SERVER_URL='https://YOUR_SERVER' \
     AG_ENROLLMENT_TOKEN='TOKEN' \
     AG_INSECURE_TLS='1' \
     AG_VERSION='0.1.18' \
     bash <(curl -fsSL https://raw.githubusercontent.com/TaskMaster329/accessguard/v0.1.18/scripts/install-agent-linux.sh)
```

Скрипт соберёт/установит `.deb` (`dpkg -i`), сделает enroll, включит systemd.

Уже есть готовый deb:

```bash
sudo AG_DEB_FILE=/path/to/accessguard-agent_0.1.18_amd64.deb \
     AG_SERVER_URL='...' AG_ENROLLMENT_TOKEN='...' AG_INSECURE_TLS=1 \
     bash install-agent-linux.sh
```

Или с GitHub Release asset:

```bash
sudo AG_DEB_URL='https://github.com/TaskMaster329/accessguard/releases/download/v0.1.18/accessguard-agent_0.1.18_amd64.deb' \
     AG_SERVER_URL='...' AG_ENROLLMENT_TOKEN='...' AG_INSECURE_TLS=1 \
     bash install-agent-linux.sh
```

Дальше: UI → **Approve** устройства.

---

## 2. Проверка

```bash
systemctl status accessguard-agent --no-pager
dpkg -l accessguard-agent
ls -l /var/run/accessguard/agent.sock

sudo /usr/bin/accessguard-agent -config /etc/accessguard/agent.json \
  -test-login -username "$USER" -auth-type linux_ssh
```

Approve в UI/Telegram → `status=APPROVED`.

---

## 3. Привязка host user → Telegram

1. Users → user с `telegram_chat_id`
2. Device → **Пользователи хоста** → Привязать
3. Повтор `-test-login` / SSH

---

## 4. Обновление агентов с сервера (через .deb, без Admin login)

На хосте AccessGuard:

```bash
cd /opt/accessguard
sudo AG_INSTALL_DIR=/opt/accessguard \
     bash scripts/publish-agent-release.sh 0.1.18 linux
```

Скрипт: `build-agent-deb.sh` → `data/updates/*.deb` → запись в Postgres.  
Агенты на heartbeat скачивают `.deb` и делают **`dpkg -i`** сами.

Сборка только deb локально:

```bash
bash scripts/build-agent-deb.sh 0.1.18
# → dist/accessguard-agent_0.1.18_amd64.deb
```

---

## Файлы пакета

| Путь | Назначение |
|------|------------|
| `/usr/bin/accessguard-agent` | бинарь |
| `/etc/accessguard/agent.json` | конфиг |
| `/var/lib/accessguard/` | state / pending.deb |
| `/lib/systemd/system/accessguard-agent.service` | unit |
| `/lib/.../security/pam_accessguard.so` | PAM |
