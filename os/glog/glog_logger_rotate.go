// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

package glog

import (
	"context"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/gogf/gf/v2/container/garray"
	"github.com/gogf/gf/v2/encoding/gcompress"
	"github.com/gogf/gf/v2/internal/intlog"
	"github.com/gogf/gf/v2/os/gfile"
	"github.com/gogf/gf/v2/os/gmlock"
	"github.com/gogf/gf/v2/os/gtime"
	"github.com/gogf/gf/v2/os/gtimer"
	"github.com/gogf/gf/v2/text/gregex"
)

const (
	memoryLockPrefixForRotating = "glog.rotateChecksTimely:"
)

// Rotation matches the backup suffix and the same datetime placeholders used by getFilePath.
var (
	rotationSuffix  = regexp.MustCompile(`\.\d{20}\.log(\.gz)?$`)
	rotationDate    = regexp.MustCompile(`{.+?}`)
	rotationToken   = regexp.MustCompile(`\\.|.`)
	rotationLetters = regexp.MustCompile(`[A-Za-z]+`)
	rotationDigit   = regexp.MustCompile(`[0-9]`)
)

// rotateFileBySize rotates the current logging file according to the
// configured rotation size.
func (l *Logger) rotateFileBySize(ctx context.Context, now time.Time) {
	if l.config.RotateSize <= 0 {
		return
	}
	if err := l.doRotateFile(ctx, l.getFilePath(now)); err != nil {
		// panic(err)
		intlog.Errorf(ctx, `%+v`, err)
	}
}

// doRotateFile rotates the given logging file.
func (l *Logger) doRotateFile(ctx context.Context, filePath string) error {
	memoryLockKey := "glog.doRotateFile:" + filePath
	if !gmlock.TryLock(memoryLockKey) {
		return nil
	}
	defer gmlock.Unlock(memoryLockKey)

	intlog.PrintFunc(ctx, func() string {
		return fmt.Sprintf(`start rotating file by size: %s, file: %s`, gfile.SizeFormat(filePath), filePath)
	})
	defer intlog.PrintFunc(ctx, func() string {
		return fmt.Sprintf(`done rotating file by size: %s, size: %s`, gfile.SizeFormat(filePath), filePath)
	})

	// No backups, it then just removes the current logging file.
	if l.config.RotateBackupLimit == 0 {
		if err := gfile.RemoveFile(filePath); err != nil {
			return err
		}
		intlog.Printf(
			ctx,
			`%d size exceeds, no backups set, remove original logging file: %s`,
			l.config.RotateSize, filePath,
		)
		return nil
	}
	// Else it creates new backup files.
	var (
		dirPath     = gfile.Dir(filePath)
		fileName    = gfile.Name(filePath)
		fileExtName = gfile.ExtName(filePath)
		newFilePath = ""
	)
	// Rename the logging file by adding extra datetime information to microseconds, like:
	// access.log          -> access.20200326101301899002.log
	// access.20200326.log -> access.20200326.20200326101301899002.log
	for {
		var (
			now   = gtime.Now()
			micro = now.Microsecond() % 1000
		)
		if micro == 0 {
			micro = 101
		} else {
			for micro < 100 {
				micro *= 10
			}
		}
		newFilePath = gfile.Join(
			dirPath,
			fmt.Sprintf(
				`%s.%s%d.%s`,
				fileName, now.Format("YmdHisu"), micro, fileExtName,
			),
		)
		if !gfile.Exists(newFilePath) {
			break
		} else {
			intlog.Printf(ctx, `rotation file exists, continue: %s`, newFilePath)
		}
	}
	intlog.Printf(ctx, "rotating file by size from %s to %s", filePath, newFilePath)
	if err := gfile.Rename(filePath, newFilePath); err != nil {
		return err
	}
	return nil
}

// rotatingFile is the logging file that the rotation feature takes care of.
type rotatingFile struct {
	logger atomic.Pointer[Logger] // The logger that printed to the file last, its configuration is used for the checks.
	path   string                 // Logging directory path.
	file   string                 // Format pattern for logging file.
}

// initRotateChecks initializes the rotation checks for current logging file.
// It checks the file immediately for the first time, and leaves it to the timely checks after then.
func (l *Logger) initRotateChecks(ctx context.Context) {
	if l.config.Path == "" {
		return
	}
	key := l.config.Path + gfile.Separator + l.config.File
	if v := l.config.rotatingFiles.Get(key); v != nil {
		v.(*rotatingFile).logger.Store(l)
		return
	}
	f := &rotatingFile{path: l.config.Path, file: l.config.File}
	f.logger.Store(l)
	if !l.config.rotatingFiles.SetIfNotExist(key, f) {
		return
	}
	// The timely checks are started just once for the logger and all its cloned loggers.
	if l.config.rotatedHandlerInitialized.Cas(false, true) {
		defer func() {
			gtimer.AddOnce(ctx, l.config.RotateCheckInterval, l.rotateChecksTimely)
			intlog.Printf(ctx, "logger rotation initialized: every %s", l.config.RotateCheckInterval.String())
		}()
	}
	// It does not block the logging if there are checks running in the same directory.
	memoryLockKey := memoryLockPrefixForRotating + f.path
	if !gmlock.TryLock(memoryLockKey) {
		return
	}
	defer gmlock.Unlock(memoryLockKey)
	files, err := scanRotatingFiles(f.path)
	if err != nil {
		intlog.Errorf(ctx, `%+v`, err)
		return
	}
	f.rotateChecks(ctx, files)
}

