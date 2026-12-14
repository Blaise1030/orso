package plugins

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/Blaise1030/orso/wails/platform"
)

const (
	// MaxUnpackedBytes caps what a skill may unpack to (counted as read, not as declared).
	MaxUnpackedBytes int64 = 5 * 1024 * 1024
	maxEntries             = 2000
	// MaxDownloadBytes caps the compressed tarball.
	MaxDownloadBytes int64 = 10 * 1024 * 1024
	// maxStreamBytes bounds every decompressed byte the tar reader consumes: the content cap,
	// 1 KiB per entry for headers and padding, and 1 MiB for long-name/pax records.
	maxStreamBytes = MaxUnpackedBytes + maxEntries*1024 + 1024*1024
)

// lock serialises read-modify-write of install lists and the install/unpack steps.
var lock sync.Mutex

func unsafeSkill(why string) error {
	return platform.BadReq("unsafe skill archive: " + why).WithReason("unsafe_skill")
}

// UnpackSkill unpacks a skill .tar.gz into dest (which must not exist). Only regular files and
// directories are accepted; absolute paths, "..", links and anything else are refused, as is a
// total over MaxUnpackedBytes. root is the project folder: nothing is created above it, and
// nothing is left at dest or beside it on error.
func UnpackSkill(tarGz []byte, dest, root string) error {
	bad := platform.BadReq("bad skill destination")
	parent, id := filepath.Dir(dest), filepath.Base(dest)
	if rel, err := filepath.Rel(root, dest); err != nil || rel == "." || strings.HasPrefix(rel, "..") {
		return bad
	}
	if fi, err := os.Stat(root); err != nil || !fi.IsDir() {
		return bad
	}
	// Missing parents (e.g. .agents/skills) are created only once the archive has passed. The
	// temp dir goes in the nearest existing ancestor, on dest's filesystem, never above root.
	var missing []string
	base := parent
	for {
		if _, err := os.Stat(base); err == nil {
			break
		}
		if base == root || filepath.Dir(base) == base {
			return bad
		}
		missing = append(missing, base)
		base = filepath.Dir(base)
	}
	random := make([]byte, 8)
	_, _ = rand.Read(random)
	tmp := filepath.Join(base, "."+id+".partial-"+hex.EncodeToString(random))
	if err := os.Mkdir(tmp, 0o755); err != nil {
		return platform.FromIO(err)
	}
	done := false
	defer func() {
		if !done {
			_ = os.RemoveAll(tmp)
		}
	}()
	if err := unpackInto(tarGz, tmp); err != nil {
		return err
	}
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return platform.FromIO(err)
	}
	if err := os.Rename(tmp, dest); err != nil {
		for _, dir := range missing {
			_ = os.Remove(dir)
		}
		return platform.FromIO(err)
	}
	done = true
	return nil
}

