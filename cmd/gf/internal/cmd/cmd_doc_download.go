// Copyright GoFrame gf Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// This file implements the documentation archive download, progress reporting,
// cache layout and extraction.

package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/schollz/progressbar/v3"

	"github.com/gogf/gf/v2/encoding/gcompress"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/os/gfile"

	"github.com/gogf/gf/cmd/gf/v2/internal/utility/mlog"
	"github.com/gogf/gf/cmd/gf/v2/internal/utility/utils"
)

const (
	// docArchiveSuffix is the downloaded archive file suffix.
	docArchiveSuffix = ".zip"
	// docPartSuffix is the in-progress download file suffix.
	docPartSuffix = ".part"
	// docStagingPrefix is the staging directory prefix used during extraction.
	docStagingPrefix = ".staging-"
	// docIndexFile is the expected entry file of extracted documentation.
	docIndexFile = "index.html"
)

// docResolved is the resolved documentation selection used to build cache paths.
type docResolved struct {
	// Language is the selected documentation language.
	Language DocLanguage
	// Edition is the selected archive edition.
	Edition DocEdition
	// Version is the selected documentation version identifier.
	Version string
	// Branch is the resolved gf-site branch.
	Branch string
	// Proxy is the normalized download proxy prefix, empty for direct access.
	Proxy string
	// URL is the custom archive download URL, empty to build the official one.
	URL string
}

// DocSetting describes download and cache paths for one documentation archive.
type DocSetting struct {
	// BaseDir is the root cache directory of all documentation archives.
	BaseDir string
	// VersionDir is the cache directory of the selected archive version.
	VersionDir string
	// DocDir is the extracted documentation directory.
	DocDir string
	// DocURL is the final archive download URL.
	DocURL string
	// DocZipFile is the downloaded archive path.
	DocZipFile string
	// DocPartFile is the in-progress archive path.
	DocPartFile string
	// StagingDir is the temporary extraction directory.
	StagingDir string
	// Branch is the resolved gf-site branch.
	Branch string
	// Edition is the selected archive edition.
	Edition DocEdition
	// Version is the selected documentation version identifier.
	Version string
}

// docArchiveCorruptedError marks an archive that was downloaded but cannot be
// extracted, usually because the transfer was interrupted.
type docArchiveCorruptedError struct {
	// err is the underlying extraction error.
	err error
}

// Error implements the error interface.
func (e *docArchiveCorruptedError) Error() string {
	return e.err.Error()
}

// Unwrap returns the underlying extraction error.
func (e *docArchiveCorruptedError) Unwrap() error {
	return e.err
}

var (
	// docDownloadHTTPClient is replaceable for tests. It intentionally has no
	// overall timeout because documentation archives can be large.
	docDownloadHTTPClient = &http.Client{}
)

// docBaseDir returns the documentation cache root directory.
func docBaseDir(configuredPath string) string {
	if configuredPath == "" {
		return filepath.FromSlash(gfile.Temp("goframe/docs"))
	}
	return filepath.FromSlash(gfile.Abs(filepath.Join(configuredPath, "docs")))
}

// normalizeDocSource validates and returns the custom archive download URL.
// An empty input keeps the default official download address.
func normalizeDocSource(raw string) (string, error) {
	source := strings.TrimSpace(raw)
	if source == "" {
		return "", nil
	}
	parsed, err := url.Parse(source)
	if err != nil {
		return "", gerror.Wrapf(err, "invalid download URL %q", raw)
	}
	if (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return "", gerror.Newf(
			`invalid download URL %q, it must be an absolute http:// or https:// URL`, raw,
		)
	}
	return source, nil
}

// NewDocSetting builds download and cache paths for the resolved selection.
func NewDocSetting(in cDocInput, resolved docResolved) *DocSetting {
	baseDir := docBaseDir(in.Path)
	versionDir := baseDir
	if resolved.Edition != DocEditionFull {
		versionDir = filepath.Join(baseDir, "lite", string(resolved.Language), resolved.Version)
	}
	archiveName := GitName + "-" + resolved.Branch
	zipFile := filepath.Join(versionDir, archiveName+docArchiveSuffix)
	docURL := resolved.Proxy + docArchiveBaseURL + resolved.Branch + docArchiveSuffix
	if resolved.URL != "" {
		docURL = resolved.URL
	}
	return &DocSetting{
		BaseDir:     baseDir,
		VersionDir:  versionDir,
		DocDir:      filepath.Join(versionDir, archiveName),
		DocURL:      docURL,
		DocZipFile:  zipFile,
		DocPartFile: zipFile + docPartSuffix,
		StagingDir:  filepath.Join(versionDir, docStagingPrefix+resolved.Branch),
		Branch:      resolved.Branch,
		Edition:     resolved.Edition,
		Version:     resolved.Version,
	}
}

// DocsReady reports whether the extracted documentation already exists.
func (d *DocSetting) DocsReady() bool {
	return gfile.Exists(filepath.Join(d.DocDir, docIndexFile))
}

