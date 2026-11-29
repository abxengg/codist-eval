// review measures what Codist's review finds on real bugs, with and without an option, on the same bugs.
//
// For each bug it checks out the fixed commit, commits the bug back in (the fix reversed, main code only), and
// reviews that commit once per variant. Then it commits the fix again on top and reviews that too: the fix is code
// that is right, so every alarm on it is a false alarm (-fixed, on by default). The commit message only names the changed files, so it gives nothing away. A finding within 3 lines of a line the bug commit adds counts as located:
// an upper bound, since a finding near the bug may not name it, so read the located findings before quoting them.
//
//	go run ./review -model qwen2.5-coder:7b -out results.json ../behaviour/bugs.txt
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	cloud "github.com/abxengg/codist-cloud"
	git "github.com/abxengg/codist-git"
	model "github.com/abxengg/codist-model"
	review "github.com/abxengg/codist-review"
	"github.com/abxengg/codist-review/store"
)

const locate = 3

var withTrail *bool

type finding struct {
	Path, Title, Source string
	Line                int
	Located             bool
	Note                bool            `json:",omitempty"` // shown as a note, not an alarm: Codist doubted it
	Doubt               string          `json:",omitempty"` // why it is a note
	Steps               json.RawMessage `json:",omitempty"` // how Codist decided, from the review trail
}

type variant struct {
	Findings []finding
	Located  int
	Took     float64
	Error    string `json:",omitempty"`
}

type result struct {
	Bug      string
	Without  variant
	With     variant
	Fixed    *variant `json:",omitempty"` // the fix committed again: alarms here are false alarms
	Targets  map[string][]int
	Problems string `json:",omitempty"`
}

// failed says whether a reading of the bug, or of its fix, did not finish.
func failed(r result) bool {
	return r.Without.Error != "" || r.With.Error != "" || (r.Fixed != nil && r.Fixed.Error != "")
}

