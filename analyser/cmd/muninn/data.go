package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/0xmex/ravens/analyser/internal/community"
)

const dataUsage = `usage: muninn data check <initcost.json | issue body>
       muninn data add -data <folder> -by <login> [-issue N] [-reply <file>] <initcost.json | issue body>
       muninn data index -data <folder>

Community data (github.com/0xmex/ravens-data): check a measurement of muninn initcost -alone -limits, or file it
into the data folder. The input is initcost.json or an issue body that carries it. With -reply, the text for the
issue (what was filed, or what is wrong) is written to that file; add exits with status 3 when the measurement
cannot be filed.
`

// errRejected: the measurement was checked and cannot be filed (exit status 3, the reply says why).
var errRejected = errors.New("the measurement cannot be filed")

func runData(args []string, w io.Writer) error {
	if len(args) == 0 {
		io.WriteString(w, dataUsage)
		return errors.New("give check, add or index")
	}
	fs := flag.NewFlagSet("data "+args[0], flag.ContinueOnError)
	fs.SetOutput(w)
	dir := fs.String("data", "", "the data folder of ravens-data (data/)")
	by := fs.String("by", "", "the submitter's GitHub login")
	issue := fs.Int("issue", 0, "the issue the measurement came with")
	reply := fs.String("reply", "", "write the reply for the issue (Markdown) to this file")
	fs.Usage = func() { io.WriteString(w, dataUsage); fs.PrintDefaults() }
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	writeReply := func(text string) error {
		if *reply == "" {
			_, err := io.WriteString(w, text)
			return err
		}
		return os.WriteFile(*reply, []byte(text), 0o644)
	}
	switch args[0] {
	case "index":
		if *dir == "" {
			return errors.New("give -data")
		}
		return community.Index(*dir)
	case "check", "add":
	default:
		fs.Usage()
		return fmt.Errorf("unknown data command %q", args[0])
	}
	if fs.NArg() != 1 {
		fs.Usage()
		return errors.New("give one file")
	}
	b, err := os.ReadFile(fs.Arg(0))
	if err != nil {
		return err
	}
	r, err := community.Extract(string(b))
	if err != nil {
		if werr := writeReply(community.Problems([]string{err.Error()})); werr != nil {
			return werr
		}
		return errRejected
	}
	if bad := community.Check(r); len(bad) > 0 {
		if err := writeReply(community.Problems(bad)); err != nil {
			return err
		}
		return errRejected
	}
	if args[0] == "check" {
		fmt.Fprintf(w, "ok: %d mods, game %s\n", len(r.Mods), r.Game)
		return nil
	}
	if *dir == "" || *by == "" {
		return errors.New("add needs -data and -by")
	}
	res, err := community.Add(*dir, r, *issue, *by, time.Now().UTC().Format("2006-01-02"))
	if err != nil {
		return err
	}
	return writeReply(community.Comment(res))
}
