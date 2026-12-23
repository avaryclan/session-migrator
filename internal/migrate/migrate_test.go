package migrate

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

const (
	accA = "aaaaaaaa-0000-4000-8000-000000000001"
	accB = "bbbbbbbb-0000-4000-8000-000000000002"
	org  = "cccccccc-0000-4000-8000-000000000003"
)

func id(n int) string   { return fmt.Sprintf("00000000-0000-4000-8000-%012d", n) }
func card(n int) string { return "local_" + id(n) + ".json" }

func put(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func snapshot(t *testing.T, dir string) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(p)
		files[p] = string(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func same(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if w, ok := b[k]; !ok || w != v {
			return false
		}
	}
	return true
}

// setup: 1 ordinary, 2 scheduled (latest), 3 already in B, 4 deleted in B,
// 5 without a conversation, 6 in an unfamiliar format, 7 archived.
func setup(t *testing.T) (p Paths, a, b string) {
	t.Helper()
	base := t.TempDir()
	p = Paths{
		SessionRoots:   []string{filepath.Join(base, "sessions")},
		TranscriptRoot: filepath.Join(base, "projects"),
		BackupRoot:     filepath.Join(base, "backup"),
		Custom:         true,
	}
	a = filepath.Join(p.SessionRoots[0], accA, org)
	b = filepath.Join(p.SessionRoots[0], accB, org)
	for n := 1; n <= 7; n++ {
		extra := ""
		switch n {
		case 2:
			extra = `,"scheduledTaskId":"daily"`
		case 7:
			extra = `,"isArchived":true`
		}
		text := fmt.Sprintf(`{"sessionId":"local_%s","cliSessionId":"%s","title":"Сессия %d","lastActivityAt":%d%s}`, id(n), id(100+n), n, 1700000000000+n, extra)
		if n == 6 {
			text = `{"id":"something new"}`
		}
		put(t, filepath.Join(a, card(n)), text)
		if n != 5 {
			put(t, filepath.Join(p.TranscriptRoot, "proj", id(100+n)+".jsonl"), "talk")
		}
	}
	put(t, filepath.Join(p.TranscriptRoot, "proj", id(101), "subagents", "x.jsonl"), "sub")
	put(t, filepath.Join(a, "scheduled-tasks.json"), "{}")
	put(t, filepath.Join(b, card(3)), `{"sessionId":"local_`+id(3)+`","title":"своя"}`)
	put(t, filepath.Join(b, "deleted_"+id(4)), "")
	return
}

func TestPlanStatuses(t *testing.T) {
	p, a, b := setup(t)
	cards, err := Plan(p, a, b)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]Status{card(1): Ready, card(2): Ready, card(3): Exists, card(4): Deleted, card(5): NoTranscript, card(6): Unknown, card(7): Ready}
	if len(cards) != len(want) {
		t.Fatalf("got %d cards", len(cards))
	}
	for _, c := range cards {
		if c.Status != want[c.Name] {
			t.Errorf("%s: got %s, want %s", c.Name, c.Status, want[c.Name])
		}
	}
	if c, ok := Trial(cards); !ok || c.Name != card(1) {
		t.Errorf("trial picked %s", c.Name)
	}
}

