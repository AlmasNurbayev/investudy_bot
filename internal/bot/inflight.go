package bot

import (
	"context"
	"sync"
	"time"

	tg "github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"

	"investudy_bot/internal/logger"
)

// shutdownGrace — сколько начатые команды могут заканчивать после сигнала
// остановки. С запасом меньше 10 секунд, которые Docker ждёт до SIGKILL.
const shutdownGrace = 5 * time.Second

// inflight ведёт счёт выполняющимся командам, чтобы остановка их дождалась.
//
// Библиотека этого не делает: обработчик она запускает в горутине, о которой
// сразу забывает, а контекст ему даёт тот же, что отменяет сигнал. Человек,
// нажавший кнопку перед самой выкладкой, не получал ни отчёта, ни ошибки.
type inflight struct {
	wg sync.WaitGroup
	// ctx — контекст всех команд. Свой, а не от Run: сигнал прекращает приём
	// новых, а начатые отменяет только истёкший срок.
	ctx   context.Context
	abort context.CancelFunc
}

func newInflight() *inflight {
	f := &inflight{}
	f.ctx, f.abort = context.WithCancel(context.Background())

	return f
}

// track — внешний middleware: выполняет команду в горутине и учитывает её.
//
// Работает только вместе с WithNotAsyncHandlers: тогда сам track вызывается
// в горутине приёма, и к возврату api.Start учтено всё принятое. Без неё
// команда могла бы попасть в счёт уже после того, как wait досчитал до нуля.
func (f *inflight) track(next tg.HandlerFunc) tg.HandlerFunc {
	return func(_ context.Context, api *tg.Bot, update *models.Update) {
		f.wg.Go(func() { next(f.ctx, api, update) })
	}
}

// wait ждёт начатые команды не дольше grace, затем отменяет их контекст —
// вместе с ним запросы к базе и Telegram.
func (f *inflight) wait(grace time.Duration) {
	defer f.abort()

	done := make(chan struct{})
	go func() {
		f.wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		return
	case <-time.After(grace):
	}

	logger.WRN("bot: команды прерваны остановкой", "grace", grace)
	f.abort()

	// Отменённым нужно мгновение, чтобы вернуть соединения с базой. Срок и
	// здесь: не заметивший отмены обработчик не должен держать процесс.
	select {
	case <-done:
	case <-time.After(time.Second):
	}
}
