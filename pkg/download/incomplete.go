package download

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/GopeedLab/gopeed/internal/fetcher"
	"github.com/GopeedLab/gopeed/pkg/base"
	"github.com/GopeedLab/gopeed/pkg/util"
)

// incompleteStaging is the staging location assigned to a prepared task.
type incompleteStaging struct {
	// dir is the per-task directory that holds the unfinished download.
	dir string
	// suffix is appended to every file name until the task completes.
	suffix string
}

// incompleteStagingForTask resolves the incomplete staging configuration for a
// new task. Staging is off by default: a missing or nil config means the task
// keeps writing directly into its download directory. BT tasks are not staged
// because the torrent storage already writes ".part" files natively and seeds
// from its bound directory after completion.
//
// Only fetcher managers that rename duplicates are staged, so prepareTask
// runs the decision under checkDuplicateLock and file names stay unique.
func (d *Downloader) incompleteStagingForTask(taskID, protocol string) (*incompleteStaging, error) {
	cfg, err := d.GetConfig()
	if err != nil {
		return nil, err
	}
	incomplete := cfg.Incomplete
	if incomplete == nil || !incomplete.Enabled {
		return nil, nil
	}
	if protocol == "bt" {
		return nil, nil
	}
	if err := incomplete.Validate(); err != nil {
		return nil, err
	}
	dir, err := d.initDownloadPath(dartTrimSpace(incomplete.Dir))
	if err != nil {
		return nil, err
	}
	if taskID == "" {
		return nil, errors.New("task id is required to stage incomplete downloads")
	}
	return &incompleteStaging{
		dir:    filepath.Join(dir, taskID),
		suffix: incomplete.EffectiveExtension(),
	}, nil
}

// reserveStagedTarget reserves the final destination of a staged task so
// concurrent staged tasks with the same name pick unique final names.
func (d *Downloader) reserveStagedTarget(taskID, target string) {
	d.stagedTargetsLock.Lock()
	defer d.stagedTargetsLock.Unlock()
	if d.stagedTargets == nil {
		d.stagedTargets = make(map[string]string)
	}
	d.stagedTargets[taskID] = target
}

// releaseStagedTarget drops the reservation of a task.
func (d *Downloader) releaseStagedTarget(taskID string) {
	d.stagedTargetsLock.Lock()
	defer d.stagedTargetsLock.Unlock()
	delete(d.stagedTargets, taskID)
}

// stagedTargetReserved reports whether another staged task reserves candidate.
func (d *Downloader) stagedTargetReserved(candidate, taskID string) bool {
	d.stagedTargetsLock.Lock()
	defer d.stagedTargetsLock.Unlock()
	for id, target := range d.stagedTargets {
		if id != taskID && target == candidate {
			return true
		}
	}
	return false
}

// stagedFinalTarget returns the destination a staged task reserves.
func stagedFinalTarget(meta *fetcher.FetcherMeta) string {
	if meta == nil || meta.Res == nil {
		return ""
	}
	if meta.Res.Name != "" {
		return meta.FolderPath()
	}
	return meta.SingleFilepath()
}

// commitStagedTask moves the staged files of a completed task into its final
// download directory and restores their real names. It is a no-op when the
// task does not use incomplete staging.
func (d *Downloader) commitStagedTask(task *Task, f fetcher.Fetcher) error {
	if task == nil || task.lifetime == nil {
		return nil
	}
	task.lock.Lock()
	defer task.lock.Unlock()
	if task.fetcher != f || task.lifetime.deleted.Load() {
		return nil
	}
	task.statusLock.Lock()
	if task.Status != base.DownloadStatusRunning || task.Meta == nil || !task.Meta.Staged() {
		task.statusLock.Unlock()
		return nil
	}
	meta := task.Meta
	stageDir := meta.StageDir
	suffix := meta.StageSuffix
	finalDir := ""
	if meta.Opts != nil {
		finalDir = meta.Opts.Path
	}
	task.statusLock.Unlock()

	task.lifetime.mu.Lock()
	defer task.lifetime.mu.Unlock()
	if task.lifetime.deleted.Load() {
		return nil
	}
	if finalDir == "" {
		return errors.New("download directory is empty")
	}
	renamed, err := moveStagedFiles(stageDir, finalDir, suffix)
	if err != nil {
		return err
	}
	if err := os.RemoveAll(stageDir); err != nil {
		return err
	}
	task.statusLock.Lock()
	meta.StageDir = ""
	meta.StageSuffix = ""
	if renamed != "" && meta.Opts != nil && meta.Res != nil && meta.Res.Name == "" && len(meta.Res.Files) == 1 {
		meta.Opts.Name = renamed
	}
	task.statusLock.Unlock()
	d.releaseStagedTarget(task.ID)
	return nil
}

