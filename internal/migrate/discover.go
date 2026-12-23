package migrate

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

var (
	cardName = regexp.MustCompile(`^local_[0-9a-fA-F-]{36}\.json$`)
	uuidName = regexp.MustCompile(`^[0-9a-fA-F]{8}(-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}$`)
)

// Status says whether a card can be copied to the chosen account.
type Status string

const (
	Ready        Status = "ready"
	Exists       Status = "exists"        // the target already has it
	Deleted      Status = "deleted"       // it was deleted in the target
	NoTranscript Status = "no_transcript" // there is no conversation to open
	Unknown      Status = "unknown"       // the card has an unfamiliar format
)

// Card is one session in an account's list.
type Card struct {
	Name         string    `json:"name"`
	Title        string    `json:"title"`
	Cwd          string    `json:"cwd"`
	LastActivity time.Time `json:"lastActivity"`
	Archived     bool      `json:"archived"`
	Scheduled    bool      `json:"scheduled"`
	Status       Status    `json:"status"`

	transcriptID string
	valid        bool
}

// Place is the session folder of one account in one organization.
type Place struct {
	Path string `json:"path"`
	// Active marks the account Claude is signed in to now.
	Active bool `json:"active"`
	// InUse is false for a data folder that an earlier installation of Claude
	// left behind: the app does not show what is copied there.
	InUse        bool      `json:"inUse"`
	Account      string    `json:"account"`
	Org          string    `json:"org"`
	Count        int       `json:"count"`
	LastActivity time.Time `json:"lastActivity"`
	Recent       []string  `json:"recent"`

	cards []Card
}

// Discover lists the accounts found on this computer: the active one first,
// then the latest.
func Discover(p Paths) ([]Place, error) {
	places := []Place{}
	current, account, activeOrg := currentRoot(p.SessionRoots)
	for _, root := range p.SessionRoots {
		accounts, err := os.ReadDir(root)
		if err != nil {
			return nil, err
		}
		for _, a := range accounts {
			if !a.IsDir() || !uuidName.MatchString(a.Name()) {
				continue
			}
			orgs, err := os.ReadDir(filepath.Join(root, a.Name()))
			if err != nil {
				return nil, err
			}
			for _, o := range orgs {
				if !o.IsDir() || !uuidName.MatchString(o.Name()) {
					continue
				}
				pl := Place{Path: filepath.Join(root, a.Name(), o.Name()), Account: a.Name(), Org: o.Name(), Recent: []string{}, InUse: root == current}
				pl.Active = pl.InUse && strings.EqualFold(pl.Account, account) && strings.EqualFold(pl.Org, activeOrg)
				if pl.cards, err = readCards(pl.Path); err != nil {
					return nil, err
				}
				pl.Count = len(pl.cards)
				for _, c := range pl.cards {
					if c.LastActivity.After(pl.LastActivity) {
						pl.LastActivity = c.LastActivity
					}
					if c.Title != "" && len(pl.Recent) < 3 {
						pl.Recent = append(pl.Recent, c.Title)
					}
				}
				places = append(places, pl)
			}
		}
	}
	sort.SliceStable(places, func(i, j int) bool {
		a, b := places[i], places[j]
		if a.Active != b.Active {
			return a.Active
		}
		if a.InUse != b.InUse {
			return a.InUse
		}
		return a.LastActivity.After(b.LastActivity)
	})
	return places, nil
}

// currentRoot tells which data folder Claude uses now and who is signed in.
// The app rewrites config.json next to the sessions all the time, so the folder
// with the latest one is in use.
func currentRoot(roots []string) (root, account, org string) {
	var latest time.Time
	for _, r := range roots {
		config := filepath.Join(filepath.Dir(r), "config.json")
		info, err := os.Stat(config)
		if err != nil {
			if info, err = os.Stat(r); err != nil {
				continue
			}
		}
		if root != "" && !info.ModTime().After(latest) {
			continue
		}
		root, latest = r, info.ModTime()
		var c struct {
			Account string `json:"lastKnownAccountUuid"`
			Org     string `json:"lastActiveOrgUuid"`
		}
		if data, err := os.ReadFile(config); err == nil {
			_ = json.Unmarshal(data, &c) // without it no account is marked
		}
		account, org = c.Account, c.Org
	}
	return
}

func readCards(dir string) ([]Card, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	cards := []Card{}
	for _, e := range entries {
		if !e.Type().IsRegular() || !cardName.MatchString(e.Name()) {
			continue
		}
		info, err := e.Info()
		if err != nil {
			return nil, err
		}
		data, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			return nil, err
		}
		cards = append(cards, parseCard(e.Name(), data, info.ModTime()))
	}
	sort.SliceStable(cards, func(i, j int) bool { return cards[i].LastActivity.After(cards[j].LastActivity) })
	return cards, nil
}

// parseCard reads the few fields the tool relies on. The format is not
// documented, so a card where they look different is marked as invalid and is
// never copied.
func parseCard(name string, data []byte, modified time.Time) Card {
	c := Card{Name: name, LastActivity: modified}
	var raw struct {
		SessionID       string          `json:"sessionId"`
		CliSessionID    string          `json:"cliSessionId"`
		Title           string          `json:"title"`
		Cwd             string          `json:"cwd"`
		LastActivityAt  float64         `json:"lastActivityAt"`
		IsArchived      bool            `json:"isArchived"`
		ScheduledTaskID json.RawMessage `json:"scheduledTaskId"`
	}
	if json.Unmarshal(data, &raw) != nil || raw.SessionID+".json" != name {
		return c
	}
	c.valid = true
	c.Title, c.Cwd, c.Archived = raw.Title, raw.Cwd, raw.IsArchived
	c.Scheduled = len(raw.ScheduledTaskID) > 0 && string(raw.ScheduledTaskID) != "null"
	if uuidName.MatchString(raw.CliSessionID) {
		c.transcriptID = strings.ToLower(raw.CliSessionID)
	}
	if raw.LastActivityAt > 0 {
		c.LastActivity = time.UnixMilli(int64(raw.LastActivityAt))
	}
	return c
}

// transcripts maps a conversation id to its files under the transcript root.
func transcripts(root string) (map[string][]string, error) {
	found := map[string][]string{}
	projects, err := os.ReadDir(root)
	if os.IsNotExist(err) {
		return found, nil
	}
	if err != nil {
		return nil, err
	}
	for _, pr := range projects {
		if !pr.IsDir() {
			continue
		}
		files, err := os.ReadDir(filepath.Join(root, pr.Name()))
		if err != nil {
			return nil, err
		}
		for _, f := range files {
			if id, ok := strings.CutSuffix(f.Name(), ".jsonl"); ok && f.Type().IsRegular() {
				id = strings.ToLower(id)
				found[id] = append(found[id], filepath.Join(root, pr.Name(), f.Name()))
			}
		}
	}
	return found, nil
}
