-- user_divisions — подразделения руководителя отдела: одно или несколько.
-- У остальных ролей строк нет: границу по подразделениям задаёт роль, а не их
-- отсутствие (internal/access.For).
CREATE TABLE IF NOT EXISTS user_divisions (
    user_id     BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    division_id INT NOT NULL REFERENCES divisions(id),
    PRIMARY KEY (user_id, division_id)
);

-- Нынешние назначения переезжают здесь же: без них руководители потеряли бы
-- доступ до ручной правки. Согласованное исключение из «только DDL» (CLAUDE.md).
INSERT INTO user_divisions (user_id, division_id)
SELECT id, division_id FROM users WHERE division_id IS NOT NULL
ON CONFLICT DO NOTHING;

-- Повторный прогон упадёт выше, на чтении division_id, и ничего не изменит.
ALTER TABLE users DROP COLUMN division_id;
