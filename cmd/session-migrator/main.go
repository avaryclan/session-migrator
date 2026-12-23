// Command session-migrator is the console version of the tool.
package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"strconv"
	"time"

	"session-migrator/internal/migrate"
)

const usage = `Перенос локальных сессий Claude Code между учётными записями на одном компьютере.

  session-migrator list [-json]
  session-migrator plan -from N -to N [-json]
  session-migrator migrate -from N -to N [-trial] [-yes [-window]]
  session-migrator runs [-json]
  session-migrator undo НОМЕР_ПЕРЕНОСА [-yes [-window]]

N - номер из list или полный путь к папке учётной записи.
Без -yes команды migrate и undo только показывают, что будет сделано.
С -window они открывают отдельное окно, которое ждёт закрытия Claude.
`

func main() {
	args := os.Args[1:]
	inside := len(args) > 0 && args[0] == insideWindow
	if inside {
		args = args[1:]
		if err := useWindow(); err != nil {
			os.Exit(1)
		}
	}
	err := run(args, inside)
	if err != nil {
		fmt.Fprintln(os.Stderr, "Ошибка:", err)
	}
	if inside {
		fmt.Print("\nНажмите Enter, чтобы закрыть окно.")
		_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
	}
	if err != nil {
		os.Exit(1)
	}
}

// insideWindow marks the copy of the program started by -window.
const insideWindow = "in-window"

// waitForExit runs in the separate window before anything is changed.
func waitForExit(p migrate.Paths) error {
	fmt.Println("Закройте Claude через значок в трее или строке меню, а также claude в терминалах.")
	fmt.Println("Перенос начнётся сам. Чтобы отказаться, закройте это окно.")
	if err := migrate.WaitClosed(p, time.Second, 30*time.Minute); err != nil {
		return err
	}
	fmt.Println("Claude закрыт. Не открывайте его, пока не появится результат.")
	return nil
}

func run(args []string, inside bool) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		fmt.Print(usage)
		return nil
	}
	p, err := migrate.DefaultPaths()
	if err != nil {
		return err
	}
	cmd, rest := args[0], args[1:]
	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
	asJSON := fs.Bool("json", false, "вывод в JSON")
	from := fs.String("from", "", "откуда")
	to := fs.String("to", "", "куда")
	trial := fs.Bool("trial", false, "одна сессия для пробы")
	yes := fs.Bool("yes", false, "выполнить")
	window := fs.Bool("window", false, "ждать закрытия Claude в отдельном окне")
	id := ""
	if cmd == "undo" && len(rest) > 0 {
		id, rest = rest[0], rest[1:]
	}
	if err := fs.Parse(rest); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("лишний параметр %q", fs.Arg(0))
	}

	if *window && (!*yes || cmd != "migrate" && cmd != "undo") {
		return errors.New("-window работает только с migrate -yes и undo -yes")
	}
	const opened = "Открыто отдельное окно. Оно ждёт закрытия Claude до 30 минут."

	switch cmd {
	case "list":
		places, err := migrate.Discover(p)
		if err != nil {
			return err
		}
		if *asJSON {
			return printJSON(places)
		}
		if len(places) == 0 {
			fmt.Println("Учётные записи не найдены.")
		}
		for i, pl := range places {
			mark := ""
			if pl.Active {
				mark = " (текущая)"
			} else if !pl.InUse {
				mark = " (старая папка, Claude её не использует)"
			}
			fmt.Printf("[%d] учётная запись %s%s\n    организация %s; сессий: %d\n    папка %s\n", i+1, pl.Account, mark, pl.Org, pl.Count, pl.Path)
			for _, t := range pl.Recent {
				fmt.Printf("    - %s\n", t)
			}
		}
		return nil
	case "plan", "migrate":
		src, err := resolve(p, *from)
		if err != nil {
			return fmt.Errorf("-from: %w", err)
		}
		dst, err := resolve(p, *to)
		if err != nil {
			return fmt.Errorf("-to: %w", err)
		}
		cards, err := migrate.Plan(p, src, dst)
		if err != nil {
			return err
		}
		if cmd == "plan" && *asJSON {
			return printJSON(cards)
		}
		counts := map[migrate.Status]int{}
		var names []string
		for _, c := range cards {
			counts[c.Status]++
			if c.Status == migrate.Ready {
				names = append(names, c.Name)
			}
		}
		fmt.Printf("Можно перенести: %d; уже есть: %d; удалены в новой: %d; без переписки: %d; незнакомый формат: %d\n",
			counts[migrate.Ready], counts[migrate.Exists], counts[migrate.Deleted], counts[migrate.NoTranscript], counts[migrate.Unknown])
		if cmd == "plan" {
			return nil
		}
		if *trial {
			c, ok := migrate.Trial(cards)
			if !ok {
				return errors.New("нет подходящей сессии для пробы")
			}
			fmt.Println("Пробная сессия:", c.Title)
			names = []string{c.Name}
		}
		if len(names) == 0 {
			return nil
		}
		if !*yes {
			fmt.Printf("Будет перенесено: %d. Чтобы выполнить, добавьте -yes.\n", len(names))
			return nil
		}
		if *window {
			again := []string{insideWindow, "migrate", "-from", src, "-to", dst, "-yes"}
			if *trial {
				again = append(again, "-trial")
			}
			if err := openWindow(again); err != nil {
				return err
			}
			fmt.Println(opened)
			return nil
		}
		if inside {
			if err := waitForExit(p); err != nil {
				return err
			}
		}
		r, err := migrate.Migrate(p, src, dst, names)
		if err != nil {
			return err
		}
		fmt.Printf("Перенесено: %d. Номер переноса: %s\n", len(r.Files), r.ID)
		return nil
	case "runs":
		runs, err := migrate.Runs(p)
		if err != nil {
			return err
		}
		if *asJSON {
			return printJSON(runs)
		}
		if len(runs) == 0 {
			fmt.Println("Переносов ещё не было.")
		}
		for _, r := range runs {
			state := ""
			if r.UndoneAt != nil {
				state = " (отменён)"
			}
			fmt.Printf("%s: сессий %d%s\n", r.ID, len(r.Files), state)
		}
		return nil
	case "undo":
		if id == "" {
			return errors.New("укажите номер переноса из runs")
		}
		if !*yes {
			fmt.Printf("Будет отменён перенос %s. Чтобы выполнить, добавьте -yes.\n", id)
			return nil
		}
		if *window {
			if err := openWindow([]string{insideWindow, "undo", id, "-yes"}); err != nil {
				return err
			}
			fmt.Println(opened)
			return nil
		}
		if inside {
			if err := waitForExit(p); err != nil {
				return err
			}
		}
		n, err := migrate.Undo(p, id)
		if err != nil {
			return err
		}
		fmt.Println("Убрано карточек:", n)
		return nil
	}
	return fmt.Errorf("неизвестная команда %q", cmd)
}

func resolve(p migrate.Paths, v string) (string, error) {
	if v == "" {
		return "", errors.New("не указана учётная запись")
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return v, nil
	}
	places, err := migrate.Discover(p)
	if err != nil {
		return "", err
	}
	if n < 1 || n > len(places) {
		return "", fmt.Errorf("нет учётной записи с номером %d", n)
	}
	return places[n-1].Path, nil
}

func printJSON(v any) error {
	e := json.NewEncoder(os.Stdout)
	e.SetIndent("", "  ")
	return e.Encode(v)
}