// removeStagedFiles removes the incomplete staging directory of a task.
func removeStagedFiles(meta *fetcher.FetcherMeta) error {
	if meta == nil || !meta.Staged() {
		return nil
	}
	return os.RemoveAll(meta.StageDir)
}

// moveStagedFiles moves every staged file below stageDir into finalDir, after
// removing suffix from its base name. Files without the suffix (for example
// internal protocol staging folders) are left for RemoveAll. It returns the
// renamed base name when an existing destination forced a unique name for a
// single file task.
func moveStagedFiles(stageDir, finalDir, suffix string) (string, error) {
	info, err := os.Stat(stageDir)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", fmt.Errorf("incomplete staging path %q is not a directory", stageDir)
	}
	var files []string
	err = filepath.WalkDir(stageDir, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || !entry.Type().IsRegular() {
			return nil
		}
		files = append(files, path)
		return nil
	})
	if err != nil {
		return "", err
	}
	renamed := ""
	for _, src := range files {
		name := filepath.Base(src)
		if suffix == "" || name == suffix || !strings.HasSuffix(name, suffix) {
			continue
		}
		rel, err := filepath.Rel(stageDir, src)
		if err != nil {
			return "", err
		}
		finalName := strings.TrimSuffix(name, suffix)
		rel = filepath.Join(filepath.Dir(rel), finalName)
		if !filepath.IsLocal(rel) {
			return "", fmt.Errorf("staged file %q escapes the download directory", rel)
		}
		dst, err := freeDestination(filepath.Join(finalDir, rel))
		if err != nil {
			return "", err
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
			return "", err
		}
		if err := moveFileAtomic(src, dst); err != nil {
			return "", err
		}
		if filepath.Base(dst) != finalName && renamed == "" {
			renamed = filepath.Base(dst)
		}
	}
	return renamed, nil
}

// freeDestination returns dst when it is unused, or a unique name in the same
// directory when another file already occupies it.
func freeDestination(dst string) (string, error) {
	_, err := os.Lstat(dst)
	if errors.Is(err, os.ErrNotExist) {
		return dst, nil
	}
	if err != nil {
		return "", err
	}
	parent := filepath.Dir(dst)
	limit := util.FilenameLimitForDir(parent)
	name, err := limit.UniqueName(parent, filepath.Base(dst))
	if err != nil {
		return "", err
	}
	return filepath.Join(parent, name), nil
}

// moveFileAtomic places src at dst. A same-volume rename is atomic; when the
// rename fails (for example a cross-volume incomplete directory) the file is
// copied to a temporary file next to dst, renamed into place and then the
// source is removed.
func moveFileAtomic(src, dst string) error {
	return moveFileWith(src, dst, os.Rename)
}

func moveFileWith(src, dst string, rename func(string, string) error) error {
	if err := rename(src, dst); err == nil {
		return nil
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	info, err := in.Stat()
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(dst), ".gopeed-move-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	fail := func(err error) error {
		tmp.Close()
		os.Remove(tmpName)
		return err
	}
	if _, err := io.Copy(tmp, in); err != nil {
		return fail(err)
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return err
	}
	if err := os.Chmod(tmpName, info.Mode().Perm()); err != nil {
		os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, dst); err != nil {
		os.Remove(tmpName)
		return err
	}
	return os.Remove(src)
}
