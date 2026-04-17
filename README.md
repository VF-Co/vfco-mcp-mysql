# vfco-mcp-mysql

MCP (Model Context Protocol) server for MySQL and MariaDB databases. Runs over stdio transport, compatible with Claude Code, Claude Desktop, and any MCP client.

## Features

- **mysql_ping** — Check connection status, latency, and server version
- **mysql_query** — Execute read queries (SELECT, SHOW, DESCRIBE, EXPLAIN) with JSON output
- **mysql_execute** — Execute write statements (INSERT, UPDATE, DELETE, CREATE, ALTER, DROP) with affected row count
- **mysql_list_databases** — List all databases on the server
- **mysql_list_tables** — List all tables in a database
- **mysql_describe_table** — Show column definitions for a table

The `mysql_query` tool has a safety guard that blocks write operations — those must go through `mysql_execute`.

## Build

```bash
go build -o vfco-mcp-mysql .
```

## Configuration

The server reads connection details from environment variables:

| Variable | Required | Default | Description |
|----------|----------|---------|-------------|
| `MYSQL_HOST` | Yes | — | MySQL server hostname or IP |
| `MYSQL_PORT` | No | `3306` | MySQL server port |
| `MYSQL_USER` | Yes | — | Database username |
| `MYSQL_PASSWORD` | Yes | — | Database password |
| `MYSQL_DATABASE` | No | — | Default database (omit to query across all databases) |
| `MCP_SERVER_NAME` | No | `mysql` | Server name reported to MCP clients |

## Usage with Claude Code

Add to your project's `.mcp.json`:

```json
{
  "mcpServers": {
    "mysql": {
      "command": "/path/to/vfco-mcp-mysql",
      "env": {
        "MYSQL_HOST": "127.0.0.1",
        "MYSQL_PORT": "3306",
        "MYSQL_USER": "root",
        "MYSQL_PASSWORD": "yourpassword",
        "MYSQL_DATABASE": "mydb",
        "MCP_SERVER_NAME": "mysql"
      }
    }
  }
}
```

Restart Claude Code after editing `.mcp.json`. The tools will appear as `mcp__mysql__mysql_query`, etc.

## Usage with Claude Desktop

Add to your Claude Desktop MCP config (`~/Library/Application Support/Claude/claude_desktop_config.json` on macOS):

```json
{
  "mcpServers": {
    "mysql": {
      "command": "/path/to/vfco-mcp-mysql",
      "env": {
        "MYSQL_HOST": "127.0.0.1",
        "MYSQL_USER": "root",
        "MYSQL_PASSWORD": "yourpassword"
      }
    }
  }
}
```

## Tool Reference

### mysql_ping

Ping the server and return connection status.

```
→ { "status": "connected", "latency": "1.234ms", "version": "10.5.16-MariaDB" }
```

### mysql_query

Execute a read-only SQL query. Returns columns, rows as JSON objects, and row count.

```
Parameters: { "sql": "SELECT * FROM users LIMIT 5" }

→ {
    "columns": ["id", "name", "email"],
    "rows": [{ "id": 1, "name": "Alice", "email": "alice@example.com" }],
    "row_count": 1
  }
```

Write operations (INSERT, UPDATE, DELETE, etc.) are blocked — use `mysql_execute` instead.

### mysql_execute

Execute a write SQL statement. Returns rows affected and last insert ID.

```
Parameters: { "sql": "UPDATE users SET status = 'active' WHERE id = 1" }

→ { "rows_affected": 1, "last_insert_id": 0 }
```

### mysql_list_databases

List all databases on the server.

```
→ ["information_schema", "mydb", "mysql", "performance_schema"]
```

### mysql_list_tables

List all tables in a database.

```
Parameters: { "database": "mydb" }

→ { "database": "mydb", "tables": ["users", "orders"], "count": 2 }
```

### mysql_describe_table

Show column definitions for a table.

```
Parameters: { "database": "mydb", "table": "users" }

→ {
    "database": "mydb",
    "table": "users",
    "columns": [
      { "field": "id", "type": "int(11)", "null": "NO", "key": "PRI", "default": "", "extra": "auto_increment" },
      { "field": "name", "type": "varchar(255)", "null": "YES", "key": "", "default": "", "extra": "" }
    ]
  }
```

## Connection Details

- Connection pool: max 5 open, 2 idle connections
- Connection lifetime: 5 minutes
- Timeouts: 10s connect, 30s read/write
- Supports MySQL 5.7+, 8.x, and MariaDB 10.x+

## Dependencies

- [go-sql-driver/mysql](https://github.com/go-sql-driver/mysql) — MySQL driver
- [mcp-go](https://github.com/mark3labs/mcp-go) — MCP protocol SDK

## License

MIT
