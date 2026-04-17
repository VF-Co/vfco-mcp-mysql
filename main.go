package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	_ "github.com/go-sql-driver/mysql"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

const version = "1.0.0"

var db *sql.DB

func main() {
	host := os.Getenv("MYSQL_HOST")
	port := os.Getenv("MYSQL_PORT")
	user := os.Getenv("MYSQL_USER")
	pass := os.Getenv("MYSQL_PASSWORD")
	dbName := os.Getenv("MYSQL_DATABASE")

	if host == "" || user == "" || pass == "" {
		fmt.Fprintln(os.Stderr, "MYSQL_HOST, MYSQL_USER, and MYSQL_PASSWORD must be set")
		os.Exit(1)
	}
	if port == "" {
		port = "3306"
	}

	dsn := fmt.Sprintf("%s:%s@tcp(%s:%s)/", user, pass, host, port)
	if dbName != "" {
		dsn = fmt.Sprintf("%s:%s@tcp(%s:%s)/%s", user, pass, host, port, dbName)
	}
	dsn += "?parseTime=true&timeout=10s&readTimeout=30s&writeTimeout=30s"

	var err error
	db, err = sql.Open("mysql", dsn)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to open MySQL connection: %v\n", err)
		os.Exit(1)
	}
	defer db.Close()

	db.SetMaxOpenConns(5)
	db.SetMaxIdleConns(2)
	db.SetConnMaxLifetime(5 * time.Minute)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "MySQL ping failed: %v\n", err)
		os.Exit(1)
	}

	serverName := os.Getenv("MCP_SERVER_NAME")
	if serverName == "" {
		serverName = "mysql"
	}

	s := server.NewMCPServer(
		serverName,
		version,
		server.WithToolCapabilities(false),
	)

	registerTools(s)

	if err := server.ServeStdio(s); err != nil {
		fmt.Fprintf(os.Stderr, "Server error: %v\n", err)
		os.Exit(1)
	}
}

func registerTools(s *server.MCPServer) {
	s.AddTool(mcp.NewTool("mysql_ping",
		mcp.WithDescription("Ping the MySQL server and return connection status"),
	), handlePing)

	s.AddTool(mcp.NewTool("mysql_query",
		mcp.WithDescription("Execute a SQL query (SELECT, SHOW, DESCRIBE, EXPLAIN). Returns rows as JSON. For write operations use mysql_execute."),
		mcp.WithString("sql", mcp.Required(), mcp.Description("SQL query to execute")),
	), handleQuery)

	s.AddTool(mcp.NewTool("mysql_execute",
		mcp.WithDescription("Execute a write SQL statement (INSERT, UPDATE, DELETE, CREATE, ALTER, DROP). Returns affected rows."),
		mcp.WithString("sql", mcp.Required(), mcp.Description("SQL statement to execute")),
	), handleExecute)

	s.AddTool(mcp.NewTool("mysql_list_databases",
		mcp.WithDescription("List all databases on the MySQL server"),
	), handleListDatabases)

	s.AddTool(mcp.NewTool("mysql_list_tables",
		mcp.WithDescription("List all tables in a database"),
		mcp.WithString("database", mcp.Required(), mcp.Description("Database name")),
	), handleListTables)

	s.AddTool(mcp.NewTool("mysql_describe_table",
		mcp.WithDescription("Show column definitions for a table (DESCRIBE)"),
		mcp.WithString("database", mcp.Required(), mcp.Description("Database name")),
		mcp.WithString("table", mcp.Required(), mcp.Description("Table name")),
	), handleDescribeTable)
}

// --- Handlers ---

func handlePing(_ context.Context, _ mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	start := time.Now()
	err := db.Ping()
	latency := time.Since(start)
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("Ping failed: %v", err)), nil
	}

	var version string
	db.QueryRow("SELECT VERSION()").Scan(&version)

	result := map[string]any{
		"status":  "connected",
		"latency": latency.String(),
		"version": version,
	}
	return jsonResult(result)
}

func handleQuery(_ context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	query, err := req.RequireString("sql")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	// Safety: block write operations in the query handler
	upper := strings.ToUpper(strings.TrimSpace(query))
	for _, prefix := range []string{"INSERT", "UPDATE", "DELETE", "DROP", "ALTER", "CREATE", "TRUNCATE", "RENAME"} {
		if strings.HasPrefix(upper, prefix) {
			return mcp.NewToolResultError("Write operations should use mysql_execute, not mysql_query."), nil
		}
	}

	rows, err := db.Query(query)
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("Query failed: %v", err)), nil
	}
	defer rows.Close()

	columns, err := rows.Columns()
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("Failed to get columns: %v", err)), nil
	}

	var results []map[string]any
	for rows.Next() {
		values := make([]any, len(columns))
		valuePtrs := make([]any, len(columns))
		for i := range values {
			valuePtrs[i] = &values[i]
		}
		if err := rows.Scan(valuePtrs...); err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("Row scan error: %v", err)), nil
		}

		row := make(map[string]any)
		for i, col := range columns {
			val := values[i]
			switch v := val.(type) {
			case []byte:
				row[col] = string(v)
			default:
				row[col] = v
			}
		}
		results = append(results, row)
	}
	if err := rows.Err(); err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("Row iteration error: %v", err)), nil
	}

	response := map[string]any{
		"columns":   columns,
		"rows":      results,
		"row_count": len(results),
	}
	return jsonResult(response)
}

func handleExecute(_ context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	stmt, err := req.RequireString("sql")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	result, err := db.Exec(stmt)
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("Execute failed: %v", err)), nil
	}

	affected, _ := result.RowsAffected()
	lastID, _ := result.LastInsertId()

	response := map[string]any{
		"rows_affected":  affected,
		"last_insert_id": lastID,
	}
	return jsonResult(response)
}

func handleListDatabases(_ context.Context, _ mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	rows, err := db.Query("SHOW DATABASES")
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("Failed to list databases: %v", err)), nil
	}
	defer rows.Close()

	var databases []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("Scan error: %v", err)), nil
		}
		databases = append(databases, name)
	}

	return jsonResult(databases)
}

func handleListTables(_ context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	database, err := req.RequireString("database")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	rows, err := db.Query("SHOW TABLES FROM `" + database + "`")
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("Failed to list tables: %v", err)), nil
	}
	defer rows.Close()

	var tables []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("Scan error: %v", err)), nil
		}
		tables = append(tables, name)
	}

	return jsonResult(map[string]any{
		"database": database,
		"tables":   tables,
		"count":    len(tables),
	})
}

func handleDescribeTable(_ context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	database, err := req.RequireString("database")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	table, err := req.RequireString("table")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	rows, err := db.Query("DESCRIBE `" + database + "`.`" + table + "`")
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("Describe failed: %v", err)), nil
	}
	defer rows.Close()

	var columns []map[string]any
	for rows.Next() {
		var field, colType, null, key, extra string
		var defVal sql.NullString
		if err := rows.Scan(&field, &colType, &null, &key, &defVal, &extra); err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("Scan error: %v", err)), nil
		}
		col := map[string]any{
			"field":   field,
			"type":    colType,
			"null":    null,
			"key":     key,
			"default": defVal.String,
			"extra":   extra,
		}
		columns = append(columns, col)
	}

	return jsonResult(map[string]any{
		"database": database,
		"table":    table,
		"columns":  columns,
	})
}

// --- Helpers ---

func jsonResult(v any) (*mcp.CallToolResult, error) {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("JSON marshal error: %v", err)), nil
	}
	return mcp.NewToolResultText(string(b)), nil
}
