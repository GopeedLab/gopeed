package util

import (
	"errors"
	"fmt"
	"io"
	"os"
	syspath "path"
	"path/filepath"
	"strings"
	"time"
)

func Dir(path string) string {
	dir := syspath.Dir(path)
	if dir == "." {
		return ""
	}
	return dir
}

func Filepath(path string, originName string, customName string) string {
	if customName == "" {
		customName = originName
	}
	return syspath.Join(path, customName)
}

// SafeRemove remove file safely, ignoring errors if the path does not exist.
func SafeRemove(name string) error {
	if err := os.Remove(name); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// CheckDuplicateAndRename fits the basename and any duplicate suffix to the target volume.
func CheckDuplicateAndRename(path string) (string, error) {
	dir, name := filepath.Split(path)
	return FilenameLimitForDir(dir).UniqueName(dir, name)
}

// UniqueName sanitizes a basename and checks each candidate on disk, reserving the
// suffix as the number grows from (9) to (10) and beyond.
func (l FilenameLimit) UniqueName(dir, name string) (string, error) {
	return l.UniqueNameReserved(dir, name, nil)
}

// UniqueNameReserved behaves like UniqueName and also treats candidates for
// which reserved reports true as already taken, e.g. names claimed by staged
// downloads that have not reached the directory yet.
func (l FilenameLimit) UniqueNameReserved(dir, name string, reserved func(candidate string) bool) (string, error) {
	name = ReplaceInvalidFilename(name)
	for i := 0; ; i++ {
		suffix := ""
		if i > 0 {
			suffix = fmt.Sprintf(" (%d)", i)
		}
		if len(suffix) >= l.Max {
			return "", errors.New("filename limit too small for duplicate suffix")
		}
		candidate := l.fit(name, suffix)
		if candidate == "" || candidate == "." || candidate == ".." {
			return "", errors.New("invalid download name")
		}
		if reserved != nil && reserved(candidate) {
			continue
		}
		_, err := os.Stat(filepath.Join(dir, candidate))
		if errors.Is(err, os.ErrNotExist) {
			return candidate, nil
		}
		if err != nil {
			return "", err
		}
	}
}

// CopyDir Copy all files to the target directory, if the file already exists, it will be overwritten.
// Remove target file if the source file is not exist.
func CopyDir(source string, target string, excludeDir ...string) error {
	if err := os.MkdirAll(target, 0755); err != nil {
		return err
	}
	if err := filepath.Walk(source, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			if len(excludeDir) > 0 {
				for _, dir := range excludeDir {
					if info.IsDir() && info.Name() == dir {
						return filepath.SkipDir
					}
				}
			}
			return nil
		}
		relPath, err := filepath.Rel(source, path)
		if err != nil {
			return err
		}
		targetPath := filepath.Join(target, relPath)
		if err := os.MkdirAll(filepath.Dir(targetPath), 0755); err != nil {
			return err
		}
		if err := copyForce(path, targetPath); err != nil {
			return err
		}
		return nil
	}); err != nil {
		return err
	}

	if err := filepath.Walk(target, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			if len(excludeDir) > 0 {
				for _, dir := range excludeDir {
					if info.IsDir() && info.Name() == dir {
						return filepath.SkipDir
					}
				}
			}
			return nil
		}
		relPath, err := filepath.Rel(target, path)
		if err != nil {
			return err
		}
		targetPath := filepath.Join(target, relPath)
		sourcePath := filepath.Join(source, relPath)
		// if source file is not exist, remove target file
		if _, err := os.Stat(sourcePath); os.IsNotExist(err) {
			if err := SafeRemove(targetPath); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return err
	}
	return nil
}

// copy file, if the target file already exists, it will be overwritten.
func copyForce(source string, target string) error {
	sourceFile, err := os.Open(source)
	if err != nil {
		return err
	}
	defer sourceFile.Close()

	targetFile, err := os.Create(target)
	if err != nil {
		return err
	}
	defer targetFile.Close()

	_, err = io.Copy(targetFile, sourceFile)
	if err != nil {
		return err
	}
	return nil
}

func CreateDirIfNotExist(dir string) error {
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		return os.MkdirAll(dir, 0o777)
	}
	return nil
}

// IsExistsFile check file exists and is a file
func IsExistsFile(path string) bool {
	info, err := os.Stat(path)
	// if file exists and is a file
	if err == nil && !info.IsDir() {
		return true
	}
	return false
}

// SafeFilename uses a conservative byte limit when no destination is known.
// For downloads use FilenameLimitForDir(dir).SafeFilename instead.
func SafeFilename(filename string) string {
	return FilenameLimit{Max: MaxFilenameLength}.SafeFilename(filename)
}

func (l FilenameLimit) SafeFilename(filename string) string {
	return l.fit(ReplaceInvalidFilename(filename), "")
}

// ReplaceInvalidFilename sanitizes a name without prematurely shortening it
// before the destination volume is known.
func ReplaceInvalidFilename(name string) string {
	for _, char := range invalidPathChars {
		name = strings.ReplaceAll(name, char, "_")
	}
	return name
}

// TruncateFilename truncates to a byte limit while preserving the extension.
// Deprecated: Use FilenameLimitForDir(dir).SafeFilename for downloads.
func TruncateFilename(filename string, maxLength int) string {
	return FilenameLimit{Max: maxLength}.fit(filename, "")
}

func (l FilenameLimit) fit(name, suffix string) string {
	// Duplicate suffixes are ASCII, so their length is the same in both units.
	available := l.Max - len(suffix)
	if suffix == "" && l.Len(name) <= available {
		return name
	}
	ext := syspath.Ext(name)
	// A leading dot alone does not introduce an extension. Treat unusually
	// long extensions as part of the title when shortening it.
	const maxExtensionLength = 20
	if ext == name || ext == "." || (len(ext) >= maxExtensionLength && l.Len(name) > available) {
		ext = ""
	}
	stem := l.prefix(strings.TrimSuffix(name, ext), available-l.Len(ext))
	if stem == "" {
		return l.prefix(name, available) + suffix
	}
	return stem + suffix + ext
}

// ReplacePathPlaceholders replaces date placeholders in a path with actual values
// Supported placeholders:
//   - %year%  - Current year (e.g., 2025)
//   - %month% - Current month (01-12)
//   - %day%   - Current day (01-31)
//   - %date%  - Full date format (2025-01-01)
func ReplacePathPlaceholders(path string) string {
	if path == "" {
		return ""
	}

	now := time.Now()
	year := fmt.Sprintf("%d", now.Year())
	month := fmt.Sprintf("%02d", now.Month())
	day := fmt.Sprintf("%02d", now.Day())
	date := fmt.Sprintf("%s-%s-%s", year, month, day)

	path = strings.ReplaceAll(path, "%year%", year)
	path = strings.ReplaceAll(path, "%month%", month)
	path = strings.ReplaceAll(path, "%day%", day)
	path = strings.ReplaceAll(path, "%date%", date)

	return path
}
