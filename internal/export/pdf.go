package export

import (
	_ "embed"
	"fmt"
	"io"
	"strings"

	"codeberg.org/go-pdf/fpdf"

	"investudy_bot/internal/lib/money"
	"investudy_bot/internal/model"
)

// Шрифт вшит: в образе alpine шрифтов нет, а встроенные в PDF не знают кириллицы.
// DejaVu выбран за казахские буквы — они есть в именах и назначениях платежей.
var (
	//go:embed font/DejaVuSans.ttf
	fontRegular []byte
	//go:embed font/DejaVuSans-Bold.ttf
	fontBold []byte
)

// Размеры листа, мм: A4 в альбомной ориентации.
const (
	pageWidth, pageHeight = 297.0, 210.0
	margin                = 10.0
	titleHeight           = 9.0
	lineHeight            = 3.2
	padding               = 1.0
	fontSize              = 7.0
	numberWidth           = 11.0
	font                  = "dejavu"
	maxLines              = 40
)

// Info — шапка каждого листа.
type Info struct {
	// Title — что за проводки; Details — срез, отборы, итог.
	Title, Details string
}

// PDF пишет проводки таблицей. Колонки, которым не хватило ширины листа, идут
// следующими листами — с теми же строками и их номерами, а не мельчают до
// нечитаемого.
func PDF(w io.Writer, info Info, cols []Column, rows Rows) error {
	d := newDoc(info, cols)

	n := 0
	for t, err := range rows {
		if err != nil {
			return err
		}

		n++
		d.add(n, t)
	}

	d.flush()
	if d.pages == 0 {
		d.page(d.bands[0])
	}

	if err := d.pdf.Output(w); err != nil {
		return fmt.Errorf("pdf: %w", err)
	}

	return nil
}

// placed — колонка на листе.
type placed struct {
	Column
	// index — место в строке таблицы: у каждой полосы свои колонки одной строки.
	index int
	x, w  float64
}

type row struct {
	number string
	cells  [][]string
	height float64
}

type doc struct {
	pdf  *fpdf.Fpdf
	info Info
	// bands — полосы: какие колонки стоят на одном листе.
	bands [][]placed
	cols  int
	// rows — строки, ждущие листа; height — сколько они займут.
	rows   []row
	height float64
	pages  int
}

func newDoc(info Info, cols []Column) *doc {
	pdf := fpdf.New("L", "mm", "A4", "")
	pdf.AddUTF8FontFromBytes(font, "", fontRegular)
	pdf.AddUTF8FontFromBytes(font, "B", fontBold)
	pdf.SetAutoPageBreak(false, 0)
	pdf.SetMargins(margin, margin, margin)
	// Поля ячеек считаются здесь; свои SplitText вычел бы ещё раз.
	pdf.SetCellMargin(0)
	pdf.SetTitle(info.Title, true)
	pdf.AliasNbPages("{pages}")
	pdf.SetLineWidth(0.1)
	pdf.SetDrawColor(200, 204, 210)
	pdf.SetFillColor(240, 242, 245)
	pdf.SetFont(font, "", fontSize)

	return &doc{pdf: pdf, info: info, bands: layout(cols), cols: len(cols)}
}

// layout раскладывает колонки по полосам и раздаёт остаток ширины длинным текстам.
func layout(cols []Column) [][]placed {
	const free = pageWidth - 2*margin - numberWidth

	var bands [][]placed
	used := free
	for i, c := range cols {
		if used+c.width > free {
			bands, used = append(bands, nil), 0
		}
		last := len(bands) - 1
		bands[last] = append(bands[last], placed{Column: c, index: i, w: c.width})
		used += c.width
	}

	for _, band := range bands {
		rest, grow := free, 0.0
		for _, c := range band {
			rest -= c.w
			grow += c.grow
		}

		x := margin + numberWidth
		for i := range band {
			if grow > 0 {
				band[i].w += rest * band[i].grow / grow
			}
			band[i].x = x
			x += band[i].w
		}
	}

	return bands
}

