package export

import (
	"fmt"
	"io"
	"iter"
	"strconv"

	"github.com/xuri/excelize/v2"

	"investudy_bot/internal/model"
)

const sheet = "Проводки"

// Rows — проводки файла; ошибка чтения приходит вместо строки и обрывает сборку.
type Rows = iter.Seq2[model.Transaction, error]

// XLSX пишет проводки листом Excel: суммы — числами, даты — датами, чтобы их
// можно было складывать и фильтровать.
//
// StreamWriter держит готовые строки во временном файле, а не в памяти.
func XLSX(w io.Writer, cols []Column, rows Rows) (err error) {
	f := excelize.NewFile()
	defer func() {
		if cerr := f.Close(); err == nil {
			err = cerr
		}
	}()

	if err = f.SetSheetName("Sheet1", sheet); err != nil {
		return fmt.Errorf("xlsx: %w", err)
	}

	styles := map[kind]int{}
	for k, format := range map[kind]string{day: "dd.mm.yyyy", amount: "#,##0.00", rate: "#,##0.00######"} {
		if styles[k], err = f.NewStyle(&excelize.Style{CustomNumFmt: &format}); err != nil {
			return fmt.Errorf("xlsx: стиль: %w", err)
		}
	}

	sw, err := f.NewStreamWriter(sheet)
	if err != nil {
		return fmt.Errorf("xlsx: %w", err)
	}

	header := make([]any, len(cols))
	for i, c := range cols {
		header[i] = c.Title
		// Ширина Excel — в знаках; миллиметров PDF на знак приходится около двух.
		if err = sw.SetColWidth(i+1, i+1, (c.width+c.grow*10)/1.7); err != nil {
			return fmt.Errorf("xlsx: ширина: %w", err)
		}
	}
	// Шапка остаётся на виду при прокрутке.
	if err = sw.SetPanes(&excelize.Panes{Freeze: true, YSplit: 1, TopLeftCell: "A2", ActivePane: "bottomLeft"}); err != nil {
		return fmt.Errorf("xlsx: шапка: %w", err)
	}
	if err = sw.SetRow("A1", header); err != nil {
		return fmt.Errorf("xlsx: шапка: %w", err)
	}

	n := 1
	for t, rerr := range rows {
		if rerr != nil {
			return rerr
		}

		n++
		values := make([]any, len(cols))
		for i, c := range cols {
			if values[i], err = cell(c, t, styles[c.kind]); err != nil {
				return fmt.Errorf("xlsx: проводка %d, %s: %w", t.ID, c.ID, err)
			}
		}
		if err = sw.SetRow("A"+strconv.Itoa(n), values); err != nil {
			return fmt.Errorf("xlsx: строка %d: %w", n, err)
		}
	}

	// Таблица Excel: кнопки отбора в шапке и полосы. Без строк её не бывает.
	if n > 1 {
		last, cerr := excelize.CoordinatesToCellName(len(cols), n)
		if cerr != nil {
			return fmt.Errorf("xlsx: %w", cerr)
		}
		if err = sw.AddTable(&excelize.Table{Range: "A1:" + last, Name: "Transactions", StyleName: "TableStyleLight1"}); err != nil {
			return fmt.Errorf("xlsx: таблица: %w", err)
		}
	}

	if err = sw.Flush(); err != nil {
		return fmt.Errorf("xlsx: %w", err)
	}
	if err = f.Write(w); err != nil {
		return fmt.Errorf("xlsx: %w", err)
	}

	return nil
}

// cell — значение ячейки; nil — пустая: пустая сумма не ноль.
func cell(c Column, t model.Transaction, style int) (any, error) {
	if c.kind == day {
		if d := c.day(t); d.Valid {
			return excelize.Cell{StyleID: style, Value: d.Time}, nil
		}

		return nil, nil
	}

	s := c.text(t)
	if s == "" {
		return nil, nil
	}
	if c.kind == text {
		return s, nil
	}

	// Числа в Excel двоичные сами по себе; NUMERIC(17,2) до сотен триллионов
	// доезжает до них без потери тиынов.
	v, err := strconv.ParseFloat(s, 64)

	return excelize.Cell{StyleID: style, Value: v}, err
}
