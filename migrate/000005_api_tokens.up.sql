-- api_tokens — токены сторонних сервисов: доступ к API без входа по паролю.
--
-- Токен принадлежит пользователю и действует его правами: роль, подразделение
-- и блокировка читаются из users на каждом запросе, через ту же
-- internal/access.For, что у сессии. Своей роли у токена нет — иначе граница
-- доступа завелась бы вторым экземпляром. Админских прав токен не даёт
-- никогда, даже у пользователя с is_admin: это проверяет middleware API.
--
-- Таблица, а не подписанный токен — по той же причине, что sessions: отзыв
-- обязан быть мгновенным. Хранится SHA-256, а не сам токен: значение
-- показывается один раз при выпуске, и дамп базы готовых токенов не даёт.
--
-- Отзыв — пометка revoked_at, а не удаление строки: кто и когда ходил в API,
-- должно остаться видно, как с блокировкой пользователей.
--
-- expires_at NULL — бессрочный: сервису нечем перевыпускать токен по
-- расписанию, и срок без нужды кончился бы молчаливой поломкой выгрузки.
CREATE TABLE IF NOT EXISTS api_tokens (
    id           BIGSERIAL PRIMARY KEY,
    token_hash   BYTEA NOT NULL UNIQUE,
    name         TEXT NOT NULL,
    user_id      BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    created_by   BIGINT REFERENCES users(id) ON DELETE SET NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at   TIMESTAMPTZ,
    last_used_at TIMESTAMPTZ,
    revoked_at   TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS api_tokens_user_idx ON api_tokens (user_id);
