// admin заводит администратора сайта и завершается.
//
// Нужен для чистой базы: пользователей заводят на сайте, а войти туда ещё
// некому. Годится и когда единственный администратор забыл пароль. Проверки —
// те же, что у формы на сайте (internal/users).
//
//	admin -login almas [-role cfo]
//
// Пароль спрашивается, а не передаётся флагом: из флага он попал бы в историю
// команд и в список процессов. Без терминала читается первая строка stdin.
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/guregu/null/v6"
	"github.com/jackc/pgerrcode"
	"github.com/jackc/pgx/v5/pgconn"
	"golang.org/x/term"

	"investudy_bot/internal/access"
	"investudy_bot/internal/config"
	"investudy_bot/internal/db"
	"investudy_bot/internal/logger"
	"investudy_bot/internal/model"
	"investudy_bot/internal/repository"
	"investudy_bot/internal/users"
)

func main() {
	logger.Init(slog.LevelWarn)

	login := flag.String("login", "", "логин для входа на сайт")
	// Права администратора глубину отчёта не дают, её задаёт роль.
	role := flag.String("role", string(access.CFO), "роль: какую часть отчёта видит")
	flag.Parse()

	if err := run(*login, *role); err != nil {
		fmt.Fprintln(os.Stderr, "Администратор не создан:", explain(err))
		os.Exit(1)
	}
}

func run(login, role string) error {
	if strings.TrimSpace(login) == "" {
		return errors.New("укажите логин: -login almas")
	}

	cfg, err := config.LoadPostgres()
	if err != nil {
		return err
	}

	// Пул, а не Conn: хранилище пользователей одно с сайтом и работает с ним.
	pool, err := db.NewPool(context.Background(), cfg)
	if err != nil {
		return err
	}
	defer pool.Close()

	password, err := readPassword()
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), cfg.Timeout)
	defer cancel()

	u, err := users.New(repository.NewUsers(pool)).Create(ctx,
		model.UserInput{Login: null.StringFrom(login), Role: role, IsAdmin: true}, password)
	if err != nil {
		return err
	}

	fmt.Printf("Администратор создан: логин %s, роль %s\n", u.Login.String, u.Role)

	return nil
}

func readPassword() (string, error) {
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		line, err := bufio.NewReader(os.Stdin).ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return "", fmt.Errorf("чтение пароля: %w", err)
		}

		return strings.TrimRight(line, "\r\n"), nil
	}

	// Ctrl+C посреди ввода оставил бы терминал без эха.
	state, err := term.GetState(fd)
	if err != nil {
		return "", fmt.Errorf("терминал: %w", err)
	}

	interrupt := make(chan os.Signal, 1)
	signal.Notify(interrupt, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(interrupt)

	go func() {
		<-interrupt
		_ = term.Restore(fd, state)
		fmt.Fprintln(os.Stderr)
		os.Exit(130)
	}()

	password, err := ask(fd, "Пароль: ")
	if err != nil {
		return "", err
	}

	again, err := ask(fd, "Ещё раз: ")
	if err != nil {
		return "", err
	}
	if password != again {
		return "", errors.New("пароли не совпали")
	}

	return password, nil
}

func ask(fd int, prompt string) (string, error) {
	fmt.Fprint(os.Stderr, prompt)
	b, err := term.ReadPassword(fd)
	// Enter без эха на новую строку не переводит.
	fmt.Fprintln(os.Stderr)
	if err != nil {
		return "", fmt.Errorf("чтение пароля: %w", err)
	}

	return string(b), nil
}

// explain говорит, что делать, там, где текст ошибки этого не подскажет.
func explain(err error) string {
	var invalid users.ValidationError
	if errors.As(err, &invalid) {
		return strings.Join(invalid.Problems, "; ")
	}

	if errors.Is(err, repository.ErrConflict) {
		return "такой логин уже занят"
	}

	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == pgerrcode.UndefinedTable {
		return "в базе нет таблиц, сначала накатите миграции (make migrate-up)"
	}

	return err.Error()
}
