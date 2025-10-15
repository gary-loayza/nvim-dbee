package adapters

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/kndndrj/nvim-dbee/dbee/core"
	"github.com/kndndrj/nvim-dbee/dbee/core/builders"
)

var (
	_ core.Driver           = (*db2Driver)(nil)
	_ core.DatabaseSwitcher = (*db2Driver)(nil)
)

type db2Driver struct {
	c              *builders.Client
	currentSchema  string
}

func (d *db2Driver) Query(ctx context.Context, query string) (core.ResultStream, error) {
	return d.c.QueryContext(ctx, query)
}

func (d *db2Driver) Columns(opts *core.TableOptions) ([]*core.Column, error) {
	if opts == nil {
		return nil, fmt.Errorf("table options are required")
	}

	schema := opts.Schema
	if schema == "" {
		schema = d.currentSchema
	}

	query := `
		SELECT 
			COLNAME as column_name,
			TYPENAME as data_type,
			LENGTH as character_maximum_length,
			SCALE as numeric_scale,
			CASE WHEN NULLS = 'Y' THEN 'YES' ELSE 'NO' END as is_nullable
		FROM SYSCAT.COLUMNS 
		WHERE TABSCHEMA = ? AND TABNAME = ?
		ORDER BY COLNO
	`

	rows, err := d.c.QueryContext(context.Background(), query, strings.ToUpper(schema), strings.ToUpper(opts.Table))
	if err != nil {
		return nil, fmt.Errorf("failed to get columns: %w", err)
	}
	defer rows.Next() // Consume the result stream

	var columns []*core.Column
	iter := rows.Iter()
	for iter.HasNext() {
		row, err := iter.Next()
		if err != nil {
			return nil, err
		}

		col := &core.Column{
			Name:     fmt.Sprintf("%v", row[0]),
			Type:     fmt.Sprintf("%v", row[1]),
			Nullable: fmt.Sprintf("%v", row[4]) == "YES",
		}
		columns = append(columns, col)
	}

	return builders.NewStaticResultStream(columns, nil), nil
}

func (d *db2Driver) Structure() ([]*core.Structure, error) {
	query := `
		SELECT 
			TABSCHEMA as schema_name,
			TABNAME as table_name,
			TYPE as table_type
		FROM SYSCAT.TABLES 
		WHERE TABSCHEMA NOT LIKE 'SYS%' 
			AND TABSCHEMA NOT IN ('INFORMATION_SCHEMA', 'SQLJ', 'NULLID')
		ORDER BY TABSCHEMA, TABNAME
	`

	rows, err := d.c.QueryContext(context.Background(), query)
	if err != nil {
		return nil, fmt.Errorf("failed to get structure: %w", err)
	}
	defer rows.Next()

	schemaMap := make(map[string]*core.Structure)
	iter := rows.Iter()
	
	for iter.HasNext() {
		row, err := iter.Next()
		if err != nil {
			return nil, err
		}

		schemaName := fmt.Sprintf("%v", row[0])
		tableName := fmt.Sprintf("%v", row[1])
		tableType := fmt.Sprintf("%v", row[2])

		// Get or create schema structure
		schema, exists := schemaMap[schemaName]
		if !exists {
			schema = &core.Structure{
				Name:     schemaName,
				Type:     core.StructureTypeSchema,
				Children: []*core.Structure{},
			}
			schemaMap[schemaName] = schema
		}

		// Determine structure type based on DB2 table type
		var structType core.StructureType
		switch strings.ToUpper(tableType) {
		case "T":
			structType = core.StructureTypeTable
		case "V":
			structType = core.StructureTypeView
		default:
			structType = core.StructureTypeTable
		}

		// Add table to schema
		table := &core.Structure{
			Name: tableName,
			Type: structType,
		}
		schema.Children = append(schema.Children, table)
	}

	// Convert map to slice
	var structures []*core.Structure
	for _, schema := range schemaMap {
		structures = append(structures, schema)
	}

	return structures, nil
}

func (d *db2Driver) Close() {
	d.c.Close()
}

// Implement DatabaseSwitcher interface for schema switching
func (d *db2Driver) ListDatabases() (current string, available []string, err error) {
	// In DB2, we work with schemas rather than databases
	query := "SELECT SCHEMANAME FROM SYSCAT.SCHEMATA WHERE SCHEMANAME NOT LIKE 'SYS%' ORDER BY SCHEMANAME"
	
	rows, err := d.c.QueryContext(context.Background(), query)
	if err != nil {
		return "", nil, fmt.Errorf("failed to list schemas: %w", err)
	}
	defer rows.Next()

	var schemas []string
	iter := rows.Iter()
	for iter.HasNext() {
		row, err := iter.Next()
		if err != nil {
			return "", nil, err
		}
		schemas = append(schemas, fmt.Sprintf("%v", row[0]))
	}

	// Get current schema
	currentQuery := "VALUES(CURRENT SCHEMA)"
	currentRows, err := d.c.QueryContext(context.Background(), currentQuery)
	if err != nil {
		return "", schemas, nil // Return available schemas even if current fails
	}
	defer currentRows.Next()
	
	currentIter := currentRows.Iter()
	if currentIter.HasNext() {
		row, err := currentIter.Next()
		if err == nil {
			current = fmt.Sprintf("%v", row[0])
			d.currentSchema = current
		}
	}

	return current, schemas, nil
}

func (d *db2Driver) SelectDatabase(schema string) error {
	query := fmt.Sprintf("SET CURRENT SCHEMA = '%s'", schema)
	_, err := d.c.QueryContext(context.Background(), query)
	if err != nil {
		return fmt.Errorf("failed to switch to schema %s: %w", schema, err)
	}
	d.currentSchema = schema
	return nil
}
