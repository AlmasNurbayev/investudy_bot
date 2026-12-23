package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/jackc/pgx/v5"

	"investudy_bot/internal/model"
)

// ErrSettingNotFound — в settings нет строки с таким ключом. Отдельной ошибкой,
// чтобы вызывающий сам решал: отчёт без настройки молча считать нельзя, а срок
// сессии вполне можно взять по умолчанию.
var ErrSettingNotFound = errors.New("настройка не найдена")

// ClosedReportsKey — ключ настройки отчёта по закрытым периодам в таблице settings.
const ClosedReportsKey = "closed_reports"

// AuthKey, PnlKey и PeriodsKey — ключи настроек сайта в таблице settings.
const (
	AuthKey    = "auth"
	PnlKey     = "pnl"
	PeriodsKey = "periods"
)

// ClosedReportsSettings читает настройку отчёта.
//
// Отсутствие строки — ошибка, а не пустая настройка: без списка исключений
// сводка молча посчитается вместе с внутренними переводами и покажет задвоенные
// итоги. Пустой отчёт заметен, неверный — нет.
func (r *Reader) ClosedReportsSettings(ctx context.Context) (model.ClosedReportsSettings, error) {
	var cfg model.ClosedReportsSettings

	err := readSetting(ctx, r.db, ClosedReportsKey, &cfg)

	return cfg, err
}

// AuthSettings читает настройки входа на сайт. Нет строки — ErrSettingNotFound:
// что делать без неё, решает auth.
func (u *Users) AuthSettings(ctx context.Context) (model.AuthSettings, error) {
	var cfg model.AuthSettings

	err := readSetting(ctx, u.db, AuthKey, &cfg)

	return cfg, err
}

// PnlSettings читает настройки колонок ОПиУ. Нет строки — ErrSettingNotFound:
// значения по умолчанию подставляет вызывающий.
func (r *Reader) PnlSettings(ctx context.Context) (model.PnlSettings, error) {
	var cfg model.PnlSettings

	err := readSetting(ctx, r.db, PnlKey, &cfg)

	return cfg, err
}

// PeriodSettings читает правило закрытия периодов. Нет строки — ErrSettingNotFound:
// значение по умолчанию подставляет вызывающий.
func (r *Reader) PeriodSettings(ctx context.Context) (model.PeriodSettings, error) {
	var cfg model.PeriodSettings

	err := readSetting(ctx, r.db, PeriodsKey, &cfg)

	return cfg, err
}

// SaveSettings записывает значения по ключам одной транзакцией. Описание строки не
// трогает. Проверяет значения internal/settings: в базе проверок нет.
func (u *Users) SaveSettings(ctx context.Context, values map[string]any) error {
	return u.inTx(ctx, func(tx pgx.Tx) error {
		// По порядку: две правки, взявшие строки в разном порядке, заперли бы друг друга.
		for _, key := range slices.Sorted(maps.Keys(values)) {
			raw, err := json.Marshal(values[key])
			if err != nil {
				return fmt.Errorf("encode setting %q: %w", key, err)
			}

			if _, err = tx.Exec(ctx, `
				INSERT INTO settings (key, value) VALUES ($1, $2)
				ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = now()`, key, string(raw)); err != nil {
				return fmt.Errorf("save setting %q: %w", key, err)
			}
		}

		return nil
	})
}

// readSetting читает строку settings по ключу в dst.
//
// Значение правится руками, поэтому сломанный JSON — рабочий сценарий, и
// сказать надо, какой именно ключ чинить.
func readSetting(ctx context.Context, q Querier, key string, dst any) error {
	const query = `SELECT value FROM settings WHERE key = $1`

	var raw []byte
	if err := q.QueryRow(ctx, query, key).Scan(&raw); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("%w: %q, накатите миграции (migrator -typeTask up)", ErrSettingNotFound, key)
		}

		return fmt.Errorf("read setting %q: %w", key, err)
	}

	if err := json.Unmarshal(raw, dst); err != nil {
		return fmt.Errorf("parse setting %q: %w", key, err)
	}

	return nil
}
