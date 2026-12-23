package export

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/guregu/null/v6"
	"github.com/xuri/excelize/v2"

	"investudy_bot/internal/model"
)

func tx(n int) model.Transaction {
	return model.Transaction{
		ID:          int64(n),
		Date:        null.TimeFrom(time.Date(2026, time.December, 1+n%28, 0, 0, 0, 0, time.UTC)),
		Period:      null.TimeFrom(time.Date(2026, time.December, 1, 0, 0, 0, 0, time.UTC)),
		SumDash:     null.StringFrom("-1234567.89"),
		ExRate:      null.StringFrom("512.12345678"),
		Division:    model.Ref{ID: 1, Name: "руководство и общее"},
		Item:        model.Ref{ID: 2, Name: "админ. расходы"},
		SubItem:     model.Ref{ID: 3, Name: "комиссия банка, платежных сервисов"},
		Sender:      null.StringFrom("ТОО Поставщик БИН 123456789012"),
		Description: null.StringFrom("Возмещение на основании Договора по Реестру Операций. Сумма комиссии 33018 тенге 80 тиын. Қазақ тілі: әғқңөұүһі"),
		Bank:        null.StringFrom("Kaspi"), Organization: null.StringFrom("Кушукпай2026"),
	}
}

func rows(txs ...model.Transaction) Rows {
	return func(yield func(model.Transaction, error) bool) {
		for _, t := range txs {
			if !yield(t, nil) {
				return
			}
		}
	}
}

// Файл и таблица на сайте показывают одно и то же: id, названия и порядок.
func TestColumnsMatchSite(t *testing.T) {
	src, err := os.ReadFile("../../web/src/pages/transactions/columns.ts")
	if err != nil {
		t.Fatal(err)
	}

	var site, own []string
	for _, m := range regexp.MustCompile(`\{ id: '(\w+)', title: '([^']+)'`).FindAllStringSubmatch(string(src), -1) {
		site = append(site, m[1]+" "+m[2])
	}
	for _, c := range columns() {
		own = append(own, c.ID+" "+c.Title)
	}

	if a, b := strings.Join(site, "\n"), strings.Join(own, "\n"); a != b || len(own) != 24 {
		t.Errorf("на сайте:\n%s\n\nв файле:\n%s", a, b)
	}
}

func TestXLSX(t *testing.T) {
	empty := model.Transaction{ID: 2, Sender: null.StringFrom("=1+1")}

	var buf bytes.Buffer
	if err := XLSX(&buf, Columns([]string{"sender", "ex_rate", "date", "sum_dash"}), rows(tx(0), empty)); err != nil {
		t.Fatal(err)
	}

	f, err := excelize.OpenReader(&buf)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()

	got, err := f.GetRows(sheet)
	if err != nil {
		t.Fatal(err)
	}
	// Порядок колонок — таблицы, а не запроса; пустые ячейки пусты.
	want := "[[Дата Сумма Контрагент Курс] [01.12.2026 -1,234,567.89 ТОО Поставщик БИН 123456789012 512.12345678] [  =1+1]]"
	if fmt.Sprint(got) != want {
		t.Errorf("лист:\n%v\nждали:\n%s", got, want)
	}

	// Сумма — число, а текст, похожий на формулу, — не формула.
	raw, err := f.GetCellValue(sheet, "B2", excelize.Options{RawCellValue: true})
	if err != nil || raw != "-1234567.89" {
		t.Errorf("сумма %q: %v", raw, err)
	}
	if typ, _ := f.GetCellType(sheet, "B2"); typ == excelize.CellTypeInlineString || typ == excelize.CellTypeSharedString {
		t.Error("сумма записана текстом")
	}
	if formula, _ := f.GetCellFormula(sheet, "C3"); formula != "" {
		t.Errorf("формула из текста: %s", formula)
	}
}

func TestEmptyFiles(t *testing.T) {
	var x, p bytes.Buffer
	if err := XLSX(&x, Columns(nil), rows()); err != nil || x.Len() == 0 {
		t.Errorf("xlsx: %v", err)
	}
	if err := PDF(&p, Info{Title: "Проводки"}, Columns(nil), rows()); err != nil || !bytes.HasPrefix(p.Bytes(), []byte("%PDF")) {
		t.Errorf("pdf: %v", err)
	}
}