func unpackInto(tarGz []byte, root string) error {
	gz, err := gzip.NewReader(bytes.NewReader(tarGz))
	if err != nil {
		return unsafeSkill(fmt.Sprintf("not a gzip tarball (%v)", err))
	}
	limited := &io.LimitedReader{R: gz, N: maxStreamBytes}
	archive := tar.NewReader(limited)
	// Filesystem errors here come from the archive's contents (duplicate or clashing names).
	fsErr := func(err error) error { return unsafeSkill(fmt.Sprintf("cannot unpack entry (%v)", err)) }
	var total int64
	for n := 0; ; n++ {
		h, err := archive.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if n >= maxEntries {
			return unsafeSkill("too many entries")
		}
		if err != nil {
			return unsafeSkill(fmt.Sprintf("unreadable entry (%v)", err))
		}
		// Pax global headers are metadata only (git archive writes one).
		if h.Typeflag == tar.TypeXGlobalHeader {
			continue
		}
		if strings.HasPrefix(h.Name, "/") {
			return unsafeSkill(fmt.Sprintf("path %s is not allowed", h.Name))
		}
		var parts []string
		for _, p := range strings.Split(h.Name, "/") {
			switch p {
			case "", ".":
			case "..":
				return unsafeSkill(fmt.Sprintf("path %s is not allowed", h.Name))
			default:
				parts = append(parts, p)
			}
		}
		rel := filepath.Join(parts...)
		target := filepath.Join(root, rel)
		if h.Typeflag == tar.TypeDir {
			// Go's reader treats a dir's payload as more headers rather than skipping it; a
			// directory with a declared payload is malformed either way (Rust rejects it too).
			if h.Size != 0 {
				return unsafeSkill(h.Name + " is a directory with a payload")
			}
			if rel != "" {
				if err := os.MkdirAll(target, 0o755); err != nil {
					return fsErr(err)
				}
			}
			continue
		}
		if h.Typeflag != tar.TypeReg || rel == "" {
			return unsafeSkill(fmt.Sprintf("%s is not a regular file or directory", h.Name))
		}
		total += h.Size
		if h.Size < 0 || total > MaxUnpackedBytes {
			return unsafeSkill("unpacked size over the limit")
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return fsErr(err)
		}
		mode := os.FileMode(0o644)
		if h.Mode&0o100 != 0 {
			mode = 0o755
		}
		// O_EXCL refuses an existing file or symlink, so a repeated name cannot redirect a write.
		out, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
		if err != nil {
			return fsErr(err)
		}
		copied, err := io.Copy(out, io.LimitReader(archive, h.Size+1))
		out.Close()
		if err != nil {
			return fsErr(err)
		}
		if copied != h.Size {
			return unsafeSkill("entry size does not match its header")
		}
	}
	// Hitting the byte cap truncates the stream, which can look like a clean end of archive.
	if limited.N == 0 {
		return unsafeSkill("archive expands past the size limit")
	}
	return nil
}

// InstallRecord is one entry of <runtime>/plugins/projects/<id>/installs.json.
type InstallRecord struct {
	ID          string `json:"id"`
	InstalledAt uint64 `json:"installedAt"`
}

// InstalledView is GET /api/projects/{id}/plugins.
type InstalledView struct {
	Installed    []InstallRecord `json:"installed"`
	SkillFolders []string        `json:"skillFolders"`
}

// CheckID rejects an id the catalog could not have produced, before it reaches a path.
func CheckID(id string) error {
	if ValidID(id) {
		return nil
	}
	return platform.BadReq("invalid plugin id: " + id)
}

// Installer installs catalog skills into registered projects.
type Installer struct {
	Projects   platform.Projects
	Catalog    *Catalog
	Events     *platform.EventBus
	RuntimeDir string
}

func (in *Installer) installsPath(projectID string) string {
	return filepath.Join(in.RuntimeDir, "plugins", "projects", projectID, "installs.json")
}

// readInstalls: a missing or unreadable list is an empty one.
func readInstalls(path string) []InstallRecord {
	list := []InstallRecord{}
	if b, err := os.ReadFile(path); err == nil {
		if json.Unmarshal(b, &list) != nil || list == nil {
			list = []InstallRecord{}
		}
	}
	return list
}

func writeInstalls(path string, list []InstallRecord) error {
	b, err := json.Marshal(list)
	if err != nil {
		return platform.IOErr(err.Error())
	}
	return platform.WritePrivate(path, b)
}

// skillsRoot is <project>/.agents/skills, refusing a symlinked or non-dir .agents or skills.
func skillsRoot(project string) (string, error) {
	p := project
	for _, part := range []string{".agents", "skills"} {
		p = filepath.Join(p, part)
		if fi, err := os.Lstat(p); err == nil && (fi.Mode()&os.ModeSymlink != 0 || !fi.IsDir()) {
			return "", platform.Sandbox(part + " must be a plain directory")
		}
	}
	return p, nil
}

// existingProjectDir is the registered project folder, which must still exist.
func (in *Installer) existingProjectDir(projectID string) (string, error) {
	p, err := in.Projects.Get(projectID)
	if err != nil {
		return "", err
	}
	if fi, err := os.Stat(p.Dir); err != nil || !fi.IsDir() {
		return "", platform.Enoent("project folder is missing: " + projectID)
	}
	return p.Dir, nil
}

