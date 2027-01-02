package gbase8s

import (
	"context"
	"strconv"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
)

// DoFilter converts positional binds after GoFrame has expanded slice and Raw arguments.
func (d *Driver) DoFilter(_ context.Context, _ gdb.Link, query string, args []any) (string, []any, error) {
	query, count, err := rewriteBindings(query)
	if err != nil {
		return "", nil, err
	}
	if count > 0 && count != len(args) {
		return "", nil, gerror.NewCode(gcode.CodeInvalidParameter, "gbase8s SQL placeholder count does not match its arguments")
	}
	return query, args, nil
}

// DoPrepare applies the same bind syntax to explicit statements, which bypass DoFilter.
func (d *Driver) DoPrepare(ctx context.Context, link gdb.Link, query string) (*gdb.Stmt, error) {
	query, _, err := rewriteBindings(query)
	if err != nil {
		return nil, err
	}
	return d.Core.DoPrepare(ctx, link, query)
}

// FormatSqlWithArgs renders GCI positional binds for diagnostics without changing literals or comments.
func (d *Driver) FormatSqlWithArgs(query string, args []any) string {
	var (
		out  strings.Builder
		last int
		arg  int
	)
	for i := 0; i < len(query) && arg < len(args); {
		end, err := quotedOrCommentEnd(query, i)
		if err != nil {
			return query
		}
		if end > i {
			i = end
			continue
		}
		if end = positionalBindEnd(query, i); end > i {
			out.WriteString(query[last:i])
			out.WriteString(gdb.FormatSqlWithArgs("?", args[arg:arg+1]))
			last, i = end, end
			arg++
			continue
		}
		i++
	}
	if last == 0 {
		return query
	}
	out.WriteString(query[last:])
	return out.String()
}

// positionalBindEnd returns start for a non-bind, including the colon in database:table.
func positionalBindEnd(query string, start int) int {
	if !startsNativeBind(query, start) || query[start+1] < '0' || query[start+1] > '9' {
		return start
	}
	end := start + 2
	for end < len(query) && query[end] >= '0' && query[end] <= '9' {
		end++
	}
	if end < len(query) && bindWord(query[end]) {
		return start
	}
	return end
}

// startsNativeBind distinguishes a bind colon from identifier and cast syntax.
func startsNativeBind(query string, i int) bool {
	return query[i] == ':' && i+1 < len(query) && bindWord(query[i+1]) &&
		(i == 0 || !bindWord(query[i-1]) && !strings.ContainsRune("`\":", rune(query[i-1])))
}

// rewriteBindings rewrites only unquoted parameter markers and rejects ambiguous mixed binding.
func rewriteBindings(query string) (string, int, error) {
	var (
		out    strings.Builder
		count  int
		native bool
	)
	out.Grow(len(query))
	for i := 0; i < len(query); {
		end, err := quotedOrCommentEnd(query, i)
		if err != nil {
			return "", 0, err
		}
		switch {
		case end > i:
			out.WriteString(query[i:end])
			i = end
		case query[i] == '?':
			count++
			out.WriteByte(':')
			out.WriteString(strconv.Itoa(count))
			i++
		default:
			if startsNativeBind(query, i) {
				native = true
			}
			out.WriteByte(query[i])
			i++
		}
	}
	if native && count > 0 {
		return "", 0, gerror.NewCode(gcode.CodeInvalidParameter, "gbase8s SQL cannot mix question marks and native bind parameters")
	}
	return out.String(), count, nil
}

// quotedOrCommentEnd returns the first byte after a quote or comment, or start for plain SQL.
func quotedOrCommentEnd(query string, start int) (int, error) {
	c := query[start]
	switch {
	case c == '\'' || c == '"' || c == '`':
		for i := start + 1; i < len(query); i++ {
			switch {
			case query[i] == '\\' && c != '`':
				i++
			case query[i] == c:
				if i+1 == len(query) || query[i+1] != c {
					return i + 1, nil
				}
				i++
			}
		}
		return start, gerror.NewCode(gcode.CodeInvalidParameter, "gbase8s SQL contains an unterminated quote")
	case c == '#' || startsDashComment(query[start:]):
		if i := strings.IndexAny(query[start:], "\n\r"); i >= 0 {
			return start + i + 1, nil
		}
		return len(query), nil
	case strings.HasPrefix(query[start:], "/*"):
		if i := strings.Index(query[start+2:], "*/"); i >= 0 {
			return start + i + 4, nil
		}
		return start, gerror.NewCode(gcode.CodeInvalidParameter, "gbase8s SQL contains an unterminated comment")
	}
	return start, nil
}

// startsDashComment distinguishes a MySQL-mode comment from consecutive minus operators.
func startsDashComment(text string) bool {
	return strings.HasPrefix(text, "--") && (len(text) == 2 || text[2] <= ' ' || text[2] == 0x7f)
}

// bindWord reports whether c can belong to a bind name or an unquoted identifier.
func bindWord(c byte) bool {
	return c >= 0x80 || c == '_' || c == '$' || c >= '0' && c <= '9' ||
		c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}