func TestMigrateAndUndo(t *testing.T) {
	p, a, b := setup(t)
	beforeA, beforeB, beforeT := snapshot(t, a), snapshot(t, b), snapshot(t, p.TranscriptRoot)

	run, err := Migrate(p, a, b, []string{card(1), card(7), card(1)})
	if err != nil {
		t.Fatal(err)
	}
	if len(run.Files) != 2 || !run.Complete {
		t.Fatalf("unexpected run: %+v", run)
	}
	if !same(beforeA, snapshot(t, a)) || !same(beforeT, snapshot(t, p.TranscriptRoot)) {
		t.Fatal("source account or conversations changed")
	}
	afterB := snapshot(t, b)
	if len(afterB) != len(beforeB)+2 || afterB[filepath.Join(b, card(1))] != beforeA[filepath.Join(a, card(1))] {
		t.Fatal("cards were not copied as they are")
	}
	dir := filepath.Join(p.BackupRoot, run.ID)
	for _, f := range []string{
		filepath.Join("cards-from", card(2)), filepath.Join("cards-to", card(3)),
		filepath.Join("projects", "proj", id(101)+".jsonl"),
		filepath.Join("projects", "proj", id(101), "subagents", "x.jsonl"),
	} {
		if !exists(filepath.Join(dir, f)) {
			t.Errorf("backup lacks %s", f)
		}
	}

	// Claude may have changed the copied card since; undo must keep that text.
	put(t, filepath.Join(b, card(1)), "changed")
	n, err := Undo(p, run.ID)
	if err != nil || n != 2 {
		t.Fatalf("undo: %d, %v", n, err)
	}
	if !same(beforeB, snapshot(t, b)) || !same(beforeA, snapshot(t, a)) || !same(beforeT, snapshot(t, p.TranscriptRoot)) {
		t.Fatal("undo did not restore the initial state")
	}
	if data, _ := os.ReadFile(filepath.Join(dir, "undone", card(1))); string(data) != "changed" {
		t.Error("undone card was not kept")
	}
	if _, err := Undo(p, run.ID); err == nil {
		t.Error("second undo must fail")
	}
	runs, err := Runs(p)
	if err != nil || len(runs) != 1 || runs[0].UndoneAt == nil {
		t.Errorf("runs: %+v, %v", runs, err)
	}
}

func TestRefusals(t *testing.T) {
	p, a, b := setup(t)
	before := snapshot(t, p.SessionRoots[0])
	for n := 3; n <= 6; n++ {
		if _, err := Migrate(p, a, b, []string{card(1), card(n)}); err == nil {
			t.Errorf("card %d must be refused", n)
		}
	}
	if _, err := Migrate(p, a, a, []string{card(1)}); err == nil {
		t.Error("same account must be refused")
	}
	if _, err := Migrate(p, a, t.TempDir(), []string{card(1)}); err == nil {
		t.Error("unknown target must be refused")
	}
	if _, err := Migrate(p, a, b, nil); err == nil {
		t.Error("empty choice must be refused")
	}
	for _, bad := range []string{"", ".", "..", "../x", "nope"} {
		if _, err := Undo(p, bad); err == nil {
			t.Errorf("undo %q must fail", bad)
		}
	}
	if !same(before, snapshot(t, p.SessionRoots[0])) {
		t.Fatal("a refused call changed the sessions")
	}
}