// Clean removes the whole documentation cache.
func (d *DocSetting) Clean() error {
	if err := gfile.RemoveAll(d.BaseDir); err != nil {
		return gerror.Wrapf(err, "clean documentation directory %s", d.BaseDir)
	}
	return nil
}

// CleanBranch removes the cache of the current branch only, keeping other
// language and version caches intact.
func (d *DocSetting) CleanBranch() error {
	if d.Edition != DocEditionFull {
		if err := gfile.RemoveAll(d.VersionDir); err != nil {
			return gerror.Wrapf(err, "clean documentation directory %s", d.VersionDir)
		}
		return nil
	}
	if err := d.removeCorruptFiles(); err != nil {
		return err
	}
	return nil
}

// Ensure downloads and extracts the documentation archive. Corrupted archives
// are removed and, in interactive mode, downloaded once more after confirmation.
func (d *DocSetting) Ensure(ctx context.Context, interactive bool) error {
	if err := gfile.Mkdir(d.VersionDir); err != nil {
		return gerror.Wrapf(err, "create documentation directory %s", d.VersionDir)
	}
	if d.DocsReady() {
		mlog.Print("Documentation already exists, no need to download.")
		return nil
	}
	var lastErr error
	for attempt := 1; attempt <= 2; attempt++ {
		if !gfile.Exists(d.DocZipFile) {
			if err := d.downloadArchive(ctx); err != nil {
				return err
			}
		}
		lastErr = d.extractArchive()
		if lastErr == nil {
			return nil
		}
		var corrupted *docArchiveCorruptedError
		if !errors.As(lastErr, &corrupted) {
			return lastErr
		}
		mlog.Print("The downloaded archive seems incomplete or corrupted (possible network interruption).")
		if err := d.removeCorruptFiles(); err != nil {
			return err
		}
		if !interactive {
			return gerror.Wrapf(lastErr, `run "gf doc --update" to download it again`)
		}
		retry, promptErr := promptDocRetryDownload()
		if promptErr != nil {
			return promptErr
		}
		if !retry {
			return lastErr
		}
	}
	return lastErr
}

// downloadArchive downloads the archive to the part file and renames it on
// success, so an interrupted transfer never looks like a complete archive.
func (d *DocSetting) downloadArchive(ctx context.Context) error {
	mlog.Print("Downloading documentation archive:", d.DocURL)
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, d.DocURL, nil)
	if err != nil {
		return gerror.Wrap(err, "create documentation download request")
	}
	request.Header.Set("User-Agent", docMirrorUserAgent)
	response, err := docDownloadHTTPClient.Do(request)
	if err != nil {
		return gerror.Wrapf(err, "download %s", d.DocURL)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return gerror.Newf(
			"download %s failed with HTTP status %s", d.DocURL, response.Status,
		)
	}

	file, err := os.OpenFile(d.DocPartFile, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
	if err != nil {
		return gerror.Wrapf(err, "open documentation file %s", d.DocPartFile)
	}
	progress, err := newDocProgressWriter(response.ContentLength)
	if err != nil {
		if closeErr := file.Close(); closeErr != nil {
			return gerror.Wrap(closeErr, "close documentation file")
		}
		return err
	}
	if _, err = io.Copy(io.MultiWriter(file, progress), response.Body); err != nil {
		if closeErr := file.Close(); closeErr != nil {
			return gerror.Wrap(closeErr, "close documentation file")
		}
		return gerror.Wrapf(err, "write documentation archive %s", d.DocPartFile)
	}
	if err = file.Close(); err != nil {
		return gerror.Wrap(err, "close documentation file")
	}
	if finisher, ok := progress.(interface{ Finish() error }); ok {
		if err = finisher.Finish(); err != nil {
			return gerror.Wrap(err, "finish download progress")
		}
	}
	if err = os.Rename(d.DocPartFile, d.DocZipFile); err != nil {
		return gerror.Wrapf(err, "save documentation archive %s", d.DocZipFile)
	}
	return nil
}

// removeCorruptFiles removes every artifact of an unusable archive.
func (d *DocSetting) removeCorruptFiles() error {
	for _, path := range []string{
		d.DocDir, d.DocZipFile, d.DocPartFile, d.StagingDir,
	} {
		if err := gfile.RemoveAll(path); err != nil {
			return gerror.Wrapf(err, "remove corrupted path %s", path)
		}
	}
	return nil
}

