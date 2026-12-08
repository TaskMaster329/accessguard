# Telegram: куда вносить chat_id

## Архитектура

```
Notification Provider (Telegram)
  └── bot_token   ← только на сервере, раздел «Уведомления»
User
  └── telegram_chat_id
  └── user_notification_channels.primary.address = chat_id
Device / Agent
  └── НЕ хранит chat_id (только устройство и сессия входа)
```

1. **Bot Token** — в Admin → **Уведомления** → провайдер `telegram`.
2. **chat_id** — в Admin → **Пользователи** → поле Telegram chat_id.
3. При сохранении пользователя, если Telegram-провайдер уже есть, chat_id автоматически пишется в `user_notification_channels` как **primary**.
4. Когда агент создаёт approval, сервер шлёт сообщение в chat_id этого пользователя (ADR-001).

## Как узнать chat_id

1. Пользователь пишет боту `/start`.
2. Откройте `https://api.telegram.org/bot<TOKEN>/getUpdates` или используйте `@userinfobot`.
3. Вставьте числовой id в карточку пользователя.

## Не путать

| Что | Где |
|-----|-----|
| Token бота | Providers / Уведомления |
| chat_id человека | Users |
| Enrollment token агента | Devices / Deploy agents |
