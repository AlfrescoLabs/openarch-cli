## openarch mcp

Run an MCP server that exposes the commands as tools

### Synopsis

Run a Model Context Protocol (MCP) server, so that an AI agent can install
and operate OpenArch with the same commands as the CLI.

The server runs on stdin and stdout. With --listen it serves Streamable HTTP
on host:port instead, at the path /mcp, for remote agents or several
clients. A port alone means 127.0.0.1, so --listen 8765 is 127.0.0.1:8765.
It prints its URL, then runs until it is stopped. HTTP is stateless (MCP
2026-07-28): every request stands alone, with no session. Clients on older
protocol versions work too.

Every HTTP request needs the header "Authorization: Bearer <token>";
'openarch mcp token' prints the token. --no-auth turns the token off. On an
address that is not loopback, --no-auth also needs --allow-remote-no-auth.

--tls serves HTTPS, with the same modes as init. self-signed keeps its
certificate in the CLI config folder, and the start result names the file
that clients must trust. custom takes --cert and --key. The certificate is
for --server-name, by default the --listen host (localhost for all
interfaces).

Each tool runs one command with --output json and returns its JSON result.
A failed command gives an error result with its exit code. Command progress
becomes MCP progress notifications, and logs go to stderr.

--dir and --context pin the server to one workspace or connection; the
default is the current folder. Tools never take passwords, and no tool
returns one.

Tools that stop services or delete data (down, clean, restore, secrets
rotate, users delete, config delete) exist only with --allow-destructive.

--read-only keeps only the tools that read (doctor, status, logs, api_ping,
query, documents_get, documents_list, users_list, config_list,
config_whoami, version), for agents that only search or check.

A context with its own user, such as the demo contexts, gets only the tools
that read through the OpenArch API as that user, with or without
--read-only: api_ping, query, documents_get, documents_list, config_whoami
and version. OpenArch checks what that user may read. The tools that read
the workspace or the machine (doctor, status, logs, users_list,
config_list), the tools that read local files (documents_create,
documents_update, documents_upload) and the tools that install or operate
the stack are not offered.

The init tool always keeps the secure defaults. Its options that can turn
security off (default-users, insecure-backends, bind-ip, expose, tls, cert,
key, from) exist only with --allow-insecure.

A tool result longer than --max-result-bytes is cut, with a note that names
the parameters for a smaller result (tail, limit, offset).

```
openarch mcp [flags]
```

### Examples

```
  openarch mcp --dir my-openarch
  openarch mcp --dir my-openarch --allow-destructive
  openarch mcp --context alice --read-only
  claude mcp add openarch -- openarch mcp --dir /path/to/my-openarch
  openarch mcp --dir my-openarch --listen 8765
  claude mcp add --transport http openarch http://127.0.0.1:8765/mcp --header "Authorization: Bearer $(openarch mcp token)"
  openarch mcp --dir my-openarch --listen 0.0.0.0:8765 --tls self-signed --server-name openarch.local
```

### Options

```
      --allow-destructive[=true|false]      add the tools that stop services or delete data
      --allow-insecure[=true|false]         let the init tool take the options that turn security off
      --allow-remote-no-auth[=true|false]   allow --no-auth on an address that is not loopback
      --cert string                         PEM certificate file for --tls custom
  -h, --help[=true|false]                   help for mcp
      --key string                          PEM private key file for --tls custom
      --listen string                       serve Streamable HTTP on host:port instead of stdio; a port alone means 127.0.0.1
      --max-result-bytes int                cut longer tool results, for models with a small context; 0: no limit (default 16384)
      --no-auth[=true|false]                serve HTTP without the bearer token
      --read-only[=true|false]              keep only the tools that read
      --server-name string                  host name of the certificate (default: the --listen host)
      --tls string                          HTTPS mode: none, self-signed, custom (default "none")
      --tls-key-exchange string             TLS key exchange with HTTPS: hybrid, pq-only, classical (default hybrid)
```

### Options inherited from parent commands

```
      --context string                 connection context to use
      --dir string                     workspace directory (default: current directory)
      --no-color[=true|false]          disable colors (env NO_COLOR)
      --non-interactive[=true|false]   never prompt; fail when a value is missing
  -o, --output string                  output format: text or json (env OPENARCH_OUTPUT) (default "text")
  -v, --verbose[=true|false]           print debug logs to stderr
```

### SEE ALSO

* [openarch](openarch.md)	 - CLI for OpenArch: install and operate Hyland OpenArch
* [openarch mcp token](openarch_mcp_token.md)	 - Print the bearer token of 'openarch mcp --listen'