// scanRotatingFiles retrieves the logging files and their rotated files under `path`.
// The key of the returned map is the logging file name relative to `path`, eg:
// access.log -> [access.log, access.20200326101301899002.log, access.20200326101301899002.log.gz]
func scanRotatingFiles(path string) (map[string][]string, error) {
	files, err := gfile.ScanDirFile(path, "*.log, *.gz", true)
	if err != nil {
		return nil, err
	}
	var (
		result  = make(map[string][]string)
		dirPath = absDirPath(path)
	)
	for _, file := range files {
		name := rotationSuffix.ReplaceAllString(strings.TrimPrefix(file, dirPath), ".log")
		result[name] = append(result[name], file)
	}
	return result, nil
}

// absDirPath returns the absolute path of directory `path`, which ends with a separator.
func absDirPath(path string) string {
	return strings.TrimRight(gfile.Abs(path), gfile.Separator) + gfile.Separator
}

// filter returns the items of `files` that belong to current logging file, and removes them from `files`,
// so that they are not handled again if another format pattern also matches them.
// The parameter `files` is the result of scanRotatingFiles.
func (f *rotatingFile) filter(files map[string][]string) []string {
	const placeholder = "\uE000"
	var (
		now     = gtime.Now()
		formats []string
	)
	// The datetime formats are replaced with placeholders, as they may contain path separators.
	name := rotationDate.ReplaceAllStringFunc(f.file, func(s string) string {
		// Match fixed-width fields digit for digit, even next to unpadded fields.
		format := rotationToken.ReplaceAllStringFunc(strings.Trim(s, "{}"), func(token string) string {
			switch token[0] {
			case 'j', 'n', 'g', 'G', 'W':
				return `\d{1,2}`
			case 'z':
				return `\d{1,3}`
			case 'U':
				return `\d+`
			}
			// Literal and escaped characters must still match exactly.
			formatted := now.Format(token)
			value := gregex.Quote(filepath.FromSlash(formatted))
			if token[0] == '\\' || formatted == token {
				return value
			}
			return rotationDigit.ReplaceAllString(rotationLetters.ReplaceAllString(value, `[A-Za-z]+`), `\d`)
		})
		formats = append(formats, format)
		return placeholder
	})
	name = strings.TrimPrefix(gfile.Abs(gfile.Join(f.path, name)), absDirPath(f.path))
	if len(formats) == 0 {
		result := files[name]
		delete(files, name)
		return result
	}
	pattern := gregex.Quote(name)
	for _, format := range formats {
		pattern = strings.Replace(pattern, placeholder, format, 1)
	}
	var result []string
	for k, v := range files {
		if gregex.IsMatchString("^"+pattern+"$", k) {
			result = append(result, v...)
			delete(files, k)
		}
	}
	slices.Sort(result)
	return result
}

// rotateChecksTimely timely checks the backups expiration and the compression
// for the files of the logger and all its cloned loggers.
func (l *Logger) rotateChecksTimely(ctx context.Context) {
	defer gtimer.AddOnce(ctx, l.config.RotateCheckInterval, l.rotateChecksTimely)

	pathFiles := make(map[string][]*rotatingFile)
	l.config.rotatingFiles.Iterator(func(_ string, v any) bool {
		f := v.(*rotatingFile)
		pathFiles[f.path] = append(pathFiles[f.path], f)
		return true
	})
	for path, rotatingFiles := range pathFiles {
		rotateChecksInPath(ctx, path, rotatingFiles)
	}
}

// rotateChecksInPath does the rotation checks for `rotatingFiles`, which are all in directory `path`.
func rotateChecksInPath(ctx context.Context, path string, rotatingFiles []*rotatingFile) {
	// It here uses memory lock to guarantee the concurrent safety. It waits for the lock, as whoever
	// holds it might be another logger, which does not check these files.
	memoryLockKey := memoryLockPrefixForRotating + path
	gmlock.Lock(memoryLockKey)
	defer gmlock.Unlock(memoryLockKey)

	files, err := scanRotatingFiles(path)
	if err != nil {
		intlog.Errorf(ctx, `%+v`, err)
		return
	}
	for _, f := range rotatingFiles {
		f.rotateChecks(ctx, files)
	}
}

// rescan scans the logging directory again and returns the files that belong to current logging file.
func (f *rotatingFile) rescan(ctx context.Context) []string {
	files, err := scanRotatingFiles(f.path)
	if err != nil {
		intlog.Errorf(ctx, `%+v`, err)
	}
	return f.filter(files)
}

