package adapters

import (
	"database/sql"
	"fmt"

	_ "github.com/ibmdb/go_ibm_db"

	"github.com/kndndrj/nvim-dbee/dbee/core"
	"github.com/kndndrj/nvim-dbee/dbee/core/builders"
)

// Register client
func init() {
	db2 := &DB2{}
	register(db2, "db2", "ibm_db2")
}

var _ core.Adapter = (*DB2)(nil)

type DB2 struct{}

func (d *DB2) Connect(url string) (core.Driver, error) {
	// Parse and validate the connection URL
	// DB2 connection string:
	// "DATABASE=dbname;HOSTNAME=hostname;PORT=50000;PROTOCOL=TCPIP;UID=username;PWD=password;"
	
	db, err := sql.Open("go_ibm_db", url)
	if err != nil {
		return nil, fmt.Errorf("failed to open DB2 connection: %w", err)
	}

	// Test the connection
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, fmt.Errorf("failed to ping DB2 database: %w", err)
	}

	client := builders.NewClient(db)
	return &db2Driver{
		c: client,
	}, nil
}

func (*DB2) GetHelpers(opts *core.TableOptions) map[string]string {
	schema := "CURRENT SCHEMA"
	if opts != nil && opts.Schema != "" {
		schema = fmt.Sprintf("'%s'", opts.Schema)
	}

	table := "table_name"
	if opts != nil && opts.Table != "" {
		table = fmt.Sprintf("'%s'", opts.Table)
	}

	return map[string]string{
		"List":               "SELECT * FROM SYSCAT.TABLES WHERE TABSCHEMA = " + schema,
		"Columns":            "SELECT COLNAME, TYPENAME, LENGTH, SCALE, NULLS FROM SYSCAT.COLUMNS WHERE TABSCHEMA = " + schema + " AND TABNAME = " + table,
		"Indexes":            "SELECT INDNAME, COLNAMES, UNIQUERULE FROM SYSCAT.INDEXES WHERE TABSCHEMA = " + schema + " AND TABNAME = " + table,
		"Primary Keys":       "SELECT COLNAME FROM SYSCAT.KEYCOLUSE WHERE TABSCHEMA = " + schema + " AND TABNAME = " + table,
		"Foreign Keys":       "SELECT CONSTNAME, FK_COLNAMES, REFTABSCHEMA, REFTABNAME FROM SYSCAT.REFERENCES WHERE TABSCHEMA = " + schema + " AND TABNAME = " + table,
		"Describe":           "DESCRIBE TABLE " + schema + "." + table,
		"Show Create Table": "SELECT DDL FROM TABLE(SYSPROC.DB2LOOK_GENERATE_DDL('" + schema + "', '" + table + "'))",
	}
}
