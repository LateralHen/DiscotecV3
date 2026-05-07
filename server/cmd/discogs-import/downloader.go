package main

import (
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

const s3Base = "https://discogs-data-dumps.s3-us-west-2.amazonaws.com/data"

var entityOrder = []string{"labels", "artists", "masters", "releases"}

type DumpFiles struct {
	Date  string
	Year  string
	Names map[string]string
}

func dumpFilesFor(t time.Time) DumpFiles {
	date := fmt.Sprintf("%d%02d01", t.Year(), int(t.Month()))
	year := fmt.Sprintf("%d", t.Year())
	names := make(map[string]string, 4)
	for _, e := range entityOrder {
		names[e] = fmt.Sprintf("discogs_%s_%s.xml.gz", date, e)
	}
	return DumpFiles{Date: date, Year: year, Names: names}
}

func (d DumpFiles) URL(entity string) string {
	return fmt.Sprintf("%s/%s/%s", s3Base, d.Year, d.Names[entity])
}

func (d DumpFiles) LocalPath(dir, entity string) string {
	return filepath.Join(dir, d.Names[entity])
}

func checkAvailable(d DumpFiles) bool {
	url := d.URL("labels")
	resp, err := http.Head(url)
	if err != nil {
		log.Printf("[downloader] HEAD %s: %v", url, err)
		return false
	}
	resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

func downloadFile(url, dest string) error {
	if _, err := os.Stat(dest); err == nil {
		log.Printf("[downloader] già presente: %s", filepath.Base(dest))
		return nil
	}
	log.Printf("[downloader] scarico: %s", filepath.Base(dest))
	resp, err := http.Get(url)
	if err != nil {
		return fmt.Errorf("GET %s: %w", url, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("GET %s: status %d", url, resp.StatusCode)
	}
	tmp := dest + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return fmt.Errorf("crea %s: %w", tmp, err)
	}
	defer os.Remove(tmp)
	if _, err := io.Copy(f, resp.Body); err != nil {
		f.Close()
		return fmt.Errorf("scrivi %s: %w", dest, err)
	}
	f.Close()
	return os.Rename(tmp, dest)
}

func downloadDump(d DumpFiles, dataDir string) error {
	if err := os.MkdirAll(dataDir, 0755); err != nil {
		return err
	}
	for _, e := range entityOrder {
		if err := downloadFile(d.URL(e), d.LocalPath(dataDir, e)); err != nil {
			return fmt.Errorf("download %s: %w", e, err)
		}
	}
	return nil
}
