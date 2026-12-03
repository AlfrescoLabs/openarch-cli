package cli

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/AlfrescoLabs/openarch-cli/guides"
	"github.com/AlfrescoLabs/openarch-cli/internal/auth"
	"github.com/AlfrescoLabs/openarch-cli/internal/certs"
	"github.com/AlfrescoLabs/openarch-cli/internal/credstore"
	"github.com/AlfrescoLabs/openarch-cli/internal/localenv"
	"github.com/AlfrescoLabs/openarch-cli/internal/mcpserver"
	"github.com/AlfrescoLabs/openarch-cli/internal/output"
	"github.com/AlfrescoLabs/openarch-cli/internal/version"
	"github.com/AlfrescoLabs/openarch-cli/internal/workspace"
)

// mcpTool names one command that the MCP server exposes.
type mcpTool struct {
	name     string
	title    string
	command  []string
	kind     mcpserver.Kind
	args     []mcpserver.Arg
	defaults map[string]string
	extra    []string
	// note comes before the command help in the tool description.
	note string
	// insecure are the flags that turn a security default off. The tool
	// accepts them only when the server runs with --allow-insecure.
	insecure []string
	// asUser marks the tools that only read through the OpenArch API, as the
	// user of the connection. A context with its own user gets only these.
	// The other tools read the workspace or the machine, where the engine does
	// not check what that user may see. The write tools are left out too:
	// documents_upload and the --file option of documents_create and
	// documents_update read local files, such as .env.local with the admin
	// password, and could store them where the user can read them.
	asUser bool
}

// mcpTools is the list of tools. Commands that need a password as input
// (config set, users add, users set-password) or that change the CLI itself
// (self-update, completion, skill) are not tools. config get is not a tool, because
// it can print secrets.
var mcpTools = []mcpTool{
	{name: "doctor", title: "Check the prerequisites", command: []string{"doctor"}, kind: mcpserver.ReadOnly},
	{name: "status", title: "Show the stack status", command: []string{"status"}, kind: mcpserver.ReadOnly},
	{name: "logs", title: "Show service logs", command: []string{"logs"}, kind: mcpserver.ReadOnly,
		args:     []mcpserver.Arg{{Name: "services", Description: "service names (default: all services)", Variadic: true}},
		defaults: map[string]string{"tail": "200"}},
	{name: "api_ping", title: "Check the OpenArch API", command: []string{"api", "ping"}, kind: mcpserver.ReadOnly, asUser: true},
	{name: "query", title: "Run a query", command: []string{"query"}, kind: mcpserver.ReadOnly, asUser: true, note: mcpQueryNote,
		args: []mcpserver.Arg{{Name: "query", Description: "the query, for example SELECT * FROM SysFolder. Only SELECT * returns documents", Required: true}}},
	{name: "documents_get", title: "Get a document", command: []string{"documents", "get"}, kind: mcpserver.ReadOnly, asUser: true,
		args: []mcpserver.Arg{{Name: "id_or_path", Description: `document id, or path when it starts with "/" (the root is "/")`, Required: true}}},
	{name: "documents_list", title: "List the documents in a folder", command: []string{"documents", "list"}, kind: mcpserver.ReadOnly, asUser: true,
		args: []mcpserver.Arg{{Name: "folder", Description: `folder id, or path starting with "/" (default: the root "/")`}}},
	{name: "users_list", title: "List the users", command: []string{"users", "list"}, kind: mcpserver.ReadOnly},
	{name: "config_list", title: "List the saved contexts", command: []string{"config", "list"}, kind: mcpserver.ReadOnly},
	{name: "config_whoami", title: "Show the connection in use", command: []string{"config", "whoami"}, kind: mcpserver.ReadOnly, asUser: true},
	{name: "version", title: "Show the CLI version", command: []string{"version"}, kind: mcpserver.ReadOnly, asUser: true},

	{name: "init", title: "Create a workspace", command: []string{"init"}, kind: mcpserver.Write, note: mcpSecureDefaults,
		insecure: []string{"default-users", "insecure-backends", "bind-ip", "expose", "tls", "cert", "key", "from"}},
	{name: "render", title: "Write the workspace files again", command: []string{"render"}, kind: mcpserver.Write},
	{name: "up", title: "Start the stack", command: []string{"up"}, kind: mcpserver.Write},
	{name: "smoke_test", title: "Test OpenArch end to end", command: []string{"smoke-test"}, kind: mcpserver.Write},
	{name: "documents_create", title: "Create a document", command: []string{"documents", "create"}, kind: mcpserver.Write},
	{name: "documents_update", title: "Change the properties of a document", command: []string{"documents", "update"}, kind: mcpserver.Write,
		args: []mcpserver.Arg{{Name: "document", Description: "id, or path starting with /", Required: true}}},
	{name: "documents_upload", title: "Upload a file", command: []string{"documents", "upload"}, kind: mcpserver.Write,
		args: []mcpserver.Arg{{Name: "file", Description: "path of a local file; a relative path is relative to the folder where the MCP server runs", Required: true}}},
	{name: "upgrade", title: "Change the OpenArch version", command: []string{"upgrade"}, kind: mcpserver.Write},
	{name: "migrate", title: "Update openarch.yaml to the current schema", command: []string{"migrate"}, kind: mcpserver.Write},
	{name: "backup", title: "Back up the data", command: []string{"backup"}, kind: mcpserver.Write},

	{name: "down", title: "Stop the stack", command: []string{"down"}, kind: mcpserver.Destructive},
	{name: "clean", title: "Stop the stack and delete its data", command: []string{"clean"}, kind: mcpserver.Destructive,
		extra: []string{"--yes"}},
	{name: "restore", title: "Restore a backup", command: []string{"restore"}, kind: mcpserver.Destructive,
		args:  []mcpserver.Arg{{Name: "backup_folder", Description: "the folder made by backup", Required: true}},
		extra: []string{"--yes"}},
	{name: "secrets_rotate", title: "Give new passwords to the services", command: []string{"secrets", "rotate"}, kind: mcpserver.Destructive},
	{name: "users_delete", title: "Delete a user", command: []string{"users", "delete"}, kind: mcpserver.Destructive,
		args:  []mcpserver.Arg{{Name: "username", Description: "the user to delete", Required: true}},
		extra: []string{"--yes"}},
	{name: "config_delete", title: "Delete a saved context", command: []string{"config", "delete"}, kind: mcpserver.Destructive,
		args:  []mcpserver.Arg{{Name: "name", Description: "the context to delete", Required: true}},
		extra: []string{"--yes"}},
}

