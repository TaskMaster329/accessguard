# Агент: установка, привязка TG, обновление с сервера

## 0. Обновить сервер AccessGuard

На хосте сервера (типично `/opt/accessguard`):

```bash
cd /opt/accessguard
sudo bash scripts/manual-update.sh   # или UI → Updates → Check → Apply
# дождаться health
```

Нужен релиз **≥ v0.1.17** (миграции `000004`, `000005`).

---

## 1. Поставить / обновить агент на Linux-хосте

### Первый раз

В UI: Devices → создать → Enrollment token → на хосте:

```bash
sudo AG_SERVER_URL='https://YOUR_SERVER' \
     AG_ENROLLMENT_TOKEN='TOKEN' \
     AG_INSECURE_TLS='1' \
     bash <(curl -fsSL https://raw.githubusercontent.com/TaskMaster329/accessguard/v0.1.17/scripts/install-agent-linux.sh)
```

Далее: UI → Approve устройства.

### Уже установлен — ручной бинарь (если ещё нет пакета в Releases агента)

```bash
git clone --depth 1 --branch v0.1.17 https://github.com/TaskMaster329/accessguard.git /tmp/ag
cd /tmp/ag/agent && go build -o accessguard-agent ./cmd/agent
sudo install -m 0755 accessguard-agent /usr/local/bin/accessguard-agent
sudo cp /tmp/ag/agent/linux/accessguard-agent.service /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl restart accessguard-agent
```

---

## 2. Проверка работы (без SSH)

```bash
sudo systemctl status accessguard-agent --no-pager
ls -l /var/run/accessguard/agent.sock

sudo /usr/local/bin/accessguard-agent -config /etc/accessguard/agent.json \
  -test-login -username "$USER" -auth-type linux_ssh
```

В UI → Approvals (или Telegram) → **Approve** → в терминале `status=APPROVED`.

Реальный вход: новый `ssh` (текущую сессию не закрывать).

---

## 3. Привязка локального пользователя → Telegram

1. Users → создать пользователя, указать `telegram_chat_id`.
2. Дождаться heartbeat (~1 мин) — на Device появятся **Пользователи хоста** (`root` + локальные).
3. Device → для `root` / своего login выбрать AccessGuard user → **Привязать**.
4. Повторить `-test-login` / SSH — уведомление уйдёт в привязанный TG.

---

## 4. Обновление агентов **с сервера** (без Admin-логина)

На хосте AccessGuard:

```bash
cd /opt/accessguard
sudo AG_INSTALL_DIR=/opt/accessguard \
     bash scripts/publish-agent-release.sh 0.1.17 linux
```

Скрипт сам: собирает бинарь → `data/updates/` → пишет запись в Postgres (docker compose).  
**Логин в UI не нужен.** Агенты сами подтянут пакет на ближайшем heartbeat (~1 мин).

Кнопка «Обновить устаревшие» в UI опциональна (форс); обычный путь — просто publish.

---

## 5. Что смотреть если не работает

| Симптом | Куда смотреть |
|---------|----------------|
| нет socket | `journalctl -u accessguard-agent -n 80` |
| device not approved | UI Approve |
| нет host users | heartbeat; версия агента ≥ 0.1.16 |
| нет TG | binding + chat_id у user |
| rollout queued=0 | нет пакета в agent-releases или уже актуальная версия |
| update fail write | unit должен иметь `ReadWritePaths=... /usr/local/bin` |
