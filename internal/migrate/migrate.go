package migrate

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// ErrClaudeRunning is returned while Claude is open: it could overwrite or
// miss the changes.
var ErrClaudeRunning = errors.New("Claude ещё работает: закройте приложение через значок в трее или строке меню и claude в терминалах")

var claudeRunning = ClaudeRunning // replaced in tests

const manifestName = "manifest.json"

// Run describes one migration; it is stored next to its backup.
type Run struct {
	ID       string     `json:"id"`
	Created  time.Time  `json:"created"`
	From     string     `json:"from"`
	To       string     `json:"to"`
	Files    []string   `json:"files"`
	Complete bool       `json:"complete"`
	UndoneAt *time.Time `json:"undoneAt,omitempty"`
}

func checkClosed(p Paths) error {
	if p.Custom {
		return nil
	}
	running, err := claudeRunning()
	if err != nil {
		return fmt.Errorf("не удалось проверить, закрыт ли Claude: %w", err)
	}
	if running {
		return ErrClaudeRunning
	}
	return nil
}

func pick(p Paths, from, to string) (src, dst Place, err error) {
	places, err := Discover(p)
	if err != nil {
		return
	}
	for _, pl := range places {
		if pl.Path == from {
			src = pl
		}
		if pl.Path == to {
			dst = pl
		}
	}
	if src.Path == "" || dst.Path == "" {
		err = errors.New("учётная запись не найдена на этом компьютере")
	} else if src.Path == dst.Path {
		err = errors.New("выбрана одна и та же учётная запись")
	} else if !dst.InUse {
		err = errors.New("Claude больше не использует папку, куда вы переносите: сессии там не будут видны. Выберите учётную запись с пометкой «текущая»")
	}
	return
}

// Plan lists the source sessions and says which of them can be copied.
func Plan(p Paths, from, to string) ([]Card, error) {
	src, dst, err := pick(p, from, to)
	if err != nil {
		return nil, err
	}
	talks, err := transcripts(p.TranscriptRoot)
	if err != nil {
		return nil, err
	}
	for i := range src.cards {
		c := &src.cards[i]
		id := strings.TrimSuffix(strings.TrimPrefix(c.Name, "local_"), ".json")
		switch {
		case !c.valid:
			c.Status = Unknown
		case exists(filepath.Join(dst.Path, c.Name)):
			c.Status = Exists
		case exists(filepath.Join(dst.Path, "deleted_"+id)):
			c.Status = Deleted
		case len(talks[c.transcriptID]) == 0:
			c.Status = NoTranscript
		default:
			c.Status = Ready
		}
	}
	return src.cards, nil
}

// Trial picks the session to try first: the latest ordinary one.
func Trial(cards []Card) (Card, bool) {
	for _, c := range cards {
		if c.Status == Ready && !c.Archived && !c.Scheduled {
			return c, true
		}
	}
	return Card{}, false
}

// Migrate backs up both accounts' cards and the chosen conversations, then
// copies the chosen cards. If a copy fails, the ones already made are removed.
func Migrate(p Paths, from, to string, names []string) (Run, error) {
	if len(names) == 0 {
		return Run{}, errors.New("не выбрано ни одной сессии")
	}
	if err := checkClosed(p); err != nil {
		return Run{}, err
	}
	cards, err := Plan(p, from, to)
	if err != nil {
		return Run{}, err
	}
	byName := map[string]Card{}
	for _, c := range cards {
		byName[c.Name] = c
	}
	talks, err := transcripts(p.TranscriptRoot)
	if err != nil {
		return Run{}, err
	}

	run := Run{Created: time.Now(), From: from, To: to}
	seen := map[string]bool{}
	for _, n := range names {
		c, ok := byName[n]
		if !ok || c.Status != Ready {
			return Run{}, fmt.Errorf("сессию %s нельзя перенести, обновите список", n)
		}
		if !seen[n] {
			seen[n] = true
			run.Files = append(run.Files, n)
		}
	}

	dir, err := newRunDir(p.BackupRoot, run.Created)
	if err != nil {
		return Run{}, err
	}
	run.ID = filepath.Base(dir)
	if err := backup(p, dir, run, byName, talks); err != nil {
		return Run{}, fmt.Errorf("резервная копия не создана, ничего не перенесено: %w", err)
	}
	if err := saveRun(dir, run); err != nil {
		return Run{}, err
	}
	// The backup takes time; Claude may have been opened meanwhile.
	if err := checkClosed(p); err != nil {
		return Run{}, errors.Join(err, os.Remove(filepath.Join(dir, manifestName)))
	}

	var made []string
	for _, n := range run.Files {
		target := filepath.Join(to, n)
		if err := copyFile(filepath.Join(from, n), target); err != nil {
			errs := []error{fmt.Errorf("перенос прерван и отменён: %w", err)}
			for _, m := range made {
				errs = append(errs, os.Remove(m))
			}
			if joined := errors.Join(errs[1:]...); joined == nil {
				errs = append(errs, os.Remove(filepath.Join(dir, manifestName)))
			}
			return Run{}, errors.Join(errs...)
		}
		made = append(made, target)
	}
	run.Complete = true
	return run, saveRun(dir, run)
}