// mcpHiddenFlags are flags that tools never accept: the connection comes from
// the server pin, passwords never come from a tool call, the server answers
// the confirmations, and a tool call must end.
var mcpHiddenFlags = []string{"url", "user", "password", "password-stdin", "insecure", "admin-password-stdin", "yes", "follow"}

// mcpPort is the port of the examples. A --listen value with no host is a
// port on 127.0.0.1.
const mcpPort = "8765"

// mcpAddExample adds the HTTP server of the examples to Claude Code.
const mcpAddExample = `claude mcp add --transport http openarch http://127.0.0.1:` + mcpPort + mcpserver.Path +
	` --header "Authorization: Bearer $(openarch mcp token)"`

// The bearer token has one entry in the credential store, for every server.
const mcpTokenURL, mcpTokenUser = "mcp", "bearer-token"

// mcpHTTP are the flags of the Streamable HTTP transport.
type mcpHTTP struct {
	listen            string
	noAuth            bool
	allowRemoteNoAuth bool
	tls               string
	keyExchange       string
	cert, key         string
	serverName        string
}

// mcpHTTPFlags are the flags that need --listen.
var mcpHTTPFlags = []string{"no-auth", "allow-remote-no-auth", "tls", "tls-key-exchange", "cert", "key", "server-name"}

