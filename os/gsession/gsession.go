// Copyright GoFrame Author(https://goframe.org). All Rights Reserved.
//
// This Source Code Form is subject to the terms of the MIT License.
// If a copy of the MIT was not distributed with this file,
// You can obtain one at https://github.com/gogf/gf.

// Package gsession implements manager and storage features for sessions.
package gsession

import (
	"crypto/rand"
	"encoding/hex"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
)

const (
	// sessionIdRandomByteLength is the number of cryptographically random bytes
	// used to generate a 32-character hex-encoded session id (128 bits of entropy).
	sessionIdRandomByteLength = 16
)

var (
	// ErrorDisabled is used for marking certain interface function not used.
	ErrorDisabled = gerror.NewWithOption(gerror.Option{
		Text: "this feature is disabled in this storage",
		Code: gcode.CodeNotSupported,
	})
)

// NewSessionId creates and returns a new cryptographically random session id string,
// which is in 32 bytes.
func NewSessionId() string {
	b := make([]byte, sessionIdRandomByteLength)
	if _, err := rand.Read(b); err != nil {
		panic(gerror.Wrap(err, `crypto/rand.Read failed when generating session id`))
	}
	return hex.EncodeToString(b)
}
