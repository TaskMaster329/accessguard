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

1. Сервер уже стоит → настроить **Уведомления** (Telegram и/или SMTP).
2. Создать **пользователя** и привязать primary/fallback канал.
3. **Устройства** → создать → enrollment token → на хосте `accessguard-agent -enroll`.
4. В панели **Approve** устройство.
5. Linux: поставить агент + `pam_accessguard.so` в PAM stack (после `pam_unix`).
6. Windows: агент-сервис + Cred Provider DLL (после MSI/regsvr32 packaging).
7. Проверить fail-closed: остановить сервер → вход должен запрещаться.
