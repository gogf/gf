package gbase8s

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
)

const driverName = "gbase8s"

// Driver adapts GoFrame's SQL and metadata operations to GBase 8s.
type Driver struct {
	*gdb.Core
}

func init() {
	if err := gdb.Register(driverName, New()); err != nil {
		panic(err)
	}
}

// New returns a GoFrame driver factory.
func New() gdb.Driver {
	return &Driver{}
}

// New attaches the driver to GoFrame's connection and ORM core.
func (d *Driver) New(core *gdb.Core, _ *gdb.ConfigNode) (gdb.DB, error) {
	return &Driver{Core: core}, nil
}

// GetChars returns identifier delimiters for the MySQL compatibility mode.
func (d *Driver) GetChars() (string, string) {
	return "`", "`"
}

// UseWriteSchemaForMetadata keeps catalog lookups on the database selected by Model.Schema.
func (d *Driver) UseWriteSchemaForMetadata() bool {
	return true
}

// FoldIdentifier matches the lowercase names stored in the native catalog.
func (d *Driver) FoldIdentifier(name string) string {
	return strings.ToLower(name)
}

// DoInsert executes plain batches and single-row MERGE with an explicit conflict target.
func (d *Driver) DoInsert(ctx context.Context, link gdb.Link, table string, list gdb.List, option gdb.DoInsertOption) (sql.Result, error) {
	if err := d.validateCatalogDatabase(ctx, d.GetSchema()); err != nil {
		return nil, err
	}
	switch option.InsertOption {
	case gdb.InsertOptionSave, gdb.InsertOptionIgnore:
		return d.mergeConflictRow(ctx, link, table, list, option)
	case gdb.InsertOptionDefault:
	default:
		return nil, gerror.NewCode(gcode.CodeNotSupported, "gbase8s does not support this insert option")
	}
	if option.ReturnGeneratedID {
		return d.insertGeneratedKey(ctx, link, table, list)
	}
	if len(list) <= 1 {
		return d.Core.DoInsert(ctx, link, table, list, option)
	}
	for _, row := range list {
		if len(row) == 0 {
			return nil, gerror.NewCode(gcode.CodeInvalidParameter, "gbase8s insert batch contains an empty row")
		}
	}
	// Passing mixed column sets to Core would group and reorder nonconsecutive rows.
	batch := new(gdb.SqlResult)
	for start := 0; start < len(list); {
		end := start + 1
		for end < len(list) && sameInsertColumns(list[start], list[end]) {
			end++
		}
		result, err := d.Core.DoInsert(ctx, link, table, list[start:end], option)
		if result == nil {
			if batch.Result != nil {
				return batch, err
			}
			return nil, err
		}
		affected, affectedErr := result.RowsAffected()
		if affectedErr != nil {
			if err == nil {
				err = affectedErr
			}
			if batch.Result != nil {
				return batch, err
			}
			return result, err
		}
		batch.Result = result
		batch.Affected += affected
		if err != nil {
			return batch, err
		}
		start = end
	}
	return batch, nil
}

// sameInsertColumns distinguishes a missing value from an explicitly bound NULL.
func sameInsertColumns(first, next gdb.Map) bool {
	if len(first) != len(next) {
		return false
	}
	for column := range first {
		if _, ok := next[column]; !ok {
			return false
		}
	}
	return true
}

// mergeIdentifier limits conflict writes to names with unambiguous catalog and SQL spelling.
var mergeIdentifier = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// mergeConflictRow applies conflict handling only to an explicitly selected primary key.
func (d *Driver) mergeConflictRow(ctx context.Context, link gdb.Link, table string, list gdb.List, option gdb.DoInsertOption) (sql.Result, error) {
	if len(list) != 1 || len(option.OnConflict) == 0 || option.OnDuplicateStr != "" {
		return nil, gerror.NewCode(gcode.CodeNotSupported, "gbase8s conflict writes require one row, an explicit OnConflict primary key, and no raw duplicate clause")
	}
	qualifier, name, err := catalogTableName(d.QuotePrefixTableName(table))
	if err != nil || qualifier != "" || !mergeIdentifier.MatchString(name) {
		return nil, gerror.NewCode(gcode.CodeNotSupported, "gbase8s conflict writes require an unqualified table name")
	}
	values := make(gdb.Map, len(list[0]))
	for column, input := range list[0] {
		value, err := scalarInsertValue(column, input)
		if err != nil {
			return nil, err
		}
		folded := d.FoldIdentifier(column)
		if _, exists := values[folded]; exists {
			return nil, gerror.NewCode(gcode.CodeInvalidParameter, "gbase8s conflict writes require distinct input columns")
		}
		values[folded] = value
	}
	option, err = d.normalizeConflictColumns(option, values)
	if err != nil {
		return nil, err
	}
	name = d.FoldIdentifier(name)
	owner, err := d.mergePrimaryKey(ctx, link, name, option.OnConflict, values)
	if err != nil {
		return nil, err
	}
	target := d.QuoteWord(owner) + "." + d.QuoteWord(name)
	query, args := d.formatMerge(target, slices.Sorted(maps.Keys(values)), values, option)
	return d.DoExec(ctx, link, query, args...)
}

