# Внедрение AccessGuard — общий план

Документ описывает практический порядок раскатки. Детали Linux-агента: [linux-agent.md](linux-agent.md).

## Архитектура коротко

```
Пользователь → SSH/login (PAM) или Windows logon (CP)
                    ↓
            Local Agent (IPC)
                    ↓ HTTPS outbound
            AccessGuard Server
                    ↓
         Telegram / Email → Approve/Deny
```

**Fail Closed:** нет ответа сервера → вход запрещён.  
Исключение: локальный Break-Glass аккаунт на хосте.

---

## Этап 0. Сервер

На Ubuntu/Debian:

```bash
curl -fsSL https://raw.githubusercontent.com/TaskMaster329/accessguard/main/scripts/install.sh \
  | sudo AG_PUBLIC_HOST='accessguard.example.local' bash
```

После установки:

| Что | Где |
|-----|-----|
| UI | `https://<host>/` |
| Пароль admin | `/opt/accessguard/data/initial_admin_password.txt` |
| Email | `admin@accessguard.local` (или из `deploy/.env`) |

Войти в админку, сразу сменить пароль.

---

## Этап 1. Каналы уведомлений

Админка → **Уведомления**:

1. Добавить **Telegram** (bot token) и/или **SMTP**.
2. Нажать **Проверить**.
3. Секреты после сохранения повторно не показываются.

Стратегия: PRIMARY WITH FALLBACK (если primary недоступен технически → fallback).

---

## Этап 2. Пользователи

Админка → **Пользователи**:

1. Создать пользователя (`username` + `domain`, для Linux local `domain` обычно пустой).
2. Привязать каналы:
   - API: `POST /api/v1/admin/users/{id}/notification-channels`
   - body: `{ "role": "primary", "provider_id": "...", "address": "<chat_id|email>" }`
3. Аналогично `role: "fallback"` при необходимости.

Пока UI привязки каналов минимален — используйте API или расширьте форму пользователя.

---

## Этап 3. Устройство в панели

Админка → **Устройства**:

1. **Добавить устройство** (имя, hostname, OS = linux).
2. Открыть устройство → **Enrollment token** (скопировать один раз).
3. После enroll агента статус будет `pending` → нажать **Approve**.

Без Approve агент не сможет создавать approval-запросы (только enroll/heartbeat по политике статуса).

---

## Этап 4. Агент на защищаемом хосте

- Linux: [linux-agent.md](linux-agent.md)
- Windows: `agent/windows/service_notes.md` + Cred Provider в `integrations/windows-credential-provider/`

---

## Этап 5. Проверки (обязательно)

| # | Проверка | Ожидание |
|---|----------|----------|
| 1 | Обычный вход при живом сервере | запрос в панели / Telegram → Approve → вход |
| 2 | Deny | вход запрещён |
| 3 | Сервер выключен / сеть недоступна | вход запрещён (fail closed) |
| 4 | Агент остановлен | PAM/CP → deny |
| 5 | Повтор Approve старого запроса | не должен пускать новую сессию |
| 6 | Break-Glass локальный аккаунт | вход без сервера + событие в аудите после reconnect |

---

## Этап 6. Эксплуатация

- Обновление сервера: UI → Updates / `manual-update.sh`
- Бэкап: `scripts/backup.sh`
- Аудит: раздел **Аудит**
- Права скриптов: `scripts/fix-perms.sh`

---

## Что ещё не «из коробки»

| Компонент | Статус |
|-----------|--------|
| Linux PAM + agent | рабочий путь |
| Windows agent IPC | рабочий |
| Полный Windows Cred Provider MSI/regsvr32 packaging | нужен packaging |
| RADIUS / OIDC web | planned |
| mTLS устройств на nginx | roadmap (сейчас device token) |