func newMCPCmd(app *App) *cobra.Command {
	var allowDestructive, allowInsecure, readOnly bool
	var maxResult int
	var h mcpHTTP
	cmd := &cobra.Command{
		Use:   "mcp",
		Short: "Run an MCP server that exposes the commands as tools",
		Long: `Run a Model Context Protocol (MCP) server, so that an AI agent can install
and operate OpenArch with the same commands as the CLI.

The server runs on stdin and stdout. With --listen it serves Streamable HTTP
on host:port instead, at the path ` + mcpserver.Path + `, for remote agents or several
clients. A port alone means 127.0.0.1, so --listen ` + mcpPort + ` is 127.0.0.1:` + mcpPort + `.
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
the parameters for a smaller result (tail, limit, offset).`,
		Example: `  openarch mcp --dir my-openarch
  openarch mcp --dir my-openarch --allow-destructive
  openarch mcp --context alice --read-only
  claude mcp add openarch -- openarch mcp --dir /path/to/my-openarch
  openarch mcp --dir my-openarch --listen ` + mcpPort + `
  ` + mcpAddExample + `
  openarch mcp --dir my-openarch --listen 0.0.0.0:` + mcpPort + ` --tls self-signed --server-name openarch.local`,
		Args: noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if readOnly {
				for _, name := range []string{"allow-destructive", "allow-insecure"} {
					if cmd.Flags().Changed(name) {
						return output.Usage("--"+name+" does not go with --read-only", "Remove one of the two flags.")
					}
				}
			}
			opts, err := app.mcpServerOptions(cmd.Root(), readOnly, allowDestructive, allowInsecure, maxResult)
			if err != nil {
				return err
			}
			if h.listen == "" {
				for _, name := range mcpHTTPFlags {
					if cmd.Flags().Changed(name) {
						return output.Usage("--"+name+" needs --listen", "Add --listen "+mcpPort+" to serve HTTP.")
					}
				}
				return mcpserver.Serve(cmd.Context(), opts)
			}
			return app.serveMCPHTTP(cmd.Context(), opts, h)
		},
	}
	cmd.Flags().BoolVar(&allowDestructive, "allow-destructive", false, "add the tools that stop services or delete data")
	cmd.Flags().BoolVar(&allowInsecure, "allow-insecure", false, "let the init tool take the options that turn security off")
	cmd.Flags().BoolVar(&readOnly, "read-only", false, "keep only the tools that read")
	cmd.Flags().IntVar(&maxResult, "max-result-bytes", defaultMaxResultBytes, "cut longer tool results, for models with a small context; 0: no limit")
	cmd.Flags().StringVar(&h.listen, "listen", "", "serve Streamable HTTP on host:port instead of stdio; a port alone means 127.0.0.1")
	cmd.Flags().BoolVar(&h.noAuth, "no-auth", false, "serve HTTP without the bearer token")
	cmd.Flags().BoolVar(&h.allowRemoteNoAuth, "allow-remote-no-auth", false, "allow --no-auth on an address that is not loopback")
	cmd.Flags().StringVar(&h.tls, "tls", workspace.TLSNone, "HTTPS mode: "+strings.Join(workspace.TLSModes, ", "))
	cmd.Flags().StringVar(&h.keyExchange, "tls-key-exchange", "", "TLS key exchange with HTTPS: "+strings.Join(workspace.KeyExchanges, ", ")+" (default hybrid)")
	cmd.Flags().StringVar(&h.cert, "cert", "", "PEM certificate file for --tls custom")
	cmd.Flags().StringVar(&h.key, "key", "", "PEM private key file for --tls custom")
	cmd.Flags().StringVar(&h.serverName, "server-name", "", "host name of the certificate (default: the --listen host)")
	cmd.AddCommand(newMCPTokenCmd(app))
	return cmd
}

// mcpListening is the result printed when the HTTP server starts.
type mcpListening struct {
	URL  string `json:"url"`
	Auth string `json:"auth"` // "token" or "none"
	TLS  string `json:"tls"`
	// Cert is the self-signed certificate that clients must trust.
	Cert string `json:"cert,omitempty"`
}

func (l mcpListening) WriteText(w io.Writer) error {
	msg := "MCP server on " + l.URL + "\n"
	if l.Auth == "token" {
		msg += "Clients send the header \"Authorization: Bearer <token>\". 'openarch mcp token' prints the token.\n"
	}
	if l.Cert != "" {
		msg += "Self-signed certificate: " + l.Cert + ". Clients must trust it.\n"
	}
	_, err := io.WriteString(w, msg)
	return err
}