func main() {
	name := flag.String("model", "qwen2.5-coder:7b", "model on the server")
	url := flag.String("url", "http://localhost:11434", "model server")
	service := flag.String("cloud", "", "review with this cloud service's model (codist-cloud) instead of the model server: gemini, anthropic, openai...; -model names the model, the key comes from the service's variable")
	out := flag.String("out", "review-results.json", "where to write results")
	cache := flag.String("cache", filepath.Join(os.Getenv("HOME"), ".cache/codist-bench/repos"), "benchmark clones")
	once := flag.Bool("once", false, "review each bug once, without the second-reading variant")
	withTrail = flag.Bool("trail", false, "record how Codist decided each finding")
	reviewFix := flag.Bool("fixed", true, "also review the fix committed again, to count false alarms")
	flag.Parse()
	list, err := os.ReadFile(flag.Arg(0))
	if err != nil {
		fail(err)
	}
	client := model.New(*url, *name, 8192)
	// limited says whether a cloud model is out of its limit (the service's day, or the daily spending limit), and why: the
	// run then stops, and run again it carries on.
	var limited func() (bool, string)
	if *service != "" {
		s, ok := cloud.Find(*service)
		if !ok {
			fail(fmt.Errorf("no cloud service %q: %s", *service, cloud.Names()))
		}
		m, err := cloud.New(s, *name)
		if err != nil {
			fail(err)
		}
		// What the run costs is kept next to its results; CODIST_CLOUD_PRICE prices a service Codist has no prices for.
		spend, err := cloud.NewSpend(strings.TrimSuffix(*out, ".json") + "-spend")
		if err == nil {
			err = m.Limit(spend)
		}
		if err != nil {
			fail(err)
		}
		client.Name, client.Remote = m.Name, m
		limited = func() (bool, string) {
			ok, note := m.Status(context.Background())
			return !ok && (strings.Contains(note, cloud.ErrPaused.Error()) || strings.Contains(note, cloud.ErrDailyLimit.Error())), note
		}
	}
	if ok, note := client.Status(context.Background()); !ok {
		fail(fmt.Errorf("%s", note))
	}
	var results []result
	done := map[string]bool{} // a run that was stopped carries on: bugs already in the results file are not done again
	if b, err := os.ReadFile(*out); err == nil && json.Unmarshal(b, &results) == nil {
		results = slices.DeleteFunc(results, func(r result) bool { return r.Problems != "" }) // a bug that could not be set up is tried again
		for _, r := range results {
			done[r.Bug] = true
		}
	}
	for _, line := range strings.Split(strings.TrimSpace(string(list)), "\n") {
		f := strings.Fields(line)
		if len(f) < 3 || done[f[0]] {
			continue
		}
		res := runBug(f[0], filepath.Join(*cache, f[1]), f[2], client, *once, *reviewFix)
		if limited != nil {
			if stop, why := limited(); stop {
				if failed(res) { // the limit came while this bug was read: it is read again on the next run
					fmt.Printf("%-45s not finished\n", res.Bug)
				} else {
					results = append(results, res)
					b, _ := json.MarshalIndent(results, "", " ")
					_ = os.WriteFile(*out, b, 0o644)
				}
				fmt.Printf("\nstopped: %s\nThe same command then carries on from the %d bugs done.\n", why, len(results))
				break
			}
		}
		results = append(results, res)
		fixedAlarms := "-"
		if res.Fixed != nil {
			fixedAlarms = fmt.Sprint(alarms(*res.Fixed))
		}
		fmt.Printf("%-45s without %d/%d  with %d/%d  alarms on the fix %s  %s\n", res.Bug, res.Without.Located, len(res.Without.Findings),
			res.With.Located, len(res.With.Findings), fixedAlarms, res.Problems)
		b, _ := json.MarshalIndent(results, "", " ")
		_ = os.WriteFile(*out, b, 0o644)
	}
	without, with := 0, 0
	for _, r := range results {
		if r.Without.Located > 0 {
			without++
		}
		if r.With.Located > 0 {
			with++
		}
	}
	fmt.Printf("\nbugs located: one reading %d of %d, with a second reading %d of %d\n", without, len(results), with, len(results))
	alarm, usable := 0, 0
	for _, r := range results {
		if r.Problems == "" {
			usable++
		}
		for _, f := range r.Without.Findings {
			if f.Located && !f.Note {
				alarm++
				break
			}
		}
	}
	fmt.Printf("one reading: located by an alarm (not a note) %d of %d usable bugs\n", alarm, usable)
	reviewed, alarmed, total := 0, 0, 0
	for _, r := range results {
		if r.Fixed == nil || r.Fixed.Error != "" {
			continue
		}
		reviewed++
		if n := alarms(*r.Fixed); n > 0 {
			alarmed++
			total += n
		}
	}
	if reviewed > 0 {
		fmt.Printf("fixed versions: %d of %d with at least one alarm (%d alarms in all); notes are not counted\n", alarmed, reviewed, total)
	}
}

// alarms counts the findings shown as alarms, not notes.
func alarms(v variant) int {
	n := 0
	for _, f := range v.Findings {
		if !f.Note {
			n++
		}
	}
	return n
}

