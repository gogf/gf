//go:build !unix

// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// This file publishes session file snapshots where os.Rename cannot replace an open file.

package gsession

import (
	"context"
	"os"
	"sync"

	"github.com/gogf/gf/v2/encoding/gbinary"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/internal/intlog"
	"github.com/gogf/gf/v2/os/gfile"
	"github.com/gogf/gf/v2/os/gtime"
)

// storageFileMu keeps readers from observing a truncated file across all file storages.
var storageFileMu sync.RWMutex

// setSessionFile writes the timestamp and payload in one call under the write lock.
func (*StorageFile) setSessionFile(ctx context.Context, path string, content []byte) error {
	buf := make([]byte, 8+len(content))
	copy(buf[:8], gbinary.EncodeInt64(gtime.TimestampMilli()))
	copy(buf[8:], content)

	storageFileMu.Lock()
	defer storageFileMu.Unlock()

	file, err := gfile.OpenWithFlagPerm(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, os.ModePerm)
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := file.Close(); closeErr != nil {
			intlog.Errorf(ctx, `close session file "%s" failed: %+v`, path, closeErr)
		}
	}()
	if _, err = file.Write(buf); err != nil {
		return gerror.Wrapf(err, `write data failed to file "%s"`, path)
	}
	return nil
}

// readSessionBytes reads the session file under the read lock.
func (*StorageFile) readSessionBytes(path string) []byte {
	storageFileMu.RLock()
	defer storageFileMu.RUnlock()
	return gfile.GetBytes(path)
}