func (a *App) serveMCPHTTP(ctx context.Context, opts mcpserver.Options, h mcpHTTP) error {
	addr := h.listen
	if _, err := strconv.ParseUint(addr, 10, 16); err == nil {
		addr = net.JoinHostPort("127.0.0.1", addr)
	}
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return output.Usage(fmt.Sprintf("invalid --listen address %q: %v", h.listen, err),
			"Use host:port or a port, for example 127.0.0.1:"+mcpPort+" or "+mcpPort+".")
	}
	local := isLoopback(host)
	if h.noAuth && !local && !h.allowRemoteNoAuth {
		return output.Usage(fmt.Sprintf("refusing to serve %s without authentication: every client that reaches it could run the tools", addr),
			"Remove --no-auth, listen on 127.0.0.1, or add --allow-remote-no-auth.")
	}
	res := mcpListening{Auth: "none", TLS: h.tls}
	hopts := mcpserver.HTTPOptions{}
	if hopts.TLS, res.Cert, err = a.mcpTLS(h, host); err != nil {
		return err
	}
	if !h.noAuth {
		if hopts.Token, err = a.mcpToken(false); err != nil {
			return err
		}
		res.Auth = "token"
	}
	l, err := (&net.ListenConfig{}).Listen(ctx, "tcp", addr)
	if err != nil {
		return output.NewError(output.ExitError, err.Error(), "Choose another address with --listen.")
	}
	switch {
	case h.noAuth:
		a.Printer.Warn("The MCP server has no authentication: every client that reaches it can run the tools.")
	case !local && hopts.TLS == nil:
		a.Printer.Warn("The bearer token goes over plain HTTP: anyone on the network path can read it. Add --tls.")
	}
	scheme := "http"
	if hopts.TLS != nil {
		scheme = "https"
	}
	res.URL = scheme + "://" + l.Addr().String() + mcpserver.Path
	if err := a.Printer.Print(res); err != nil {
		_ = l.Close()
		return err
	}
	return mcpserver.ServeHTTP(ctx, l, opts, hopts)
}

// mcpTLS returns the TLS config of the HTTP server, or nil for --tls none.
// For self-signed it also returns the certificate file.
func (a *App) mcpTLS(h mcpHTTP, host string) (*tls.Config, string, error) {
	if !slices.Contains(workspace.TLSModes, h.tls) {
		return nil, "", output.Usage(fmt.Sprintf("invalid --tls %q", h.tls), "Use one of: "+strings.Join(workspace.TLSModes, ", ")+".")
	}
	if custom := h.tls == workspace.TLSCustom; custom != (h.cert != "") || custom != (h.key != "") {
		return nil, "", output.Usage("--cert and --key go with --tls custom, and --tls custom needs both", "")
	}
	if h.keyExchange != "" && !slices.Contains(workspace.KeyExchanges, h.keyExchange) {
		return nil, "", output.Usage(fmt.Sprintf("invalid --tls-key-exchange %q", h.keyExchange), "Use one of: "+strings.Join(workspace.KeyExchanges, ", ")+".")
	}
	if h.tls == workspace.TLSNone {
		if h.keyExchange != "" {
			return nil, "", output.Usage("--tls-key-exchange needs HTTPS", "Add --tls self-signed or --tls custom.")
		}
		return nil, "", nil
	}
	name := h.serverName
	if name == "" {
		name = host
		if ip := net.ParseIP(host); host == "" || ip != nil && ip.IsUnspecified() {
			name = "localhost"
		}
	}
	var certPEM, keyPEM []byte
	var certFile string
	var err error
	if h.tls == workspace.TLSSelfSigned {
		dir, err := a.configDir()
		if err != nil {
			return nil, "", err
		}
		certFile = filepath.Join(dir, "mcp", "cert.pem")
		if certPEM, keyPEM, err = certs.SelfSignedFiles(certFile, filepath.Join(dir, "mcp", "key.pem"), name, time.Now()); err != nil {
			return nil, "", err
		}
	} else {
		if certPEM, err = os.ReadFile(h.cert); err != nil {
			return nil, "", output.Usage("cannot read certificate: "+err.Error(), "Check --cert.")
		}
		if keyPEM, err = os.ReadFile(h.key); err != nil {
			return nil, "", output.Usage("cannot read key: "+err.Error(), "Check --key.")
		}
		cert, err := certs.CheckPair(certPEM, keyPEM)
		if err != nil {
			return nil, "", output.Usage("invalid TLS files: "+err.Error(), "--cert must be a PEM certificate and --key its PEM private key.")
		}
		if cert.VerifyHostname(name) != nil {
			a.Printer.Warn(fmt.Sprintf("The certificate is not valid for %s. Clients will reject it. Set --server-name.", name))
		}
		if time.Now().After(cert.NotAfter) {
			a.Printer.Warn("The certificate expired on " + cert.NotAfter.Format(time.DateOnly) + ".")
		}
	}
	pair, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		return nil, "", err
	}
	curves, minVersion := certs.KeyExchange(h.keyExchange)
	return &tls.Config{Certificates: []tls.Certificate{pair}, MinVersion: minVersion, CurvePreferences: curves}, certFile, nil
}