// rotateChecks checks the backups expiration and the compression for current logging file.
// The parameter `scannedFiles` is the result of scanRotatingFiles.
func (f *rotatingFile) rotateChecks(ctx context.Context, scannedFiles map[string][]string) {
	l := f.logger.Load()
	// Checks whether file rotation not enabled.
	if l.config.RotateSize <= 0 && l.config.RotateExpire == 0 {
		intlog.Printf(
			ctx,
			"logging rotation ignore checks: RotateSize: %d, RotateExpire: %s",
			l.config.RotateSize, l.config.RotateExpire.String(),
		)
		return
	}

	var (
		err   error
		now   = time.Now()
		files = f.filter(scannedFiles)
	)
	intlog.Printf(ctx, "logging rotation start checks: %+v", files)
	// =============================================================
	// Rotation of expired file checks.
	// =============================================================
	if l.config.RotateExpire > 0 {
		var (
			mtime         time.Time
			subDuration   time.Duration
			expireRotated bool
		)
		for _, file := range files {
			// ignore backup file
			if gregex.IsMatchString(`.+\.\d{20}\.log`, gfile.Basename(file)) || gfile.ExtName(file) == "gz" {
				continue
			}
			mtime = gfile.MTime(file)
			subDuration = now.Sub(mtime)
			if subDuration > l.config.RotateExpire {
				func() {
					memoryLockFileKey := memoryLockPrefixForPrintingToFile + file
					if !gmlock.TryLock(memoryLockFileKey) {
						return
					}
					defer gmlock.Unlock(memoryLockFileKey)
					expireRotated = true
					intlog.Printf(
						ctx,
						`%v - %v = %v > %v, rotation expire logging file: %s`,
						now, mtime, subDuration, l.config.RotateExpire, file,
					)
					if err = l.doRotateFile(ctx, file); err != nil {
						intlog.Errorf(ctx, `%+v`, err)
					}
				}()
			}
		}
		if expireRotated {
			// Update the files array.
			files = f.rescan(ctx)
		}
	}

	// =============================================================
	// Rotated file compression.
	// =============================================================
	needCompressFileArray := garray.NewStrArray()
	if l.config.RotateBackupCompress > 0 {
		for _, file := range files {
			// Eg: access.20200326101301899002.log.gz
			if gfile.ExtName(file) == "gz" {
				continue
			}
			// Eg:
			// access.20200326101301899002.log
			if gregex.IsMatchString(`.+\.\d{20}\.log`, gfile.Basename(file)) {
				needCompressFileArray.Append(file)
			}
		}
		if needCompressFileArray.Len() > 0 {
			for _, path := range needCompressFileArray.Iterator {
				err := gcompress.GzipFile(path, path+".gz")
				if err == nil {
					intlog.Printf(ctx, `compressed done, remove original logging file: %s`, path)
					if err = gfile.RemoveFile(path); err != nil {
						intlog.Print(ctx, err)
					}
				} else {
					intlog.Print(ctx, err)
				}
			}
			// Update the files array.
			files = f.rescan(ctx)
		}
	}

	// =============================================================
	// Backups count limitation and expiration checks.
	// =============================================================
	backupFiles := garray.NewSortedArray(func(a, b any) int {
		// Sorted by rotated/backup file mtime.
		// The older rotated/backup file is put in the head of array.
		var (
			file1  = a.(string)
			file2  = b.(string)
			result = gfile.MTimestampMilli(file1) - gfile.MTimestampMilli(file2)
		)
		if result == 0 {
			// The files may be compressed at the same time, the file name contains the rotation time.
			result = int64(strings.Compare(file1, file2))
		}
		if result <= 0 {
			return -1
		}
		return 1
	})
	if l.config.RotateBackupLimit > 0 || l.config.RotateBackupExpire > 0 {
		for _, file := range files {
			if gregex.IsMatchString(`.+\.\d{20}\.log`, gfile.Basename(file)) {
				backupFiles.Add(file)
			}
		}
		intlog.Printf(ctx, `calculated backup files array: %+v`, backupFiles)
		diff := backupFiles.Len() - l.config.RotateBackupLimit
		for i := 0; i < diff; i++ {
			path, _ := backupFiles.PopLeft()
			intlog.Printf(ctx, `remove exceeded backup limit file: %s`, path)
			if err = gfile.RemoveFile(path.(string)); err != nil {
				intlog.Errorf(ctx, `%+v`, err)
			}
		}
		// Backups expiration checking.
		if l.config.RotateBackupExpire > 0 {
			var (
				mtime       time.Time
				subDuration time.Duration
			)
			for _, v := range backupFiles.Iterator {
				path := v.(string)
				mtime = gfile.MTime(path)
				subDuration = now.Sub(mtime)
				if subDuration <= l.config.RotateBackupExpire {
					break
				}
				intlog.Printf(
					ctx,
					`%v - %v = %v > %v, remove expired backup file: %s`,
					now, mtime, subDuration, l.config.RotateBackupExpire, path,
				)
				if err = gfile.RemoveFile(path); err != nil {
					intlog.Errorf(ctx, `%+v`, err)
				}
			}
		}
	}
}
