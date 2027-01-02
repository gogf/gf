package gbase8s

import (
	"database/sql"
	"net"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
)

const (
	optionServer       = "GBASEDBTSERVER"
	optionProtocol     = "PROTOCOL"
	optionSQLMode      = "sqlmode"
	optionDBLocale     = "DB_LOCALE"
	optionClientLocale = "CLIENT_LOCALE"
	protocolTCP        = "onsoctcp"
	protocolTLS        = "onsocssl"
	sqlModeMySQL       = "mysql"
)

// The native connection string uses ';' and '=' as unescaped parameter delimiters.
var connectionName = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]*$`)

// Open opens the pool without performing network I/O until the first use.
func (d *Driver) Open(config *gdb.ConfigNode) (*sql.DB, error) {
	source, err := connectionSource(config)
	if err != nil {
		return nil, err
	}
	return openNative(source)
}

// connectionSource constructs the URL consumed by go-gci, without retaining it for diagnostics.
func connectionSource(config *gdb.ConfigNode) (string, error) {
	if config.Link != "" {
		return "", gerror.NewCode(gcode.CodeInvalidConfiguration, "gbase8s requires structured connection settings, not Link")
	}
	port, err := strconv.ParseUint(config.Port, 10, 16)
	if err != nil || port == 0 || !connectionName.MatchString(config.Host) || !connectionName.MatchString(config.Name) {
		return "", gerror.NewCode(gcode.CodeInvalidConfiguration, "gbase8s requires a hostname or IPv4 address, a valid port and a database name")
	}
	if config.User == "" || strings.ContainsRune(config.User, 0) || strings.ContainsRune(config.Pass, 0) {
		return "", gerror.NewCode(gcode.CodeInvalidConfiguration, "gbase8s requires a username and does not accept NUL in credentials")
	}
	params, err := connectionOptions(config.Extra)
	if err != nil {
		return "", err
	}
	// go-gci decodes the URL userinfo, then splits and decodes it again as a native DSN.
	uri := url.URL{
		Scheme:   driverName,
		User:     url.UserPassword(escapeCredential(config.User), escapeCredential(config.Pass)),
		Host:     net.JoinHostPort(config.Host, strconv.FormatUint(port, 10)),
		Path:     "/" + config.Name,
		RawQuery: params.Encode(),
	}
	return uri.String(), nil
}

// connectionOptions admits only the connection parameters supported by this adapter.
func connectionOptions(extra string) (url.Values, error) {
	params, err := url.ParseQuery(extra)
	if err != nil {
		return nil, gerror.NewCode(gcode.CodeInvalidConfiguration, "gbase8s Extra must be valid URL query parameters")
	}
	for key, values := range params {
		switch key {
		case optionServer, optionProtocol, optionSQLMode, optionDBLocale, optionClientLocale:
			if len(values) == 1 && connectionName.MatchString(values[0]) {
				continue
			}
		}
		return nil, gerror.NewCode(gcode.CodeInvalidConfiguration, "gbase8s Extra contains an unsupported, repeated or invalid option")
	}
	if params.Get(optionServer) == "" || params.Get(optionSQLMode) != sqlModeMySQL {
		return nil, gerror.NewCode(gcode.CodeInvalidConfiguration, "gbase8s requires GBASEDBTSERVER and explicit sqlmode=mysql")
	}
	if protocol := params.Get(optionProtocol); protocol != protocolTCP && protocol != protocolTLS {
		return nil, gerror.NewCode(gcode.CodeInvalidConfiguration, "gbase8s requires PROTOCOL=onsoctcp or PROTOCOL=onsocssl")
	}
	return params, nil
}

// escapeCredential uses percent escapes for spaces because the native decoder preserves '+'.
func escapeCredential(value string) string {
	return strings.ReplaceAll(url.QueryEscape(value), "+", "%20")
}
