package main

import (
	"flag"
	"fmt"
	"log"
	"os"

	"github.com/herryg91/jiradump/internal/config"
	"github.com/herryg91/jiradump/internal/dumper"
	"github.com/joho/godotenv"
)

func main() {
	_ = godotenv.Load()

	project := flag.String("project", "", "Jira project key (e.g., LEN)")
	board := flag.Int("board", 0, "Jira board ID (e.g., 290)")
	output := flag.String("output", "./output", "Output directory")
	notDone := flag.Bool("not-done", false, "Only dump issues that are not in Done status")
	flag.Parse()

	if *project == "" || *board == 0 {
		fmt.Fprintln(os.Stderr, "Usage: jiradump --project=LEN --board=290 [--output=./output] [--not-done]")
		os.Exit(1)
	}

	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config: %v", err)
	}

	d, err := dumper.New(cfg)
	if err != nil {
		log.Fatalf("init: %v", err)
	}

	log.Printf("Fetching board %d (project %s) -> %s/", *board, *project, *output)
	if err := d.Dump(*project, *board, *output, *notDone, cfg.ExcludeStatuses); err != nil {
		log.Fatalf("dump: %v", err)
	}
	log.Println("Done.")
}
