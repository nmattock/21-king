package main

import (
	"flag"
	"fmt"
	"log"
	"os"

	"21-king/internal/rules"
	"21-king/internal/strategy"
)

func main() {
	name := flag.String("name", "4d-s17-das", "ruleset / job name")
	root := flag.String("root", strategy.DefaultJobsRoot(), "jobs root directory")
	flag.Parse()

	r, err := rulesFor(*name)
	if err != nil {
		log.Fatal(err)
	}

	job, err := strategy.OpenOrCreate(*root, r)
	if err != nil {
		log.Fatal(err)
	}

	fmt.Printf("job %s · status=%s phase=%s progress=%d/%d\n",
		job.Meta.RulesName, job.Meta.Status, job.Meta.Phase, job.Meta.Done, job.Meta.Total)

	if err := job.Run(func(format string, args ...any) {
		fmt.Printf(format+"\n", args...)
	}); err != nil {
		log.Fatal(err)
	}
}

func rulesFor(name string) (rules.TableRules, error) {
	switch name {
	case "4d-s17-das":
		return rules.FourDeckS17DAS(), nil
	case "default":
		return rules.Default(), nil
	default:
		return rules.TableRules{}, fmt.Errorf("unknown ruleset %q (add it in cmd/genstrategy or pass via API)", name)
	}
}

func init() {
	log.SetOutput(os.Stdout)
}