// Ошибка чтения обрывает файл, а не отдаёт его неполным.
func TestReadErrorStops(t *testing.T) {
	boom := errors.New("база упала")
	broken := func(yield func(model.Transaction, error) bool) {
		_ = yield(tx(1), nil) && yield(model.Transaction{}, boom)
	}

	var buf bytes.Buffer
	if err := XLSX(&buf, Columns(nil), broken); !errors.Is(err, boom) || buf.Len() != 0 {
		t.Errorf("xlsx: %v, байт %d", err, buf.Len())
	}
	if err := PDF(&buf, Info{}, Columns(nil), broken); !errors.Is(err, boom) || buf.Len() != 0 {
		t.Errorf("pdf: %v, байт %d", err, buf.Len())
	}
}

// Заголовки помещаются в две строки шапки и не рвутся посреди слова.
func TestHeadersFit(t *testing.T) {
	d := newDoc(Info{}, Columns(nil))
	d.pdf.SetFont(font, "B", fontSize)
	for _, band := range d.bands {
		for _, c := range band {
			lines := d.pdf.SplitText(c.Title, c.w-2*padding)
			if len(lines) > 2 || strings.Join(lines, " ") != c.Title {
				t.Errorf("%s: %q", c.ID, lines)
			}
		}
	}
}

// Колонки по умолчанию встают на один лист, все 24 — на несколько полос; ни одна
// не теряется и не вылезает за поле.
func TestLayout(t *testing.T) {
	defaults := []string{"date", "sum_dash", "division", "item", "sub_item", "sender", "description", "comment2", "bank", "organization"}
	if n := len(layout(Columns(defaults))); n != 1 {
		t.Errorf("обычный набор — полос %d", n)
	}

	bands, i := layout(Columns(nil)), 0
	if len(bands) < 2 {
		t.Errorf("все колонки — полос %d", len(bands))
	}
	for _, band := range bands {
		for _, c := range band {
			if c.index != i || c.w < c.width {
				t.Errorf("колонка %s: место %d, ширина %.1f", c.ID, c.index, c.w)
			}
			i++
		}
		if last := band[len(band)-1]; last.x+last.w > pageWidth-margin+0.01 {
			t.Errorf("полоса до %.1f мм", last.x+last.w)
		}
	}
	if i != 24 {
		t.Errorf("разложено колонок %d", i)
	}
}

func TestPDFPages(t *testing.T) {
	weird := tx(0)
	weird.Description = null.StringFrom("эмодзи 😀\nперенос\tтаб " + strings.Repeat("оченьдлинноеслово", 400))

	txs := []model.Transaction{weird}
	for n := range 100 {
		txs = append(txs, tx(n))
	}

	cols := Columns(nil)
	d := newDoc(Info{Title: "Проводки", Details: strings.Repeat("Статья: доходы; ", 50)}, cols)
	for i, v := range txs {
		d.add(i+1, v)
		if d.height > pageHeight-2*margin-titleHeight {
			t.Fatalf("строки выше листа: %.1f мм", d.height)
		}
	}
	d.flush()

	// Полосы идут парами листов: на каждой одни и те же строки.
	if d.pages%len(d.bands) != 0 || d.pages < 2*len(d.bands) {
		t.Errorf("листов %d, полос %d", d.pages, len(d.bands))
	}

	var buf bytes.Buffer
	if err := d.pdf.Output(&buf); err != nil {
		t.Fatal(err)
	}
}

func BenchmarkFiles(b *testing.B) {
	const count = 29000
	many := func(yield func(model.Transaction, error) bool) {
		for n := range count {
			if !yield(tx(n), nil) {
				return
			}
		}
	}
	for name, write := range map[string]func(*bytes.Buffer) error{
		"xlsx":    func(w *bytes.Buffer) error { return XLSX(w, Columns(nil), many) },
		"pdf-10":  func(w *bytes.Buffer) error { return PDF(w, Info{}, Columns(nil)[:10], many) },
		"pdf-все": func(w *bytes.Buffer) error { return PDF(w, Info{}, Columns(nil), many) },
	} {
		b.Run(name, func(b *testing.B) {
			for b.Loop() {
				var buf bytes.Buffer
				if err := write(&buf); err != nil {
					b.Fatal(err)
				}
				b.ReportMetric(float64(buf.Len())/1e6, "МБ")
			}
		})
	}
}
