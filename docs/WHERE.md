# Где что лежит и что делать дальше

## Компоненты в репозитории

| Что | Путь | Статус |
|-----|------|--------|
| Центральный сервер (API) | `server/` | работает (Go) |
| Admin UI | `web/` | работает |
| Агент (Windows/Linux) | `agent/` | ядро работает; сервис/сокет |
| Linux PAM | `integrations/linux-pam/` | тонкий модуль, fail-closed |
| Windows Cred Provider | `integrations/windows-credential-provider/` | IPC-gate; полный COM packaging ещё нужен |
| RADIUS / OIDC | `integrations/radius`, `oidc-proxy` | **planned**, не включены |
| Установка/обновление | `scripts/`, `packaging/systemd/` | как у WEBA |

## Практический порядок внедрения

См. полный план: [rollout.md](rollout.md). Linux-агент: [linux-agent.md](linux-agent.md).

1. Сервер уже стоит → настроить **Уведомления** (Telegram и/или SMTP).
2. Создать **пользователя** и привязать primary/fallback канал.
3. **Устройства** → создать → enrollment token.
4. На Linux: `scripts/install-agent-linux.sh` → в панели **Approve**.
5. Windows: агент-сервис + Cred Provider DLL (после MSI/regsvr32 packaging).
6. Проверить fail-closed: остановить сервер → вход должен запрещаться.
