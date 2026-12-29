package coach

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Templates are closed over a fixed vocabulary. Neither telemetry nor model
// output can supply a path, a command, or the body of a rule.
type Proposal struct {
	File, Text string
	Append     bool
}

func marker(id string) string { return "<!-- claude-observe:" + id + " -->" }
func Plan(dir, id, mode string) (Proposal, error) {
	l := lesson(id)
	if l.ID == "" {
		return Proposal{}, errors.New("unknown lesson")
	}
	switch mode {
	case "rule":
		return Proposal{"CLAUDE.md", "\n" + marker(id) + "\n- " + l.Advice + "\n", true}, nil
	case "skill":
		name := "observe-" + id
		body := fmt.Sprintf("---\nname: %s\ndescription: Prevent %s while working in this repository.\n---\n\n%s\n\n1. %s\n2. State the evidence and any remaining uncertainty.\n", name, strings.ToLower(l.Title), marker(id), l.Advice)
		return Proposal{".claude/skills/" + name + "/SKILL.md", body, false}, nil
	case "hook":
		if id == "verify" {
			return Proposal{".claude/observe-verify", "require-test-once\n", false}, nil
		}
	case "script":
		if id != "verify" {
			break
		}
		for _, test := range []struct{ file, cmd string }{{"go.mod", "go test ./..."}, {"Cargo.toml", "cargo test"}, {"package.json", "npm test"}, {"pyproject.toml", "python -m pytest"}} {
			if f, err := os.Stat(filepath.Join(dir, test.file)); err == nil && f.Mode().IsRegular() {
				return Proposal{".claude/observe-test.sh", "#!/bin/sh\n# claude-observe:verify\nset -eu\ncd \"$(dirname \"$0\")/..\"\nexec " + test.cmd + "\n", false}, nil
			}
		}
		return Proposal{}, errors.New("no supported test project detected")
	}
	return Proposal{}, errors.New("choose rule or skill, or hook/script for verify")
}

func readSmall(path string) (string, error) {
	f, err := os.Lstat(path)
	if err != nil {
		return "", err
	}
	if !f.Mode().IsRegular() || f.Size() > 1<<20 {
		return "", errors.New("requires a regular file under 1 MiB")
	}
	b, err := os.ReadFile(path)
	return string(b), err
}

// Only read local markers on SessionStart. Removing a generated file or
// deleting a marked rule disables it on the next new session.
func Installed(dir string) map[string]string {
	active := map[string]string{}
	rules, _ := readSmall(filepath.Join(dir, "CLAUDE.md"))
	for _, l := range Lessons {
		p, _ := Plan(dir, l.ID, "rule")
		if strings.Contains(rules, strings.TrimSpace(p.Text)) {
			active[l.ID] = "rule"
		}
		for _, mode := range []string{"skill", "script", "hook"} {
			p, err := Plan(dir, l.ID, mode)
			if err != nil {
				continue
			}
			if body, err := readSmall(filepath.Join(dir, p.File)); err == nil && body == p.Text {
				active[l.ID] = mode
			}
		}
	}
	return active
}

// Review is only called by the local CLI. The HTTP API has no project writer.
func Review(dir string, t Trend, mode string, apply bool, in io.Reader, out io.Writer) error {
	if t.BeforeHits < 2 {
		return errors.New("need two completed sessions with this issue in this project")
	}
	p, err := Plan(dir, t.ID, mode)
	if err != nil {
		return err
	}
	target := filepath.Join(dir, p.File)
	fmt.Fprintf(out, "%s in %d of %d sessions\n%s\n%s", t.Title, t.BeforeHits, t.Before, target, p.Text)
	if mode == "hook" {
		fmt.Fprintln(out, "The installed Stop hook will request a test once when an edit lacks passing test evidence.")
	}
	if !apply {
		return nil
	}
	if Installed(dir)[t.ID] != "" {
		return errors.New("already installed")
	}
	fmt.Fprintf(out, "Type approve %s to write this change: ", t.ID)
	line, err := bufio.NewReader(in).ReadString('\n')
	if err != nil || strings.TrimSpace(line) != "approve "+t.ID {
		return errors.New("cancelled, nothing written")
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	parent := "."
	for _, part := range strings.Split(filepath.ToSlash(filepath.Dir(p.File)), "/") {
		if part == "." {
			continue
		}
		parent = filepath.Join(parent, part)
		if err := root.Mkdir(parent, 0755); err != nil && !os.IsExist(err) {
			return err
		}
		info, err := root.Lstat(parent)
		if err != nil || !info.IsDir() {
			return errors.New("expected a real directory")
		}
	}
	flags := os.O_CREATE | os.O_EXCL | os.O_WRONLY
	if p.Append {
		if existing, err := readSmall(target); err == nil {
			if strings.Contains(existing, marker(t.ID)) {
				return errors.New("existing rule needs manual review")
			}
			flags = os.O_APPEND | os.O_WRONLY
		} else if !os.IsNotExist(err) {
			return err
		}
	}
	f, err := root.OpenFile(p.File, flags, 0644)
	if err != nil {
		return err
	}
	if _, err = f.WriteString(p.Text); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