func runBug(bug, cached, fixed string, client *model.Client, once, reviewFix bool) result {
	res := result{Bug: bug}
	work, _ := os.MkdirTemp("", "codist-review-"+bug)
	defer os.RemoveAll(work)
	tree := filepath.Join(work, "tree")
	gitIn := func(dir string, args ...string) (string, error) {
		cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=Eval", "-c", "user.email=eval@codist", "-c", "commit.gpgsign=false"}, args...)...)
		b, err := cmd.CombinedOutput()
		return strings.TrimSpace(string(b)), err
	}
	if msg, err := gitIn(cached, "worktree", "add", "-q", "--detach", tree, fixed); err != nil {
		res.Problems = "checkout: " + msg
		return res
	}
	defer gitIn(cached, "worktree", "remove", "--force", tree)
	// The patch is written as git gives it: trimming it cuts a last line that is only spaces, and git then calls it corrupt.
	raw, err := exec.Command("git", "-C", tree, "diff", fixed, fixed+"~1", "--", "*.java", ":!*src/test*", ":!*/test/*", ":!test/*").Output()
	if err != nil {
		msg := err.Error()
		if ee, ok := err.(*exec.ExitError); ok {
			msg = strings.TrimSpace(string(ee.Stderr))
		}
		res.Problems = "diff: " + msg
		return res
	}
	if len(raw) == 0 {
		res.Problems = "no main code in the fix"
		return res
	}
	pfile := filepath.Join(work, "bug.patch")
	_ = os.WriteFile(pfile, raw, 0o644)
	if msg, err := gitIn(tree, "apply", "--whitespace=nowarn", pfile); err != nil {
		res.Problems = "apply: " + msg
		return res
	}
	_, _ = gitIn(tree, "add", "-A")
	if msg, err := gitIn(tree, "commit", "-q", "-m", neutralMessage(gitIn, tree)); err != nil {
		res.Problems = "commit: " + msg
		return res
	}
	repo, err := git.Open(tree)
	if err != nil {
		res.Problems = err.Error()
		return res
	}
	sha := repo.Head()
	changes, _ := repo.Changes(sha)
	res.Targets = map[string][]int{}
	for _, ch := range changes {
		res.Targets[ch.Path] = ch.Added
	}
	reviewOne := func(db, sha string, targets map[string][]int, twice bool) (variant, error) {
		st, err := store.Open(filepath.Join(work, db), "r")
		if err != nil {
			return variant{}, err
		}
		defer st.Close()
		r := &review.Reviewer{Repo: repo, Store: st, Model: client, MaxFiles: 8}
		start := time.Now()
		v := variant{}
		if err := r.Review(context.Background(), sha, review.Options{Twice: twice}); err != nil {
			v.Error = err.Error()
		}
		if rv, ok := st.GetReview(sha); ok && rv.Note != "" && v.Error == "" {
			v.Error = rv.Note
		}
		v.Took = time.Since(start).Seconds()
		for _, f := range st.Findings(sha) {
			fd := finding{Path: f.Path, Title: f.Title, Source: f.Source, Line: f.Line, Note: f.Doubt != "", Doubt: f.Doubt}
			if *withTrail {
				var tr struct {
					Steps map[string]json.RawMessage `json:"steps"`
				}
				if json.Unmarshal(st.Trail(sha), &tr) == nil {
					fd.Steps = tr.Steps[f.Key]
				}
			}
			for _, t := range targets[f.Path] {
				if abs(f.Line-t) <= locate {
					fd.Located = true
				}
			}
			if fd.Located {
				v.Located++
			}
			v.Findings = append(v.Findings, fd)
		}
		return v, nil
	}
	for i, twice := range []bool{false, true} {
		if twice && once {
			break
		}
		v, err := reviewOne(fmt.Sprint("db", i), sha, res.Targets, twice)
		if err != nil {
			res.Problems = err.Error()
			return res
		}
		if twice {
			res.With = v
		} else {
			res.Without = v
		}
	}
	if !reviewFix {
		return res
	}
	// The fix, committed again on top of the bug, with a message that names only the files. It is right, so any
	// alarm on it is a false alarm.
	if msg, err := gitIn(tree, "revert", "--no-edit", sha); err != nil {
		res.Fixed = &variant{Error: "revert: " + msg}
		return res
	}
	names, _ := gitIn(tree, "diff", "--name-only", "HEAD~1", "HEAD")
	var files []string
	for _, p := range strings.Fields(names) {
		files = append(files, filepath.Base(p))
	}
	_, _ = gitIn(tree, "commit", "-q", "--amend", "-m", "Update "+strings.Join(files, ", "))
	fsha := repo.Head()
	fchanges, _ := repo.Changes(fsha)
	ftargets := map[string][]int{}
	for _, ch := range fchanges {
		ftargets[ch.Path] = ch.Added
	}
	v, err := reviewOne("db-fixed", fsha, ftargets, false)
	if err != nil {
		v.Error = err.Error()
	}
	res.Fixed = &v
	return res
}

// neutralMessage names the changed files and nothing else. Codist reads commit messages, so a message that
// says the commit brings a bug back tells the model the answer; real commits never do.
func neutralMessage(gitIn func(string, ...string) (string, error), tree string) string {
	out, _ := gitIn(tree, "diff", "--cached", "--name-only")
	var names []string
	for _, p := range strings.Fields(out) {
		names = append(names, filepath.Base(p))
	}
	if len(names) == 0 {
		return "Update code"
	}
	return "Update " + strings.Join(names, ", ")
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "review:", err)
	os.Exit(1)
}
