-- Обратное сиду: убирается только строка, которую завела эта миграция.
DELETE FROM settings WHERE key = 'periods';
