package download

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path"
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

// stagedTargetKey normalizes a final destination so reservations compare
// equal regardless of whether a path was built with path.Join or
// filepath.Join, which disagree about separators on Windows.
func stagedTargetKey(target string) string {
	if target == "" {
		return ""
	}
	return path.Clean(strings.ReplaceAll(target, `\`, "/"))
}

// reserveStagedTarget reserves the final destination of a staged task so
// concurrent staged tasks with the same name pick unique final names.
func (d *Downloader) reserveStagedTarget(taskID, target string) {
	key := stagedTargetKey(target)
	if key == "" {
		return
	}
	d.stagedTargetsLock.Lock()
	defer d.stagedTargetsLock.Unlock()
	if d.stagedTargets == nil {
		d.stagedTargets = make(map[string]string)
	}
	d.stagedTargets[taskID] = key
}

// releaseStagedTarget drops the reservation of a task.
func (d *Downloader) releaseStagedTarget(taskID string) {
	d.stagedTargetsLock.Lock()
	defer d.stagedTargetsLock.Unlock()
	delete(d.stagedTargets, taskID)
}

// stagedTargetReserved reports whether another staged task reserves candidate.
func (d *Downloader) stagedTargetReserved(candidate, taskID string) bool {
	key := stagedTargetKey(candidate)
	if key == "" {
		return false
	}
	d.stagedTargetsLock.Lock()
	defer d.stagedTargetsLock.Unlock()
	for id, target := range d.stagedTargets {
		if id != taskID && target == key {
			return true
		}
	}
	return false
}

// stagedFinalTarget returns the destination a staged task reserves. It builds
// the path with filepath.Join so the reservation key matches prepared names
// on every platform, including Windows.
func stagedFinalTarget(meta *fetcher.FetcherMeta) string {
	if meta == nil || meta.Opts == nil {
		return ""
	}
	if meta.Res == nil {
		// A reset task lost its resource but keeps the prepared final name, so
		// the reservation of its staged target falls back to the options.
		if meta.Opts.Path == "" || meta.Opts.Name == "" {
			return ""
		}
		return filepath.Join(meta.Opts.Path, meta.Opts.Name)
	}
	if meta.Res.Name != "" {
		folder := meta.Res.Name
		if meta.Opts.Name != "" {
			folder = meta.Opts.Name
		}
		return filepath.Join(meta.Opts.Path, folder)
	}
	if len(meta.Res.Files) == 0 {
		return ""
	}
	file := meta.Res.Files[0]
	fileName := file.Name
	if meta.Opts.Name != "" {
		fileName = meta.Opts.Name
	}
	return filepath.Join(meta.Opts.Path, file.Path, fileName)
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
	singleFileName := ""
	if meta.Opts != nil {
		finalDir = meta.Opts.Path
		// The staged file keeps the name the transfer started with, while a
		// rename during the download only changes Opts.Name; the final name is
		// therefore decided here for single file tasks.
		if meta.Res != nil && meta.Res.Name == "" && len(meta.Res.Files) == 1 {
			singleFileName = meta.Opts.Name
		}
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
	// After a rename while the task was paused, the staging directory can hold
	// files under the previous name or folder. Only publish the files that
	// match the current prepared name; stale siblings are removed with the
	// staging directory.
	onlyRel := ""
	if meta.Opts != nil && meta.Res != nil {
		if meta.Res.Name == "" && len(meta.Res.Files) == 1 {
			file := meta.Res.Files[0]
			name := file.Name
			if meta.Opts.Name != "" {
				name = meta.Opts.Name
			}
			onlyRel = filepath.Join(file.Path, name+suffix)
		} else {
			folder := meta.Res.Name
			if meta.Opts.Name != "" {
				folder = meta.Opts.Name
			}
			onlyRel = folder
		}
	}
	renamed, err := moveStagedFilesFiltered(stageDir, finalDir, suffix, singleFileName, onlyRel)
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
// internal protocol staging folders) are left for RemoveAll. singleFileName
// overrides the final base name for a single file task. It returns the renamed
// base name when an existing destination forced a unique name for a single
// file task.
func moveStagedFiles(stageDir, finalDir, suffix, singleFileName string) (string, error) {
	return moveStagedFilesFiltered(stageDir, finalDir, suffix, singleFileName, "")
}

// moveStagedFilesFiltered is moveStagedFiles restricted to onlyRel (a file or
// folder relative to stageDir) when that path exists. When onlyRel is empty or
// missing, every staged file is moved, which keeps older layouts working.
func moveStagedFilesFiltered(stageDir, finalDir, suffix, singleFileName, onlyRel string) (string, error) {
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
	filterFile := false
	if onlyRel != "" {
		expected := filepath.Join(stageDir, filepath.FromSlash(onlyRel))
		if expectedInfo, err := os.Stat(expected); err != nil {
			onlyRel = ""
		} else {
			onlyRel = filepath.Clean(onlyRel)
			filterFile = !expectedInfo.IsDir()
		}
	}
	var files []string
	err = filepath.WalkDir(stageDir, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || !entry.Type().IsRegular() {
			return nil
		}
		rel, relErr := filepath.Rel(stageDir, path)
		if relErr != nil {
			return relErr
		}
		if isHLSInternalRelPath(rel) {
			return nil
		}
		if onlyRel != "" {
			cleanRel := filepath.Clean(rel)
			if filterFile {
				if cleanRel != onlyRel {
					return nil
				}
			} else if cleanRel != onlyRel && !strings.HasPrefix(cleanRel, onlyRel+string(filepath.Separator)) {
				return nil
			}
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
		if singleFileName != "" {
			finalName = singleFileName
		}
		rel = filepath.Join(filepath.Dir(rel), finalName)
		if !filepath.IsLocal(rel) {
			return "", fmt.Errorf("staged file %q escapes the download directory", rel)
		}
		dst, err := moveToFreeDestination(src, filepath.Join(finalDir, rel))
		if err != nil {
			return "", err
		}
		if filepath.Base(dst) != finalName && renamed == "" {
			renamed = filepath.Base(dst)
		}
	}
	return renamed, nil
}

// isHLSInternalRelPath reports whether rel points at HLS staging state. The
// HLS fetcher keeps its journal and segment temp files under names prefixed
// with ".gopeed-hls-"; they must never be moved out as final files even when
// the configured incomplete extension happens to match their extension.
func isHLSInternalRelPath(rel string) bool {
	for _, part := range strings.Split(filepath.ToSlash(rel), "/") {
		if strings.HasPrefix(part, ".gopeed-hls-") {
			return true
		}
	}
	return false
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

// moveToFreeDestination moves src to dst, or to a unique name in the same
// directory when dst is already occupied. Another mover can claim the name
// between the check and the move; the exclusive claim makes that move return
// os.ErrExist, so the next candidate is tried instead of overwriting.
func moveToFreeDestination(src, dst string) (string, error) {
	const maxAttempts = 1000
	for attempt := 0; attempt < maxAttempts; attempt++ {
		target, err := freeDestination(dst)
		if err != nil {
			return "", err
		}
		if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
			return "", err
		}
		err = moveFileAtomic(src, target)
		if err == nil {
			return target, nil
		}
		if errors.Is(err, os.ErrExist) {
			continue
		}
		return "", err
	}
	return "", fmt.Errorf("could not find a free destination for %q", dst)
}

// moveFileAtomic places src at dst without replacing an existing file. A
// same-volume rename is atomic; when the rename fails (for example a
// cross-volume incomplete directory) the file is copied to a temporary file
// next to dst, renamed into place and then the source is removed.
func moveFileAtomic(src, dst string) error {
	return moveFileWith(src, dst, os.Rename)
}

// claimDestination exclusively creates dst so concurrent movers can never
// both believe they own the same destination. An existing file yields
// os.ErrExist instead of being replaced.
func claimDestination(dst string) error {
	file, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0666)
	if err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		os.Remove(dst)
		return err
	}
	return nil
}

func moveFileWith(src, dst string, rename func(string, string) error) error {
	if err := claimDestination(dst); err != nil {
		return err
	}
	placed := false
	defer func() {
		if !placed {
			os.Remove(dst)
		}
	}()
	if err := rename(src, dst); err == nil {
		placed = true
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
	placed = true
	return os.Remove(src)
}