// extractArchive extracts the archive into a staging directory and moves the
// completed documentation directory into place atomically.
func (d *DocSetting) extractArchive() error {
	if err := gfile.RemoveAll(d.StagingDir); err != nil {
		return gerror.Wrapf(err, "clean staging directory %s", d.StagingDir)
	}
	if err := gcompress.UnZipFile(d.DocZipFile, d.StagingDir); err != nil {
		return &docArchiveCorruptedError{
			err: gerror.Wrap(err, "unzip documentation archive"),
		}
	}
	sourceDir := filepath.Join(d.StagingDir, filepath.Base(d.DocDir))
	if !gfile.Exists(filepath.Join(sourceDir, docIndexFile)) {
		// Custom archives may use any top-level directory name, so detect the
		// single documentation root instead of requiring the built-in branch name.
		detected, err := findDocRootDir(d.StagingDir)
		if err != nil {
			return &docArchiveCorruptedError{err: err}
		}
		sourceDir = detected
	}
	if err := gfile.RemoveAll(d.DocDir); err != nil {
		return gerror.Wrapf(err, "clean documentation directory %s", d.DocDir)
	}
	if err := os.Rename(sourceDir, d.DocDir); err != nil {
		return gerror.Wrapf(err, "move documentation directory to %s", d.DocDir)
	}
	if err := gfile.RemoveAll(d.StagingDir); err != nil {
		return gerror.Wrapf(err, "clean staging directory %s", d.StagingDir)
	}
	mlog.Print("Documentation extracted:", d.DocDir)
	return nil
}

// findDocRootDir returns the single top-level directory of a staging directory
// that contains the documentation entry file.
func findDocRootDir(stagingDir string) (string, error) {
	entries, err := gfile.ScanDir(stagingDir, "*", false)
	if err != nil {
		return "", gerror.Wrapf(err, "scan staging directory %s", stagingDir)
	}
	var candidates []string
	for _, entry := range entries {
		if gfile.IsDir(entry) && gfile.Exists(filepath.Join(entry, docIndexFile)) {
			candidates = append(candidates, entry)
		}
	}
	switch len(candidates) {
	case 1:
		return candidates[0], nil
	case 0:
		return "", gerror.Newf("documentation archive does not contain %s", docIndexFile)
	default:
		return "", gerror.Newf(
			"documentation archive contains multiple top-level directories with %s", docIndexFile,
		)
	}
}

// newDocProgressWriter builds a progress bar for interactive terminals and a
// periodic log writer for redirected output.
func newDocProgressWriter(total int64) (io.Writer, error) {
	if !utils.IsInteractiveTerminal(os.Stderr) {
		return newDocLogProgressWriter(os.Stdout, total), nil
	}
	if total <= 0 {
		return progressbar.NewOptions64(
			-1,
			progressbar.OptionSetWriter(os.Stderr),
			progressbar.OptionSpinnerType(14),
			progressbar.OptionShowBytes(true),
			progressbar.OptionShowCount(),
			progressbar.OptionShowIts(),
		), nil
	}
	return progressbar.NewOptions64(
		total,
		progressbar.OptionSetWriter(os.Stderr),
		progressbar.OptionShowBytes(true),
		progressbar.OptionShowCount(),
	), nil
}

// docLogProgressWriter prints download progress periodically for non-TTY output.
type docLogProgressWriter struct {
	// out receives the progress lines.
	out io.Writer
	// total is the expected total bytes, negative when unknown.
	total int64
	// written is the number of bytes written so far.
	written int64
	// lastLog is the timestamp of the last printed line.
	lastLog time.Time
	// lastPercent is the last printed percentage.
	lastPercent int64
}

// newDocLogProgressWriter creates a periodic progress writer.
func newDocLogProgressWriter(out io.Writer, total int64) *docLogProgressWriter {
	return &docLogProgressWriter{
		out:         out,
		total:       total,
		lastLog:     time.Now(),
		lastPercent: -10,
	}
}

// Write records downloaded bytes and prints a progress line every 5 seconds or
// every 10 percent.
func (w *docLogProgressWriter) Write(data []byte) (int, error) {
	w.written += int64(len(data))
	percent := int64(-1)
	shouldLog := time.Since(w.lastLog) >= 5*time.Second
	if w.total > 0 {
		percent = w.written * 100 / w.total
		if percent > 100 {
			percent = 100
		}
		if percent >= w.lastPercent+10 {
			shouldLog = true
		}
	}
	if !shouldLog {
		return len(data), nil
	}
	w.lastLog = time.Now()
	var line string
	if percent >= 0 {
		w.lastPercent = percent
		line = fmt.Sprintf(
			"Downloading ... %d%% (%s / %s)",
			percent, formatDocBytes(w.written), formatDocBytes(w.total),
		)
	} else {
		line = fmt.Sprintf("Downloading ... %s", formatDocBytes(w.written))
	}
	if _, err := fmt.Fprintln(w.out, line); err != nil {
		// Progress output failures, such as a closed stdout from `gf doc | head`,
		// must not abort an otherwise healthy archive download.
		return len(data), nil
	}
	return len(data), nil
}

// formatDocBytes formats a byte count using binary units.
func formatDocBytes(size int64) string {
	const unit = int64(1024)
	if size < unit {
		return fmt.Sprintf("%d B", size)
	}
	divisor, exponent := unit, 0
	for value := size / unit; value >= unit; value /= unit {
		divisor *= unit
		exponent++
	}
	return fmt.Sprintf("%.1f %cB", float64(size)/float64(divisor), "KMGTPE"[exponent])
}
