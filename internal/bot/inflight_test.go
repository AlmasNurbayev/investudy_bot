package bot

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	tg "github.com/go-telegram/bot"

	"investudy_bot/internal/config"
	"investudy_bot/internal/model"
	"investudy_bot/internal/repository"
)

// usersFunc — проверка доступа, которой тест задаёт длительность: она идёт
// внутри команды, поэтому изображает и долгий запрос к базе.
type usersFunc func(ctx context.Context) error

func (f usersFunc) UserByTelegramID(ctx context.Context, _ int64) (model.User, error) {
	return model.User{}, f(ctx)
}

// startBot запускает бота против поддельного Telegram, который присылает
// messages сообщений и складывает отправленные ответы в replies.
func startBot(t *testing.T, users Users, grace time.Duration, messages int) (stop func(), done <-chan struct{}, replies <-chan struct{}) {
	t.Helper()

	sent := make(chan struct{}, messages)

	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		// Пока тело не прочитано, сервер не замечает обрыва клиента, и
		// висящий getUpdates не дал бы ему закрыться.
		_, _ = io.Copy(io.Discard, r.Body)

		switch {
		case strings.HasSuffix(r.URL.Path, "/getUpdates"):
			if messages == 0 {
				<-r.Context().Done()
				return
			}

			var updates []string
			for ; messages > 0; messages-- {
				updates = append(updates, fmt.Sprintf(
					`{"update_id":%d,"message":{"message_id":1,"date":1,"text":"x","from":{"id":7},"chat":{"id":7,"type":"private"}}}`, messages))
			}

			_, _ = fmt.Fprintf(w, `{"ok":true,"result":[%s]}`, strings.Join(updates, ","))
		case strings.HasSuffix(r.URL.Path, "/sendMessage"):
			sent <- struct{}{}
			_, _ = fmt.Fprint(w, `{"ok":true,"result":{"message_id":2,"date":1,"chat":{"id":7,"type":"private"}}}`)
		default:
			_, _ = fmt.Fprint(w, `{"ok":true,"result":true}`)
		}
	})

	srv := httptest.NewServer(mux)
	t.Cleanup(func() { srv.CloseClientConnections(); srv.Close() })

	b, err := newBot(config.TelegramConfig{Token: "1:x"}, nil, users, tg.WithServerURL(srv.URL), tg.WithSkipGetMe())
	if err != nil {
		t.Fatal(err)
	}
	b.grace = grace

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)

	finished := make(chan struct{})
	go func() {
		defer close(finished)
		_ = b.Run(ctx)
	}()

	return cancel, finished, sent
}

func within(t *testing.T, ch <-chan struct{}, d time.Duration, msg string) {
	t.Helper()

	select {
	case <-ch:
	case <-time.After(d):
		t.Fatal(msg)
	}
}

// Команды, начатые до сигнала, получают ответ, и Run возвращается только
// после него: следом main закрывает пул. Команд две — они идут параллельно.
func TestStopWaitsForCommands(t *testing.T) {
	started, release := make(chan struct{}, 2), make(chan struct{})

	stop, done, replies := startBot(t, usersFunc(func(ctx context.Context) error {
		started <- struct{}{}

		select {
		case <-release:
			return repository.ErrNotFound
		case <-ctx.Done():
			return ctx.Err()
		}
	}), 5*time.Second, 2)

	within(t, started, 2*time.Second, "первая команда не началась")
	within(t, started, 2*time.Second, "вторая команда ждёт первую: параллельность потеряна")
	stop()

	select {
	case <-done:
		t.Fatal("Run вернулся, не дождавшись команд")
	case <-time.After(200 * time.Millisecond):
	}

	close(release)
	within(t, done, 2*time.Second, "команды закончились, а Run не вернулся")

	if n := len(replies); n != 2 {
		t.Errorf("отправлено ответов: %d, ждали 2", n)
	}
}

// Зависшая команда остановку не держит: по истечении срока её контекст
// отменяется, и запрос к базе прерывается.
func TestStopAbortsStuckCommand(t *testing.T) {
	started, canceled := make(chan struct{}), make(chan struct{})

	stop, done, _ := startBot(t, usersFunc(func(ctx context.Context) error {
		close(started)
		<-ctx.Done()
		close(canceled)

		return ctx.Err()
	}), 100*time.Millisecond, 1)

	within(t, started, 2*time.Second, "команда не началась")
	stop()
	within(t, done, 2*time.Second, "зависшая команда держит остановку")
	within(t, canceled, time.Second, "контекст зависшей команды не отменён")
}

// Без начатых команд остановка срока не ждёт.
func TestStopIsImmediateWhenIdle(t *testing.T) {
	stop, done, _ := startBot(t, usersFunc(func(context.Context) error { return nil }), 5*time.Second, 0)

	time.Sleep(100 * time.Millisecond)
	stop()
	within(t, done, time.Second, "без команд остановка ждёт grace")
}
