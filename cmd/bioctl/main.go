// Command bioctl is the BioStream CLI: it generates deterministic test data
// (reference + reads), submits samples to the ingestion API, polls status and
// downloads results. It talks to object storage directly for data operations.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"time"

	"github.com/biostream/biostream/pkg/bio"
	"github.com/biostream/biostream/pkg/config"
	"github.com/biostream/biostream/pkg/objstore"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "ref":
		err = cmdRef(os.Args[2:])
	case "reads":
		err = cmdReads(os.Args[2:])
	case "submit":
		err = cmdSubmit(os.Args[2:])
	case "status":
		err = cmdStatus(os.Args[2:])
	case "get":
		err = cmdGet(os.Args[2:])
	default:
		usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprint(os.Stderr, `bioctl - BioStream CLI

Usage:
  bioctl ref     [--name reference --length 50000 --seed 1]      generate + upload a reference (needs S3_* env)
  bioctl reads   [--ref-name reference --n 5000 --len 120 --mut 0.01 --seed 2 --out reads.fastq]
  bioctl submit  --url http://localhost:8080 [--name run1 --ref reference] reads.fastq
  bioctl status  --url http://localhost:8080 --id <id> [--wait --timeout 120s]
  bioctl get     --id <id> [--out result.tsv]                    download merged result (needs S3_* env)
`)
}

func newObjStore() (*objstore.Client, error) {
	cfg, err := config.S3FromEnv()
	if err != nil {
		return nil, fmt.Errorf("%w (export S3_ENDPOINT, S3_BUCKET, S3_ACCESS_KEY, S3_SECRET_KEY)", err)
	}
	return objstore.New(cfg)
}

func cmdRef(args []string) error {
	fs := flag.NewFlagSet("ref", flag.ExitOnError)
	name := fs.String("name", "reference", "reference name")
	length := fs.Int("length", 50000, "reference length in bp")
	seed := fs.Int64("seed", 1, "PRNG seed")
	_ = fs.Parse(args)

	ctx := context.Background()
	obj, err := newObjStore()
	if err != nil {
		return err
	}
	if err := obj.EnsureBucket(ctx); err != nil {
		return err
	}
	ref := bio.GenerateReference(*name, *length, *seed)
	var buf bytes.Buffer
	if err := bio.WriteFASTA(&buf, ref); err != nil {
		return err
	}
	if err := obj.PutBytes(ctx, objstore.RefKey(*name), buf.Bytes(), "text/plain"); err != nil {
		return err
	}
	fmt.Printf("uploaded reference %q (%d bp) -> %s\n", *name, *length, objstore.RefKey(*name))
	return nil
}

func cmdReads(args []string) error {
	fs := flag.NewFlagSet("reads", flag.ExitOnError)
	refName := fs.String("ref-name", "reference", "reference to sample from (loaded from S3)")
	n := fs.Int("n", 5000, "number of reads")
	rlen := fs.Int("len", 120, "read length")
	mut := fs.Float64("mut", 0.01, "per-base mutation rate")
	seed := fs.Int64("seed", 2, "PRNG seed")
	out := fs.String("out", "reads.fastq", "output FASTQ path")
	_ = fs.Parse(args)

	ctx := context.Background()
	obj, err := newObjStore()
	if err != nil {
		return err
	}
	data, err := obj.GetBytes(ctx, objstore.RefKey(*refName))
	if err != nil {
		return fmt.Errorf("load reference %q: %w (run 'bioctl ref' first)", *refName, err)
	}
	ref, err := bio.ReadFASTA(bytes.NewReader(data))
	if err != nil {
		return err
	}
	recs := bio.SampleReads(ref, *n, *rlen, *mut, *seed)
	f, err := os.Create(*out)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := bio.WriteFASTQ(f, recs); err != nil {
		return err
	}
	fmt.Printf("wrote %d reads (len %d, mut %.3f) -> %s\n", *n, *rlen, *mut, *out)
	return nil
}

func cmdSubmit(args []string) error {
	fs := flag.NewFlagSet("submit", flag.ExitOnError)
	base := fs.String("url", "http://localhost:8080", "ingestion base URL")
	name := fs.String("name", "", "sample name")
	ref := fs.String("ref", "reference", "reference name")
	_ = fs.Parse(args)
	if fs.NArg() < 1 {
		return fmt.Errorf("usage: bioctl submit [flags] <reads.fastq>")
	}
	path := fs.Arg(0)

	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}

	endpoint := fmt.Sprintf("%s/v1/samples?name=%s&ref=%s", *base, url.QueryEscape(*name), url.QueryEscape(*ref))
	req, err := http.NewRequest(http.MethodPost, endpoint, f)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "text/plain")
	req.ContentLength = info.Size()

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return fmt.Errorf("submit failed: %s: %s", resp.Status, body)
	}
	var sample struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(body, &sample)
	fmt.Printf("submitted sample %s\n", sample.ID)
	return nil
}

type statusResponse struct {
	ID          string  `json:"id"`
	Status      string  `json:"status"`
	Progress    float64 `json:"progress"`
	ReadCount   int64   `json:"read_count"`
	MappedReads int64   `json:"mapped_reads"`
}

func cmdStatus(args []string) error {
	fs := flag.NewFlagSet("status", flag.ExitOnError)
	base := fs.String("url", "http://localhost:8080", "ingestion base URL")
	id := fs.String("id", "", "sample id")
	wait := fs.Bool("wait", false, "poll until completed or failed")
	timeout := fs.Duration("timeout", 120*time.Second, "max wait")
	_ = fs.Parse(args)
	if *id == "" {
		return fmt.Errorf("--id is required")
	}

	deadline := time.Now().Add(*timeout)
	for {
		st, err := fetchStatus(*base, *id)
		if err != nil {
			return err
		}
		fmt.Printf("status=%s progress=%.0f%% reads=%d mapped=%d\n",
			st.Status, st.Progress*100, st.ReadCount, st.MappedReads)
		if !*wait || st.Status == "completed" || st.Status == "failed" {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("timed out waiting for sample %s", *id)
		}
		time.Sleep(2 * time.Second)
	}
}

func fetchStatus(base, id string) (statusResponse, error) {
	var st statusResponse
	resp, err := http.Get(fmt.Sprintf("%s/v1/samples/%s", base, id))
	if err != nil {
		return st, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return st, fmt.Errorf("status failed: %s: %s", resp.Status, body)
	}
	return st, json.Unmarshal(body, &st)
}

func cmdGet(args []string) error {
	fs := flag.NewFlagSet("get", flag.ExitOnError)
	id := fs.String("id", "", "sample id")
	out := fs.String("out", "result.tsv", "output path")
	_ = fs.Parse(args)
	if *id == "" {
		return fmt.Errorf("--id is required")
	}
	ctx := context.Background()
	obj, err := newObjStore()
	if err != nil {
		return err
	}
	data, err := obj.GetBytes(ctx, objstore.ResultKey(*id))
	if err != nil {
		return fmt.Errorf("download result: %w (is the sample completed?)", err)
	}
	if err := os.WriteFile(*out, data, 0o644); err != nil {
		return err
	}
	fmt.Printf("wrote %d bytes -> %s\n", len(data), *out)
	return nil
}