// Install downloads, hash-checks and unpacks the plugin's skill (kept when the folder already
// exists), then records it. Installing twice returns the first record.
func (in *Installer) Install(projectID, pluginID string) (*InstallRecord, error) {
	if err := CheckID(pluginID); err != nil {
		return nil, err
	}
	entry, ok := in.Catalog.Entry(pluginID)
	if !ok {
		return nil, platform.Enoent("no such plugin: " + pluginID)
	}
	project, err := in.existingProjectDir(projectID)
	if err != nil {
		return nil, err
	}
	lock.Lock()
	defer lock.Unlock()

	listPath := in.installsPath(projectID)
	list := readInstalls(listPath)
	for _, r := range list {
		if r.ID == pluginID {
			return &r, nil
		}
	}
	root, err := skillsRoot(project)
	if err != nil {
		return nil, err
	}
	dest := filepath.Join(root, pluginID)
	created := false
	if _, err := os.Lstat(dest); err != nil {
		b, err := in.Catalog.Download(entry.Skill.URL, MaxDownloadBytes)
		if err != nil {
			return nil, err
		}
		sum := sha256.Sum256(b)
		if !strings.EqualFold(hex.EncodeToString(sum[:]), strings.TrimSpace(entry.Skill.Sha256)) {
			return nil, platform.BadReq("skill download does not match the catalog hash").WithReason("skill_hash_mismatch")
		}
		if err := UnpackSkill(b, dest, project); err != nil {
			return nil, err
		}
		created = true
	}
	record := InstallRecord{ID: pluginID, InstalledAt: uint64(time.Now().Unix())}
	if err := writeInstalls(listPath, append(list, record)); err != nil {
		if created {
			_ = os.RemoveAll(dest)
		}
		return nil, err
	}
	in.Events.Emit(platform.PluginInstalled, map[string]any{"projectId": projectID, "pluginId": pluginID})
	return &record, nil
}

// Uninstall drops the record and, with removeSkill, the skill folder.
func (in *Installer) Uninstall(projectID, pluginID string, removeSkill bool) error {
	if err := CheckID(pluginID); err != nil {
		return err
	}
	project, err := in.existingProjectDir(projectID)
	if err != nil {
		return err
	}
	lock.Lock()
	defer lock.Unlock()
	listPath := in.installsPath(projectID)
	list := readInstalls(listPath)
	kept := list[:0:0]
	for _, r := range list {
		if r.ID != pluginID {
			kept = append(kept, r)
		}
	}
	if len(kept) != len(list) {
		if err := writeInstalls(listPath, kept); err != nil {
			return err
		}
	}
	if removeSkill {
		root, err := skillsRoot(project)
		if err != nil {
			return err
		}
		dest := filepath.Join(root, pluginID)
		if fi, err := os.Lstat(dest); err == nil {
			if fi.IsDir() {
				err = os.RemoveAll(dest)
			} else {
				err = os.Remove(dest) // a link or file is not ours to follow
			}
			if err != nil {
				return platform.FromIO(err)
			}
		}
	}
	in.Events.Emit(platform.PluginRemoved, map[string]any{"projectId": projectID, "pluginId": pluginID})
	return nil
}

// Installed is the project's install list plus which catalog skills have a folder.
func (in *Installer) Installed(projectID string) (*InstalledView, error) {
	project, err := in.existingProjectDir(projectID)
	if err != nil {
		return nil, err
	}
	installed := readInstalls(in.installsPath(projectID))
	root, err := skillsRoot(project)
	if err != nil {
		return nil, err
	}
	folders := []string{}
	for _, e := range in.Catalog.View().Entries {
		if fi, err := os.Stat(filepath.Join(root, e.ID)); err == nil && fi.IsDir() {
			folders = append(folders, e.ID)
		}
	}
	return &InstalledView{installed, folders}, nil
}