// normalizeConflictColumns resolves operation options by the same folding as the input columns.
func (d *Driver) normalizeConflictColumns(option gdb.DoInsertOption, values gdb.Map) (gdb.DoInsertOption, error) {
	option.OnConflict = slices.Clone(option.OnConflict)
	for i, column := range option.OnConflict {
		option.OnConflict[i] = d.FoldIdentifier(column)
	}
	if option.OnDuplicateMap == nil {
		return option, nil
	}
	assignments := make(gdb.Map, len(option.OnDuplicateMap))
	for column, source := range option.OnDuplicateMap {
		folded := d.FoldIdentifier(column)
		if name, ok := source.(string); !ok || d.FoldIdentifier(name) != folded {
			return option, gerror.NewCode(gcode.CodeNotSupported, "gbase8s duplicate assignments must select input columns by name")
		}
		if _, ok := values[folded]; !ok {
			return option, gerror.NewCode(gcode.CodeInvalidParameter, "gbase8s duplicate assignments must select columns present in the input")
		}
		assignments[folded] = folded
	}
	option.OnDuplicateMap = assignments
	return option, nil
}

// scalarInsertValue keeps a generated SQL placeholder bound to a single scalar value.
func scalarInsertValue(column string, value any) (driver.Value, error) {
	if !mergeIdentifier.MatchString(column) {
		return nil, gerror.NewCode(gcode.CodeNotSupported, "gbase8s requires simple column names for this insert operation")
	}
	switch value.(type) {
	case gdb.Raw, *gdb.Raw:
		return nil, gerror.NewCode(gcode.CodeNotSupported, "gbase8s does not support raw SQL values for this insert operation")
	}
	return driver.DefaultParameterConverter.ConvertValue(value)
}

// mergePrimaryKey checks the enabled primary key on the write link, bypassing the metadata cache.
func (d *Driver) mergePrimaryKey(ctx context.Context, link gdb.Link, table string, target []string, values gdb.Map) (string, error) {
	keys := make(map[string]struct{}, len(target))
	for _, column := range target {
		if _, exists := keys[column]; exists || values[column] == nil {
			return "", gerror.NewCode(gcode.CodeInvalidParameter, "gbase8s OnConflict requires distinct columns with non-NULL values")
		}
		keys[column] = struct{}{}
	}
	rows, err := d.DoQueryForMetadata(ctx, link, mergePrimaryKeyQuery, table)
	if err != nil {
		return "", err
	}
	for _, row := range rows {
		column := d.FoldIdentifier(catalogValue(row, "column_name").String())
		if _, ok := keys[column]; !ok {
			return "", gerror.NewCode(gcode.CodeNotSupported, "gbase8s OnConflict must match the full enabled primary key")
		}
		delete(keys, column)
	}
	if len(keys) != 0 {
		return "", gerror.NewCode(gcode.CodeNotSupported, "gbase8s OnConflict must match the full enabled primary key")
	}
	owner := catalogValue(rows[0], "table_owner").String()
	if !mergeIdentifier.MatchString(owner) {
		return "", gerror.NewCode(gcode.CodeNotSupported, "gbase8s conflict writes require a simple owner name")
	}
	return owner, nil
}

