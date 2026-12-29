package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"

	"github.com/claude-code/observability/internal/coach"
	"github.com/claude-code/observability/internal/config"
	"github.com/claude-code/observability/internal/repository"
)

func learn(cfg *config.Config, args []string) error {
	dir, err := os.Getwd()
	if err != nil {
		return err
	}
	var v coach.View
	res, err := client.Get(localURL(cfg.Port) + "/api/v1/coach")
	if err == nil {
		defer res.Body.Close()
		if err := json.NewDecoder(res.Body).Decode(&v); err != nil {
			return err
		}
	} else {
		rows, err := repository.LoadArray[coach.Report](reportPath(), cfg.MaxSessions)
		if err != nil {
			return err
		}
		v = coach.BuildView(policy(), rows)
	}
	project := coach.Project(dir)
	if len(args) == 0 || args[0] == "list" {
		for _, r := range v.Reports {
			if r.Project == project {
				fmt.Println(r.Summary())
				break
			}
		}
		for _, t := range v.Trends[project] {
			fmt.Printf("%s · %s · without %d/%d · with %d/%d\n", t.ID, t.Advice, t.BeforeHits, t.Before, t.AfterHits, t.After)
		}
		if len(v.Trends[project]) == 0 {
			fmt.Println("No recurring issues in this project yet.")
		}
		return nil
	}
	if len(args) != 3 || (args[0] != "preview" && args[0] != "apply") {
		return errors.New("learn [list | preview ID MODE | apply ID MODE]")
	}
	for _, t := range v.Trends[project] {
		if t.ID == args[1] {
			if args[0] == "apply" {
				f, err := os.Stdin.Stat()
				if err != nil || f.Mode()&os.ModeCharDevice == 0 {
					return errors.New("approval requires an interactive terminal")
				}
			}
			return coach.Review(dir, t, args[2], args[0] == "apply", os.Stdin, os.Stdout)
		}
	}
	return errors.New("no matching proposal in the current project")
}