// add ставит проводку в очередь и выводит листы, когда они заполнены.
func (d *doc) add(n int, t model.Transaction) {
	r := row{number: fmt.Sprint(n), cells: make([][]string, d.cols)}

	lines := 1
	for _, band := range d.bands {
		for _, c := range band {
			r.cells[c.index] = d.lines(c, t)
			lines = max(lines, len(r.cells[c.index]))
		}
	}
	r.height = float64(lines)*lineHeight + 2*padding

	const free = pageHeight - 2*margin - titleHeight - (2*lineHeight + 2*padding)
	if d.height+r.height > free {
		d.flush()
	}
	d.rows, d.height = append(d.rows, r), d.height+r.height
}

// lines — текст ячейки, разбитый по ширине колонки.
func (d *doc) lines(c placed, t model.Transaction) []string {
	switch c.kind {
	case day:
		if v := c.day(t); v.Valid {
			return []string{v.Time.Format("02.01.2006")}
		}

		return nil
	case amount:
		return []string{money.FormatDecimal(c.text(t))}
	case rate:
		return []string{strings.Replace(trimZeros(c.text(t)), ".", ",", 1)}
	}

	s := printable(c.text(t))
	if s == "" {
		return nil
	}

	out := d.pdf.SplitText(s, c.w-2*padding)
	if len(out) > maxLines {
		// Строка выше листа не поместилась бы никуда.
		out = append(out[:maxLines-1], "…")
	}

	return out
}

// flush выводит накопленные строки: по листу на каждую полосу колонок.
func (d *doc) flush() {
	if len(d.rows) == 0 {
		return
	}

	for _, band := range d.bands {
		y := d.page(band)
		for _, r := range d.rows {
			d.pdf.Text(margin+padding, baseline(y, 0), r.number)
			for _, c := range band {
				for i, s := range r.cells[c.index] {
					d.pdf.Text(d.textX(c, s), baseline(y, i), s)
				}
			}
			y += r.height
			d.pdf.Line(margin, y, pageWidth-margin, y)
		}
	}

	d.rows, d.height = d.rows[:0], 0
}

// page начинает лист: заголовок, номер, шапка таблицы. Возвращает, где строки.
func (d *doc) page(band []placed) float64 {
	d.pdf.AddPage()
	d.pages++

	d.pdf.SetFont(font, "B", 9)
	d.pdf.Text(margin, margin+2.5, d.info.Title)
	d.pdf.SetFont(font, "", fontSize)
	d.pdf.Text(margin, margin+6.5, d.fit(d.info.Details, pageWidth-2*margin-30))
	page := fmt.Sprintf("%d из {pages}", d.pages)
	d.pdf.Text(pageWidth-margin-18, margin+2.5, page)

	y, height := margin+titleHeight, 2*lineHeight+2*padding
	d.pdf.Rect(margin, y, pageWidth-2*margin, height, "F")
	d.pdf.SetFont(font, "B", fontSize)
	d.pdf.Text(margin+padding, baseline(y, 0), "№")
	for _, c := range band {
		for i, s := range d.pdf.SplitText(c.Title, c.w-2*padding) {
			d.pdf.Text(d.textX(c, s), baseline(y, i), s)
		}
	}
	d.pdf.SetFont(font, "", fontSize)

	return y + height
}

// textX — начало строки: суммы и курс прижаты вправо, разряд под разрядом.
func (d *doc) textX(c placed, s string) float64 {
	if c.kind == amount || c.kind == rate {
		return c.x + c.w - padding - d.pdf.GetStringWidth(s)
	}

	return c.x + padding
}

// fit обрезает строку по ширине: отборов может быть выбрано сколько угодно.
func (d *doc) fit(s string, w float64) string {
	if d.pdf.GetStringWidth(s) <= w {
		return s
	}

	return d.pdf.SplitText(s, w-3)[0] + "…"
}

func baseline(y float64, line int) float64 {
	return y + padding + float64(line)*lineHeight + 2.4
}

// printable убирает то, чего нет в шрифте: управляющие символы и знаки за
// пределами основной плоскости Юникода (эмодзи) — на них fpdf падает.
func printable(s string) string {
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		switch {
		case r > 0xFFFF:
			return '?'
		case r < ' ':
			return ' '
		}

		return r
	}, s))
}

func trimZeros(s string) string {
	if !strings.Contains(s, ".") {
		return s
	}

	return strings.TrimRight(strings.TrimRight(s, "0"), ".")
}
