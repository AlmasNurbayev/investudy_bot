-- Прежняя колонка вмещает одно подразделение: из нескольких остаётся первое по
-- id, остальные придётся назначить заново.
ALTER TABLE users ADD COLUMN division_id INT REFERENCES divisions(id);

UPDATE users u SET division_id = d.division_id
FROM (SELECT user_id, min(division_id) AS division_id FROM user_divisions GROUP BY user_id) d
WHERE d.user_id = u.id;

DROP TABLE IF EXISTS user_divisions;