// formatMerge binds each input once and leaves omitted and primary-key fields unchanged on a match.
func (d *Driver) formatMerge(table string, columns []string, values gdb.Map, option gdb.DoInsertOption) (string, []any) {
	var (
		quoted      = make([]string, 0, len(columns))
		projection  = make([]string, 0, len(columns))
		source      = make([]string, 0, len(columns))
		args        = make([]any, 0, len(columns))
		predicates  = make([]string, 0, len(option.OnConflict))
		assignments []string
	)
	for _, column := range columns {
		name := d.QuoteWord(column)
		quoted = append(quoted, name)
		projection = append(projection, "? AS "+name)
		source = append(source, "s."+name)
		args = append(args, values[column])
		_, selected := option.OnDuplicateMap[column]
		if option.OnDuplicateMap == nil {
			selected = !d.IsSoftCreatedFieldName(column)
		}
		if option.InsertOption == gdb.InsertOptionSave && selected && !slices.Contains(option.OnConflict, column) {
			assignments = append(assignments, name+" = s."+name)
		}
	}
	for _, column := range option.OnConflict {
		name := d.QuoteWord(column)
		predicates = append(predicates, "d."+name+" = s."+name)
	}
	query := "MERGE INTO " + table + " d USING (SELECT " + strings.Join(projection, ",") +
		" FROM systables WHERE tabid = 1) s ON " + strings.Join(predicates, " AND ")
	if len(assignments) > 0 {
		query += " WHEN MATCHED THEN UPDATE SET " + strings.Join(assignments, ",")
	}
	return query + " WHEN NOT MATCHED THEN INSERT (" + strings.Join(quoted, ",") +
		") VALUES (" + strings.Join(source, ",") + ")", args
}

// generatedKeyQuery reads session state while the same connection is still reserved.
const generatedKeyQuery = `SELECT CAST(LAST_INSERT_ID() AS VARCHAR(32)) AS generated_key FROM systables WHERE tabid = 1`

// generatedKeyResult keeps the affected-row count and the ID read on the write connection.
type generatedKeyResult struct {
	sql.Result
	id int64
}

// LastInsertId returns the generated serial ID captured during the insert.
func (r generatedKeyResult) LastInsertId() (int64, error) { return r.id, nil }

// reservedLink represents a connection pinned for a single insert and its key read.
type reservedLink struct{ *sql.Conn }

// IsOnMaster reports that this connection came from the model's write link.
func (reservedLink) IsOnMaster() bool { return true }

// IsTransaction reports that the reserved connection is outside a caller transaction.
func (reservedLink) IsTransaction() bool { return false }

// insertGeneratedKey keeps catalog resolution, execution and key retrieval on the same session.
func (d *Driver) insertGeneratedKey(ctx context.Context, link gdb.Link, table string, list gdb.List) (result sql.Result, err error) {
	if len(list) != 1 || len(list[0]) == 0 {
		return nil, gerror.NewCode(gcode.CodeNotSupported, "gbase8s InsertAndGetId requires one row with data")
	}
	qualifier, name, err := catalogTableName(d.QuotePrefixTableName(table))
	if err != nil || qualifier != "" || !mergeIdentifier.MatchString(name) {
		return nil, gerror.NewCode(gcode.CodeNotSupported, "gbase8s InsertAndGetId requires an unqualified table name")
	}
	if !link.IsTransaction() {
		if tx := gdb.TXFromCtx(ctx, d.GetGroup()); tx != nil {
			return d.insertAndReadKey(ctx, tx, strings.ToLower(name), list[0])
		}
		pool, ok := link.(interface {
			Conn(context.Context) (*sql.Conn, error)
		})
		if !ok {
			return nil, gerror.NewCode(gcode.CodeNotSupported, "gbase8s cannot reserve the write connection")
		}
		conn, connErr := pool.Conn(ctx)
		if connErr != nil {
			return nil, connErr
		}
		defer func() {
			if closeErr := conn.Close(); closeErr != nil && err == nil {
				err = closeErr
			}
		}()
		link = reservedLink{conn}
	}
	return d.insertAndReadKey(ctx, link, strings.ToLower(name), list[0])
}