// isLoopback reports whether host is localhost or a loopback IP address.
func isLoopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// mcpToken returns the bearer token from the credential store. It makes a new
// one when there is none, or when rotate is set.
func (a *App) mcpToken(rotate bool) (string, error) {
	st, err := a.store()
	if err != nil {
		return "", err
	}
	if !rotate {
		token, err := st.Get(mcpTokenURL, mcpTokenUser)
		if err == nil {
			return token, nil
		}
		if !errors.Is(err, credstore.ErrNotFound) {
			return "", err
		}
	}
	token := localenv.Password(40)
	if err := st.Set(mcpTokenURL, mcpTokenUser, token); err != nil {
		return "", err
	}
	return token, nil
}

// mcpTokenResult is the result of 'mcp token'.
type mcpTokenResult struct {
	Token string `json:"token"`
}

func (r mcpTokenResult) WriteText(w io.Writer) error {
	_, err := io.WriteString(w, r.Token+"\n")
	return err
}

func newMCPTokenCmd(app *App) *cobra.Command {
	var rotate bool
	cmd := &cobra.Command{
		Use:   "token",
		Short: "Print the bearer token of 'openarch mcp --listen'",
		Long: `Print the bearer token that MCP clients send to 'openarch mcp --listen'.

The first call makes the token. It is kept in the credential store, like the
OpenArch passwords, and every HTTP server of this user uses it. --rotate makes
a new token; a running server keeps the old one until it starts again.`,
		Example: `  openarch mcp token
  openarch mcp token --rotate
  ` + mcpAddExample,
		Args: noArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			token, err := app.mcpToken(rotate)
			if err != nil {
				return err
			}
			return app.Printer.Print(mcpTokenResult{Token: token})
		},
	}
	cmd.Flags().BoolVar(&rotate, "rotate", false, "make a new token")
	return cmd
}

// mcpOptions builds the server options from the cobra tree.
// defaultMaxResultBytes keeps one tool result to about 4000 tokens.
const defaultMaxResultBytes = 16384

func (a *App) mcpOptions(root *cobra.Command, allowDestructive, allowInsecure bool, maxResult int) mcpserver.Options {
	var prefix []string
	if a.Opts.Dir != "" {
		prefix = append(prefix, "--dir", a.Opts.Dir)
	}
	if a.Opts.Context != "" {
		prefix = append(prefix, "--context", a.Opts.Context)
	}
	return mcpserver.Options{
		Name:             "openarch",
		Version:          version.Get().Version,
		Instructions:     mcpInstructions,
		Tools:            buildMCPTools(root, allowInsecure),
		Resources:        mcpResources,
		Run:              a.runInProcess,
		Prefix:           prefix,
		AllowDestructive: allowDestructive,
		MaxResultBytes:   maxResult,
		Log:              a.Streams.Err,
	}
}

// mcpServerOptions are the options of the server that 'openarch mcp' starts,
// on stdio and over HTTP alike.
func (a *App) mcpServerOptions(root *cobra.Command, readOnly, allowDestructive, allowInsecure bool, maxResult int) (mcpserver.Options, error) {
	opts := a.mcpOptions(root, allowDestructive, allowInsecure, maxResult)
	if readOnly {
		opts.ReadOnly = true
		opts.Instructions = mcpReadOnlyInstructions
	}
	user, err := a.mcpContextUser()
	if err != nil || user == "" {
		return opts, err
	}
	return mcpAsUser(opts, user), nil
}

// mcpContextUser returns the user of the context that the tools use, or ""
// when that connection is not a context with its own user.
func (a *App) mcpContextUser() (string, error) {
	dir, err := workspace.Find(a.Opts.Dir)
	if err != nil {
		return "", err
	}
	cfg, err := a.contexts()
	if err != nil {
		return "", err
	}
	return auth.ContextUser(auth.Input{WorkspaceDir: dir, Context: a.Opts.Context, Contexts: &cfg})
}

// mcpAsUser keeps only the tools that read as user through the API, and
// gives the server the instructions for that tool set.
func mcpAsUser(opts mcpserver.Options, user string) mcpserver.Options {
	asUser := map[string]bool{}
	for _, t := range mcpTools {
		asUser[t.name] = t.asUser
	}
	var tools []mcpserver.Tool
	for _, t := range opts.Tools {
		if asUser[t.Name] {
			tools = append(tools, t)
		}
	}
	opts.Tools = tools
	opts.Instructions = fmt.Sprintf(mcpUserInstructions, user)
	return opts
}

// mcpHxQLGuide is the URI of the HxQL guide resource.
const mcpHxQLGuide = "openarch://guides/hxql"