func TestUndoRejectsForeignManifest(t *testing.T) {
	p, a, b := setup(t)
	victim := filepath.Join(filepath.Dir(b), "victim.json")
	put(t, victim, "keep")
	dir := filepath.Join(p.BackupRoot, "x")
	put(t, filepath.Join(dir, "other.txt"), "")
	if err := saveRun(dir, Run{From: a, To: b, Files: []string{"../victim.json"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := Undo(p, "x"); err == nil || !exists(victim) {
		t.Fatal("undo must not leave the account folder")
	}
}

func TestNoBackupNoCopy(t *testing.T) {
	p, a, b := setup(t)
	before := snapshot(t, b)
	p.BackupRoot = filepath.Join(a, card(1)) // a file, so no folder can be made
	if _, err := Migrate(p, a, b, []string{card(1)}); err == nil {
		t.Fatal("must fail without a backup")
	}
	if !same(before, snapshot(t, b)) {
		t.Fatal("copied without a backup")
	}
}

func TestCopyFileNeverOverwrites(t *testing.T) {
	d := t.TempDir()
	put(t, filepath.Join(d, "a"), "new")
	put(t, filepath.Join(d, "b"), "old")
	if copyFile(filepath.Join(d, "a"), filepath.Join(d, "b")) == nil {
		t.Fatal("must fail")
	}
	if data, _ := os.ReadFile(filepath.Join(d, "b")); string(data) != "old" {
		t.Fatal("overwritten")
	}
}

// A computer where Claude moved from the old data folder to a new one.
func TestTwoDataFolders(t *testing.T) {
	base := t.TempDir()
	t.Setenv("LOCALAPPDATA", base)
	old := filepath.Join(base, "Roaming", "Claude", "claude-code-sessions")
	now := filepath.Join(base, "Claude-Data", "claude_x1", "claude-code-sessions")
	if got := profiles(base, "claude-code-sessions"); len(got) != 0 {
		t.Fatalf("nothing to find yet, got %v", got)
	}
	p := Paths{TranscriptRoot: filepath.Join(base, "projects"), BackupRoot: filepath.Join(base, "backup"), Custom: true}
	add := func(root, acc string, n int) {
		put(t, filepath.Join(root, acc, org, card(n)), fmt.Sprintf(`{"sessionId":"local_%s","cliSessionId":"%s","lastActivityAt":%d}`, id(n), id(100+n), 1700000000000+n))
		put(t, filepath.Join(p.TranscriptRoot, "p", id(100+n)+".jsonl"), "talk")
	}
	add(old, accA, 9) // the latest card is in the old folder on purpose
	add(old, accB, 1)
	add(now, accA, 2)
	add(now, accB, 3)
	put(t, filepath.Join(filepath.Dir(old), "config.json"), `{"lastKnownAccountUuid":"`+accA+`","lastActiveOrgUuid":"`+org+`"}`)
	put(t, filepath.Join(filepath.Dir(now), "config.json"), `{"lastKnownAccountUuid":"`+accB+`","lastActiveOrgUuid":"`+org+`"}`)
	past := time.Now().Add(-time.Hour)
	if err := os.Chtimes(filepath.Join(filepath.Dir(old), "config.json"), past, past); err != nil {
		t.Fatal(err)
	}
	p.SessionRoots = append([]string{old}, profiles(base, "claude-code-sessions")...)

	places, err := Discover(p)
	if err != nil || len(places) != 4 {
		t.Fatalf("%d places, %v", len(places), err)
	}
	in := func(root, acc string) string { return filepath.Join(root, acc, org) }
	if places[0].Path != in(now, accB) || !places[0].Active || places[1].Path != in(now, accA) || !places[1].InUse {
		t.Fatalf("wrong order: %+v", places)
	}
	for _, pl := range places[1:] {
		if pl.Active {
			t.Errorf("%s must not be active", pl.Path)
		}
	}
	if places[2].InUse || places[3].InUse {
		t.Error("the old folder must be marked")
	}
	if _, err := Migrate(p, in(now, accA), in(old, accB), []string{card(2)}); err == nil {
		t.Error("copying into the old folder must be refused")
	}
	for from, n := range map[string]int{in(now, accA): 2, in(old, accA): 9} {
		r, err := Migrate(p, from, in(now, accB), []string{card(n)})
		if err != nil || !exists(filepath.Join(in(now, accB), card(n))) {
			t.Fatalf("from %s: %v", from, err)
		}
		if _, err := Undo(p, r.ID); err != nil {
			t.Fatal(err)
		}
	}
}

func TestUndoStillWorksInOldFolder(t *testing.T) {
	p, a, b := setup(t)
	r, err := Migrate(p, a, b, []string{card(1)})
	if err != nil {
		t.Fatal(err)
	}
	now := filepath.Join(t.TempDir(), "claude-code-sessions")
	put(t, filepath.Join(filepath.Dir(now), "config.json"), "{}")
	put(t, filepath.Join(now, accB, org, "x"), "")
	p.SessionRoots = append(p.SessionRoots, now)
	if n, err := Undo(p, r.ID); err != nil || n != 1 {
		t.Fatalf("%d, %v", n, err)
	}
}