// insertAndReadKey reads the generated key immediately after a one-row plain insert.
func (d *Driver) insertAndReadKey(ctx context.Context, link gdb.Link, table string, row gdb.Map) (sql.Result, error) {
	keyFields, err := d.DoQueryForMetadata(ctx, link, generatedKeyFieldsQuery, table)
	if err != nil {
		return nil, err
	}
	if len(keyFields) != 1 || catalogValue(keyFields[0], "is_primary").Int() != 1 {
		return nil, gerror.NewCode(gcode.CodeNotSupported, "gbase8s InsertAndGetId requires one serial column in the primary key and no table triggers")
	}
	owner := catalogValue(keyFields[0], "table_owner").String()
	if !mergeIdentifier.MatchString(owner) {
		return nil, gerror.NewCode(gcode.CodeNotSupported, "gbase8s InsertAndGetId requires a simple owner name")
	}
	keyColumn := catalogValue(keyFields[0], "column_name").String()
	columns, args, err := d.generatedInsertValues(row, keyColumn)
	if err != nil {
		return nil, err
	}
	placeholders := strings.Repeat("?,", len(columns)-1) + "?"
	query := "INSERT INTO " + d.QuoteWord(owner) + "." + d.QuoteWord(table) +
		"(" + strings.Join(columns, ",") + ") VALUES(" + placeholders + ")"
	result, err := d.DoExec(ctx, link, query, args...)
	if err != nil || d.GetDryRun() || gdb.IsSQLPreview(ctx) {
		return result, err
	}
	keys, err := d.DoQuery(ctx, link, generatedKeyQuery)
	if err != nil {
		return result, gerror.Wrap(err, "gbase8s insert executed but its generated key could not be read")
	}
	if len(keys) == 1 {
		id, err := strconv.ParseInt(catalogValue(keys[0], "generated_key").String(), 10, 64)
		if err == nil && id != 0 {
			return generatedKeyResult{Result: result, id: id}, nil
		}
	}
	return result, gerror.NewCode(gcode.CodeDbOperationError, "gbase8s insert executed but did not return a valid generated key")
}

// generatedInsertValues quotes the model columns and requires the server to generate the serial value.
func (d *Driver) generatedInsertValues(row gdb.Map, keyColumn string) ([]string, []any, error) {
	columns := slices.Sorted(maps.Keys(row))
	args := make([]any, 0, len(columns))
	for i, column := range columns {
		if strings.EqualFold(column, keyColumn) {
			return nil, nil, gerror.NewCode(gcode.CodeNotSupported, "gbase8s InsertAndGetId requires the serial column to be omitted")
		}
		value, err := scalarInsertValue(column, row[column])
		if err != nil {
			return nil, nil, err
		}
		args = append(args, value)
		columns[i] = d.QuoteWord(column)
	}
	return columns, args, nil
}

// TransactionWithOptions validates GCI restrictions even when GoFrame reuses an existing transaction.
func (d *Driver) TransactionWithOptions(ctx context.Context, opts gdb.TxOptions, f func(context.Context, gdb.TX) error) error {
	if err := validateTransactionOptions(opts.Isolation, opts.ReadOnly); err != nil {
		return err
	}
	return d.Core.TransactionWithOptions(ctx, opts, f)
}

// validateTransactionOptions rejects settings that go-gci ignores.
func validateTransactionOptions(isolation sql.IsolationLevel, readOnly bool) error {
	if isolation != sql.LevelDefault || readOnly {
		return gerror.NewCode(gcode.CodeNotSupported, "gbase8s only supports default writable transactions")
	}
	return nil
}

// DoCommit validates new transactions and masks the native ROWID in execution results.
func (d *Driver) DoCommit(ctx context.Context, in gdb.DoCommitInput) (gdb.DoCommitOutput, error) {
	if in.Type == gdb.SqlTypeBegin {
		if err := validateTransactionOptions(in.TxOptions.Isolation, in.TxOptions.ReadOnly); err != nil {
			return gdb.DoCommitOutput{}, err
		}
	}
	out, err := d.Core.DoCommit(ctx, in)
	if out.Result != nil {
		result := executionResult{Result: out.Result}
		out.Result = result
		out.RawResult = result
	}
	return out, err
}

// executionResult preserves RowsAffected without exposing the native ROWID.
type executionResult struct {
	sql.Result
}

// LastInsertId reports that the adapter cannot return a generated key.
func (executionResult) LastInsertId() (int64, error) {
	return 0, gerror.NewCode(gcode.CodeNotSupported, "gbase8s cannot return a generated key; the statement may already have executed")
}