// mcpResources are the guides that clients can read.
var mcpResources = []mcpserver.Resource{{
	URI: mcpHxQLGuide, Name: "hxql", Title: "HxQL guide", MIMEType: "text/markdown", Text: guides.HxQL,
	Description: "How to write HxQL for the query tool: types, fields, conditions, sync, results.",
}}

// mcpQueryNote names the guide in the query tool, for hosts that do not show
// resources to the model.
const mcpQueryNote = "Read the resource " + mcpHxQLGuide + " (the HxQL guide) before you write a query: " +
	"some conditions work only with sync, others only without it, and LIKE is case-sensitive."

// mcpToolUse keeps models from writing tool results themselves instead of
// calling the tools.
const mcpToolUse = "Every fact must come from a tool call. Call one tool, wait for its real result, " +
	"then decide the next step. Never write a tool result yourself."

// mcpSecureDefaults keeps agents from turning security off on their own.
const mcpSecureDefaults = "Keep the defaults: they are secure. Leave out default-users, insecure-backends, " +
	"bind-ip, expose and the tls options unless the user names that option. " +
	"Words such as local, development or test are not a reason to change them."

const mcpInstructions = `These tools install and operate OpenArch with Docker Compose, in one workspace folder.
` + mcpToolUse + `
` + mcpSecureDefaults + `
To install: doctor, then init, then up (it waits until OpenArch is healthy), then smoke_test.
` + mcpResults + `
` + mcpGuides + `
The admin password is in .env.local in the workspace; no tool returns it.
` + mcpHelp

// mcpReadOnlyInstructions are the instructions of a server with --read-only.
const mcpReadOnlyInstructions = `These tools read the documents and the state of one OpenArch workspace or connection.
They cannot change anything: there are no tools to install, start, stop or write.
` + mcpToolUse + `
` + mcpResults + `
` + mcpGuides + `
` + mcpHelp

// mcpUserInstructions are the instructions of a server whose context has its
// own user. The value is the user.
const mcpUserInstructions = `These tools read OpenArch as the user %s, through the OpenArch API.
OpenArch returns only the documents that this user may read. The tools cannot change anything.
There are no tools for the workspace, the logs, the users or the stack.
` + mcpToolUse + `
` + mcpResults + `
` + mcpGuides + `
` + mcpHelp

// mcpResults tells how to read a tool result.
const mcpResults = `Every result is the JSON output of the matching openarch command. An error result starts with the exit code:
1 error, 2 bad usage, 3 prerequisite missing, 4 service not healthy, 5 remote API error, 6 authentication failed.
Follow the hint in the error.`

// mcpGuides names the guide resources.
const mcpGuides = "The resource " + mcpHxQLGuide + " explains HxQL, the language of the query tool."

const mcpHelp = `When the hint does not fix a problem, the user can ask in the Hyland OpenArch group (` + communityURL + `);
bugs in the CLI for OpenArch go to https://github.com/AlfrescoLabs/openarch-cli/issues.`

func buildMCPTools(root *cobra.Command, allowInsecure bool) []mcpserver.Tool {
	var tools []mcpserver.Tool
	for _, t := range mcpTools {
		c := mustFind(root, t.command...)
		desc := c.Short
		if c.Long != "" {
			desc = c.Long
		}
		if t.note != "" {
			desc = t.note + "\n\n" + desc
		}
		var flags []mcpserver.Flag
		for _, f := range helpFlags(c.NonInheritedFlags()) {
			if slices.Contains(mcpHiddenFlags, f.Name) || !allowInsecure && slices.Contains(t.insecure, f.Name) {
				continue
			}
			flags = append(flags, mcpserver.Flag{Name: f.Name, Type: f.Type, Default: f.Default, Usage: f.Usage, Values: f.Values})
		}
		tools = append(tools, mcpserver.Tool{
			Name: t.name, Title: t.title, Description: desc, Command: t.command, Kind: t.kind,
			Flags: flags, Args: t.args, Defaults: t.defaults, Extra: t.extra,
		})
	}
	return tools
}

// runInProcess runs one CLI command in this process, with the same system
// access as the server.
func (a *App) runInProcess(ctx context.Context, args []string, progress io.Writer) (int, []byte) {
	var out bytes.Buffer
	sub := newApp(Streams{In: strings.NewReader(""), Out: &out, Err: progress})
	sub.doctorEnv, sub.generateEnv, sub.stackEnv, sub.selfUpdateEnv = a.doctorEnv, a.generateEnv, a.stackEnv, a.selfUpdateEnv
	sub.credStore = a.credStore
	return execute(ctx, sub, args), out.Bytes()
}
