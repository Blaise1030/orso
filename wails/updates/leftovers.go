package updates

import (
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"time"
)

const leftoverAge = 24 * time.Hour

// What Wails' updater makes beside the app: a numbered folder, holding the download (first unnamed), a
// numbered folder it unpacks into, and then the app.
var (
	isCopyFolder   = regexp.MustCompile(`^wails-update-\d+$`).MatchString
	isUnpackFolder = regexp.MustCompile(`^\.payload-\d+$`).MatchString
	isDownload     = regexp.MustCompile(`^(\.artifact|orso-(aarch64|x86_64)-apple-darwin\.app\.zip)$`).MatchString
)

// deleteLeftovers deletes the copies a crash left beside app, a day later. Beside it is often
// /Applications, so whatever isn't certainly such a copy stays. app itself is never one: its name ends in .app.
func deleteLeftovers(app string) {
	beside := filepath.Dir(app)
	entries, err := os.ReadDir(beside)
	if err != nil {
		log.Printf("update: %v", err)
		return
	}
	for _, e := range entries {
		dir := filepath.Join(beside, e.Name())
		if !isCopyFolder(e.Name()) || !e.IsDir() || !isOld(e) || !holdsOnlyACopy(dir) {
			continue
		}
		log.Printf("update: deleting %s, left by an update that didn't finish", dir)
		if err := os.RemoveAll(dir); err != nil {
			log.Printf("update: %v", err)
		}
	}
}

// isOld goes by e's last change.
func isOld(e fs.DirEntry) bool {
	info, err := e.Info()
	return err == nil && time.Since(info.ModTime()) > leftoverAge
}

func holdsOnlyACopy(dir string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, e := range entries {
		switch {
		case e.Name() == "orso.app" && e.IsDir():
		case isDownload(e.Name()) && e.Type().IsRegular() && isOld(e): // a recent one is still being written
		case isUnpackFolder(e.Name()) && e.IsDir() && holdsOnlyTheApp(filepath.Join(dir, e.Name())):
		default:
			return false
		}
	}
	return true
}

func holdsOnlyTheApp(dir string) bool {
	entries, err := os.ReadDir(dir)
	return err == nil && (len(entries) == 0 || len(entries) == 1 && entries[0].Name() == "orso.app" && entries[0].IsDir())
}
