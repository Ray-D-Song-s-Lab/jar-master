package agentcli

import (
	"io"
	"os"
	"strings"

	"jarmaster-go/cli/agentcli/commands"
	"jarmaster-go/cli/agentcli/framework"
)

// BuildRegistry creates and populates the complete JarMaster Agent CLI command registry.
func BuildRegistry() *framework.Registry {
	r := framework.NewRegistry()
	commands.RegisterAuth(r)
	commands.RegisterProjectsAndGroups(r)
	commands.RegisterDeployAndVersions(r)
	commands.RegisterNativeServices(r)
	commands.RegisterOps(r)
	commands.RegisterFilesAndConfigs(r)
	commands.RegisterNginx(r)
	commands.RegisterRedis(r)
	commands.RegisterRabbitMQ(r)
	commands.RegisterDatabases(r)
	commands.RegisterSSH(r)
	commands.RegisterAPI(r)
	commands.RegisterMeta(r)
	return r
}

// SetSkillMarkdown passes the embedded SKILL.md into the `skill` subcommand.
func SetSkillMarkdown(content string) {
	commands.SetSkillMarkdown(content)
}

// serverReservedCommands are existing top-level server/service/headless commands
// handled by main.go and cli/headless.go.
var serverReservedCommands = map[string]bool{
	"init":           true,
	"install":        true,
	"uninstall":      true,
	"start":          true,
	"stop":           true,
	"restart":        true,
	"migrate":        true,
	"backup-service": true,
}

// ShouldHandle returns true when os.Args[1:] should be dispatched to the Agent CLI
// instead of the server / service-control / headless runtime path.
func ShouldHandle(args []string) bool {
	if len(args) == 0 {
		return false
	}
	first := strings.TrimSpace(args[0])
	if first == "" {
		return false
	}
	if serverReservedCommands[first] {
		return false
	}
	if first == "help" || first == "-h" || first == "--help" || first == "--version" || first == "-v" {
		return true
	}
	// If leading global flags precede a command (e.g. `jarmaster --json project list`),
	// scan for the first non-flag token to decide.
	reg := BuildRegistry()
	if reg.HasTopLevel(first) {
		return true
	}
	if strings.HasPrefix(first, "-") {
		tok := framework.FirstCommandToken(args)
		if tok == "help" || tok == "--version" || tok == "-v" {
			return true
		}
		return tok != "" && !serverReservedCommands[tok] && reg.HasTopLevel(tok)
	}
	return false
}

// Run executes the Agent CLI against standard streams and returns a semantic exit code.
func Run(args []string) int {
	return RunWithIO(args, os.Stdin, os.Stdout, os.Stderr)
}

// RunWithIO executes the Agent CLI with explicit I/O streams (used by tests).
func RunWithIO(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	return BuildRegistry().Execute(args, stdin, stdout, stderr)
}