func backup(p Paths, dir string, run Run, cards map[string]Card, talks map[string][]string) error {
	for label, place := range map[string]string{"cards-from": run.From, "cards-to": run.To} {
		if err := copyTree(place, filepath.Join(dir, label)); err != nil {
			return err
		}
	}
	done := map[string]bool{}
	for _, n := range run.Files {
		for _, file := range talks[cards[n].transcriptID] {
			if done[file] {
				continue
			}
			done[file] = true
			rel, err := filepath.Rel(p.TranscriptRoot, file)
			if err != nil {
				return err
			}
			target := filepath.Join(dir, "projects", rel)
			if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
				return err
			}
			if err := copyFile(file, target); err != nil {
				return err
			}
			// Subagent logs and large results sit in a folder with the same name.
			extra := strings.TrimSuffix(file, filepath.Ext(file))
			if exists(extra) {
				if err := copyTree(extra, strings.TrimSuffix(target, filepath.Ext(target))); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// Runs lists the migrations made on this computer, latest first.
func Runs(p Paths) ([]Run, error) {
	runs := []Run{}
	entries, err := os.ReadDir(p.BackupRoot)
	if os.IsNotExist(err) {
		return runs, nil
	}
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		if r, err := loadRun(filepath.Join(p.BackupRoot, e.Name())); err == nil {
			runs = append(runs, r)
		}
	}
	sort.SliceStable(runs, func(i, j int) bool { return runs[i].Created.After(runs[j].Created) })
	return runs, nil
}

// Undo moves the cards a migration made out of the target account into its
// backup folder and returns how many there were. Conversations stay in place.
func Undo(p Paths, id string) (int, error) {
	if id == "" || id != filepath.Base(id) || id == "." || id == ".." {
		return 0, errors.New("неверный номер переноса")
	}
	if err := checkClosed(p); err != nil {
		return 0, err
	}
	dir := filepath.Join(p.BackupRoot, id)
	run, err := loadRun(dir)
	if err != nil {
		return 0, fmt.Errorf("перенос %s не найден: %w", id, err)
	}
	if run.UndoneAt != nil {
		return 0, errors.New("этот перенос уже отменён")
	}
	places, err := Discover(p)
	if err != nil {
		return 0, err
	}
	known := false
	for _, pl := range places {
		known = known || pl.Path == run.To
	}
	if !known {
		return 0, errors.New("учётная запись, в которую переносили, не найдена")
	}
	removed := filepath.Join(dir, "undone")
	if err := os.MkdirAll(removed, 0o700); err != nil {
		return 0, err
	}
	count := 0
	for _, n := range run.Files {
		if !cardName.MatchString(n) {
			return count, fmt.Errorf("неожиданное имя файла в описании переноса: %q", n)
		}
		src := filepath.Join(run.To, n)
		if !exists(src) {
			continue
		}
		kept := filepath.Join(removed, n)
		if exists(kept) {
			return count, fmt.Errorf("в резервной копии уже есть %s", n)
		}
		// Copy then remove: the backup may be on another drive.
		if err := copyFile(src, kept); err != nil {
			return count, err
		}
		if err := os.Remove(src); err != nil {
			return count, errors.Join(err, os.Remove(kept))
		}
		count++
	}
	now := time.Now()
	run.UndoneAt = &now
	return count, saveRun(dir, run)
}

func newRunDir(root string, t time.Time) (string, error) {
	if err := os.MkdirAll(root, 0o700); err != nil {
		return "", err
	}
	base := filepath.Join(root, t.Format("20060102-150405"))
	for i := 1; i < 100; i++ {
		dir := base
		if i > 1 {
			dir = fmt.Sprintf("%s-%d", base, i)
		}
		err := os.Mkdir(dir, 0o700)
		if err == nil {
			return dir, nil
		}
		if !os.IsExist(err) {
			return "", err
		}
	}
	return "", errors.New("не удалось создать папку резервной копии")
}

func saveRun(dir string, r Run) error {
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(dir, manifestName+".tmp")
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(dir, manifestName))
}

func loadRun(dir string) (Run, error) {
	var r Run
	data, err := os.ReadFile(filepath.Join(dir, manifestName))
	if err != nil {
		return r, err
	}
	if err := json.Unmarshal(data, &r); err != nil {
		return r, err
	}
	r.ID = filepath.Base(dir)
	return r, nil
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

// copyFile never overwrites and leaves nothing behind when it fails.
func copyFile(src, dst string) (err error) {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	info, err := in.Stat()
	if err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if err == nil {
		err = out.Sync()
	}
	err = errors.Join(err, out.Close())
	if err == nil {
		err = os.Chtimes(dst, info.ModTime(), info.ModTime())
	}
	if err != nil {
		err = errors.Join(err, os.Remove(dst))
	}
	return err
}

func copyTree(src, dst string) error {
	return filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o700)
		}
		if !d.Type().IsRegular() {
			return nil
		}
		return copyFile(path, target)
	})
}
