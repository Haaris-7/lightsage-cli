package customcli

import (
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	generatedcli "github.com/lightsagehq/lightsage-cli/internal/cli"
	"github.com/lightsagehq/lightsage-cli/internal/clierrors"
	"github.com/lightsagehq/lightsage-cli/internal/explorer"
	"github.com/lightsagehq/lightsage-cli/internal/local/commands"
	"github.com/lightsagehq/lightsage-cli/internal/output"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"golang.org/x/term"
)

const (
	simpleCLIAPIKeyEnv       = "CLI_API_KEY"
	canonicalAPIKeyEnv       = "CLI_LIGHTSAGE_API_KEY_AUTH"
	canonicalSimpleAPIKeyEnv = "LIGHTSAGE_API_KEY"
	canonicalAPIKeyFlag      = "lightsage-api-key-auth"

	cliShortDescription = "Manage Lightsage visibility, prompts, evals, and tasks"
	cliLongDescription  = "Manage Lightsage visibility, prompts, evals, and tasks from the command line."
)

type commandMove struct {
	From []string
	To   []string
}

var commandMoves = []commandMove{
	{From: []string{"evals", "configurations-list"}, To: []string{"evals", "configurations", "list"}},
	{From: []string{"evals", "configurations-create"}, To: []string{"evals", "configurations", "create"}},
	{From: []string{"evals", "configurations-retrieve"}, To: []string{"evals", "configurations", "retrieve"}},
	{From: []string{"evals", "configurations-update"}, To: []string{"evals", "configurations", "update"}},
	{From: []string{"evals", "configurations-delete"}, To: []string{"evals", "configurations", "delete"}},
	{From: []string{"prompts", "topics-list"}, To: []string{"prompts", "topics", "list"}},
	{From: []string{"prompts", "topics-create"}, To: []string{"prompts", "topics", "create"}},
	{From: []string{"prompts", "topics-update"}, To: []string{"prompts", "topics", "update"}},
	{From: []string{"prompts", "topics-delete"}, To: []string{"prompts", "topics", "delete"}},
	{From: []string{"prompts", "runs-list"}, To: []string{"prompts", "runs", "list"}},
	{From: []string{"prompts", "runs-retrieve"}, To: []string{"prompts", "runs", "retrieve"}},
	{From: []string{"agent-preference", "evals-list"}, To: []string{"agent-preference", "evals", "list"}},
	{From: []string{"agent-preference", "evals-create"}, To: []string{"agent-preference", "evals", "create"}},
	{From: []string{"agent-preference", "evals-retrieve"}, To: []string{"agent-preference", "evals", "retrieve"}},
	{From: []string{"agent-preference", "evals-update"}, To: []string{"agent-preference", "evals", "update"}},
	{From: []string{"agent-preference", "evals-delete"}, To: []string{"agent-preference", "evals", "delete"}},
	{From: []string{"agent-preference", "evals-results-list"}, To: []string{"agent-preference", "evals", "results", "list"}},
	{From: []string{"agent-preference", "competitors-list"}, To: []string{"agent-preference", "competitors", "list"}},
	{From: []string{"agent-preference", "head-to-head-retrieve"}, To: []string{"agent-preference", "head-to-head", "retrieve"}},
}

// shortCommandName drops the generated "v2-" and the repeated group name, so
// `lightsage prompts v2-prompts-list` becomes `lightsage prompts list`. Speakeasy
// builds command names from operation IDs (`v2_<group>_<action>`), so one rule
// covers every group, including ones added to the API later. A few operation
// IDs use the singular (`v2_eval_...` under `evals`); those lose it too. It
// returns "" for names that are not generated v2 names.
func shortCommandName(group, name string) string {
	rest, ok := strings.CutPrefix(name, "v2-")
	if !ok || rest == "" {
		return ""
	}
	for _, prefix := range []string{group + "-", strings.TrimSuffix(group, "s") + "-"} {
		if short, ok := strings.CutPrefix(rest, prefix); ok && short != "" {
			return short
		}
	}
	return rest
}

// NewRootCommand builds the generated Speakeasy command tree and applies the
// Lightsage-specific resource grouping without editing generated files.
func NewRootCommand() (*cobra.Command, error) {
	installEnvAliases()

	root, err := generatedcli.NewRootCommand()
	if err != nil {
		return nil, err
	}
	applyCLIMetadata(root)
	if err := Shape(root); err != nil {
		return nil, err
	}
	deps := commands.DefaultDeps(generatedcli.Version)
	commands.Register(root, &deps)
	RejectPositionalArgs(root)
	InstallRuntimeUsage(root)
	endVersionWithNewline(root)
	return root, nil
}

func Execute() error {
	root, err := NewRootCommand()
	if err != nil {
		return err
	}

	output.InitAgentMode(root)
	if shouldAutoExplore() {
		if runUpdateCheck(os.Args) {
			return nil
		}
		return runExplorer(root)
	}

	if err := root.Execute(); err != nil {
		return err
	}
	runUpdateCheck(os.Args)
	return nil
}

// ExitCode is the exit code for an error from Execute: a local command's own code, else the generated one.
func ExitCode(err error) int {
	if code, ok := commands.ExitCode(err); ok {
		return code
	}
	return clierrors.ExitCode(err)
}

func installEnvAliases() {
	if os.Getenv(canonicalAPIKeyEnv) != "" {
		return
	}
	if value := os.Getenv(canonicalSimpleAPIKeyEnv); value != "" {
		_ = os.Setenv(canonicalAPIKeyEnv, value)
		return
	}
	if value := os.Getenv(simpleCLIAPIKeyEnv); value != "" {
		_ = os.Setenv(canonicalAPIKeyEnv, value)
		return
	}
}

func Shape(root *cobra.Command) error {
	normalizeGeneratedCommandNames(root)
	for _, move := range commandMoves {
		cmd, err := findCommand(root, move.From)
		if err != nil {
			return err
		}
		parent := cmd.Parent()
		if parent == nil {
			return fmt.Errorf("command %q has no parent", strings.Join(move.From, " "))
		}

		parent.RemoveCommand(cmd)
		cmd.Use = replaceUseName(cmd.Use, move.To[len(move.To)-1])
		cmd.Example = rewriteExample(cmd.Example, move.From, move.To)

		destParent, err := ensureGroupPath(root, move.To[:len(move.To)-1])
		if err != nil {
			return err
		}
		destParent.AddCommand(cmd)
	}
	return configureSimulationFlags(root)
}

func renameFlag(root *cobra.Command, commandPath []string, from string, to string) error {
	cmd, err := findCommand(root, commandPath)
	if err != nil {
		return err
	}

	flags := cmd.Flags()
	flag := flags.Lookup(from)
	if flag == nil {
		return fmt.Errorf(
			"flag --%s not found on command %q",
			from,
			strings.Join(commandPath, " "),
		)
	}
	if flags.Lookup(to) != nil {
		return fmt.Errorf(
			"flag --%s already exists on command %q",
			to,
			strings.Join(commandPath, " "),
		)
	}

	// Cobra caches local flags separately from the command's complete flag set.
	// Initialize both before renaming so their indexes stay in sync.
	localFlags := cmd.LocalFlags()
	for _, flagSet := range []*pflag.FlagSet{flags, localFlags} {
		previousNormalize := flagSet.GetNormalizeFunc()
		flagSet.SetNormalizeFunc(func(flagSet *pflag.FlagSet, name string) pflag.NormalizedName {
			if name == from || name == to {
				name = to
			}
			return previousNormalize(flagSet, name)
		})
	}
	flag.Usage = "Success `criterion` for a direct create-and-run request. Repeat --judge to provide multiple judges."
	return nil
}

func normalizeGeneratedCommandNames(root *cobra.Command) {
	if cmd := findChild(root, "MCP-servers"); cmd != nil {
		cmd.Use = replaceUseName(cmd.Use, "mcp-servers")
		cmd.Aliases = []string{"mcp"}
	}

	for _, group := range root.Commands() {
		for _, cmd := range group.Commands() {
			oldName := cmd.Name()
			newName := shortCommandName(group.Name(), oldName)
			if newName == "" {
				continue
			}
			cmd.Use = replaceUseName(cmd.Use, newName)
			cmd.Example = strings.ReplaceAll(
				cmd.Example,
				"lightsage "+group.Name()+" "+oldName,
				"lightsage "+group.Name()+" "+newName,
			)
		}
	}
}

func applyCLIMetadata(root *cobra.Command) {
	root.Short = cliShortDescription
	root.Long = cliLongDescription
}

func isHelpCommand(cmd *cobra.Command) bool {
	return cmd.HasParent() && cmd.Parent() == cmd.Root() && cmd.Name() == "help"
}

func RejectPositionalArgs(root *cobra.Command) {
	walkCommands(root, func(cmd *cobra.Command) {
		if cmd.Args == nil && !isHelpCommand(cmd) {
			cmd.Args = cobra.NoArgs
		}
	})
}

type lastByteWriter struct {
	io.Writer
	last byte
}

func (w *lastByteWriter) Write(p []byte) (int, error) {
	n, err := w.Writer.Write(p)
	if n > 0 {
		w.last = p[n-1]
	}
	return n, err
}

// endVersionWithNewline ends `version` output with a newline in every output mode, so shells don't run it into the prompt.
func endVersionWithNewline(root *cobra.Command) {
	cmd := findChild(root, "version")
	if cmd == nil || cmd.RunE == nil {
		return
	}
	runE := cmd.RunE
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		out := &lastByteWriter{Writer: cmd.OutOrStdout()}
		cmd.SetOut(out)
		err := runE(cmd, args)
		if err == nil && out.last != 0 && out.last != '\n' {
			_, err = io.WriteString(out, "\n")
		}
		return err
	}
}

func InstallRuntimeUsage(root *cobra.Command) {
	walkCommands(root, func(cmd *cobra.Command) {
		if isHelpCommand(cmd) {
			return
		}
		originalRunE := cmd.RunE
		cmd.RunE = func(cmd *cobra.Command, args []string) error {
			if usageRequested(cmd) {
				return EmitUsage(cmd.Root(), cmd, cmd.OutOrStdout())
			}
			if originalRunE != nil {
				return originalRunE(cmd, args)
			}
			return cmd.Help()
		}
	})
}

func EmitUsage(root *cobra.Command, selected *cobra.Command, w io.Writer) error {
	if selected == root {
		fmt.Fprintf(w, "name %q\n", root.Name())
		fmt.Fprintf(w, "bin %q\n", root.Name())
		fmt.Fprintf(w, "about %q\n", root.Short)
		fmt.Fprintf(w, "version %q\n", generatedcli.Version)
		fmt.Fprintln(w, "config {")
		fmt.Fprintln(w, "  file \"~/.config/lightsage/config.yaml\"")
		fmt.Fprintln(w, "}")
		writeFlags(w, root.PersistentFlags(), "flag", true, 0)
		for _, child := range root.Commands() {
			if child.IsAvailableCommand() && !child.IsAdditionalHelpTopicCommand() {
				writeCommand(w, child, 0)
			}
		}
		return nil
	}

	writeCommand(w, selected, 0)
	return nil
}

func writeCommand(w io.Writer, cmd *cobra.Command, indent int) {
	prefix := strings.Repeat("  ", indent)
	children := availableChildren(cmd)
	hasBody := len(children) > 0 || hasVisibleFlags(cmd.Flags()) || len(cmd.Aliases) > 0

	if hasBody {
		fmt.Fprintf(w, "%scmd %q help=%q {\n", prefix, cmd.Name(), cmd.Short)
		for _, alias := range cmd.Aliases {
			fmt.Fprintf(w, "%s  alias %q\n", prefix, alias)
		}
		writeFlags(w, cmd.LocalFlags(), "flag", false, indent+1)
		for _, child := range children {
			writeCommand(w, child, indent+1)
		}
		fmt.Fprintf(w, "%s}\n", prefix)
		return
	}

	fmt.Fprintf(w, "%scmd %q help=%q\n", prefix, cmd.Name(), cmd.Short)
}

func writeFlags(w io.Writer, flags *pflag.FlagSet, keyword string, global bool, indent int) {
	if flags == nil {
		return
	}
	prefix := strings.Repeat("  ", indent)
	flags.VisitAll(func(flag *pflag.Flag) {
		if flag.Hidden || flag.Name == "help" {
			return
		}
		name := "--" + flag.Name
		if flag.Shorthand != "" {
			name = "-" + flag.Shorthand + " " + name
		}
		if flag.Value.Type() != "bool" {
			name += " <" + strings.ReplaceAll(flag.Name, "-", "_") + ">"
		}
		fmt.Fprintf(w, "%s%s %q help=%q", prefix, keyword, name, flag.Usage)
		if global {
			fmt.Fprint(w, " global=#true")
		}
		if flag.DefValue != "" && flag.DefValue != "[]" {
			fmt.Fprintf(w, " default=%q", flag.DefValue)
		}
		fmt.Fprintln(w)
	})
}

func hasVisibleFlags(flags *pflag.FlagSet) bool {
	if flags == nil {
		return false
	}
	found := false
	flags.VisitAll(func(flag *pflag.Flag) {
		if !flag.Hidden && flag.Name != "help" {
			found = true
		}
	})
	return found
}

func availableChildren(cmd *cobra.Command) []*cobra.Command {
	children := []*cobra.Command{}
	for _, child := range cmd.Commands() {
		if child.IsAvailableCommand() && !child.IsAdditionalHelpTopicCommand() {
			children = append(children, child)
		}
	}
	return children
}

func findCommand(root *cobra.Command, path []string) (*cobra.Command, error) {
	cur := root
	for _, name := range path {
		next := findChild(cur, name)
		if next == nil {
			return nil, fmt.Errorf("command path %q not found", strings.Join(path, " "))
		}
		cur = next
	}
	return cur, nil
}

func findChild(parent *cobra.Command, name string) *cobra.Command {
	for _, child := range parent.Commands() {
		if child.Name() == name {
			return child
		}
	}
	return nil
}

func ensureGroupPath(root *cobra.Command, path []string) (*cobra.Command, error) {
	cur := root
	for _, name := range path {
		child := findChild(cur, name)
		if child == nil {
			child = newGroupCommand(name)
			cur.AddCommand(child)
		}
		cur = child
	}
	return cur, nil
}

func newGroupCommand(name string) *cobra.Command {
	return &cobra.Command{
		Use:           name,
		Short:         "Operations for " + strings.ReplaceAll(name, "-", " "),
		Long:          "Operations for " + strings.ReplaceAll(name, "-", " "),
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			if usageRequested(cmd) {
				return EmitUsage(cmd.Root(), cmd, cmd.OutOrStdout())
			}
			return cmd.Help()
		},
	}
}

func replaceUseName(use string, name string) string {
	parts := strings.SplitN(use, " ", 2)
	if len(parts) == 1 {
		return name
	}
	return name + " " + parts[1]
}

func rewriteExample(example string, from []string, to []string) string {
	if example == "" {
		return ""
	}
	newPath := "lightsage " + strings.Join(to, " ")
	for _, fromPath := range exampleRewritePaths(from) {
		oldPath := "lightsage " + strings.Join(fromPath, " ")
		example = strings.ReplaceAll(example, oldPath, newPath)
	}
	return example
}

func exampleRewritePaths(path []string) [][]string {
	paths := [][]string{path}
	if len(path) > 0 && path[0] == "api-performance" {
		uppercasePath := append([]string(nil), path...)
		uppercasePath[0] = "API-performance"
		paths = append(paths, uppercasePath)
	}
	return paths
}

func walkCommands(cmd *cobra.Command, fn func(*cobra.Command)) {
	fn(cmd)
	for _, child := range cmd.Commands() {
		walkCommands(child, fn)
	}
}

func usageRequested(cmd *cobra.Command) bool {
	if cmd == nil {
		return false
	}
	for _, flags := range []*pflag.FlagSet{cmd.Flags(), cmd.InheritedFlags()} {
		if flags == nil {
			continue
		}
		flag := flags.Lookup("usage")
		if flag == nil {
			continue
		}
		value, err := strconv.ParseBool(flag.Value.String())
		if err == nil && value {
			return true
		}
	}
	return false
}

func shouldAutoExplore() bool {
	if len(os.Args) > 1 {
		return false
	}
	if !term.IsTerminal(int(os.Stdin.Fd())) || !term.IsTerminal(int(os.Stdout.Fd())) {
		return false
	}
	return !output.IsAgentMode()
}

func runExplorer(root *cobra.Command) error {
	selectedArgs, err := explorer.Run(root, generatedcli.Version)
	if err != nil {
		return err
	}
	if selectedArgs == nil {
		return nil
	}

	freshRoot, err := NewRootCommand()
	if err != nil {
		return err
	}
	freshRoot.SetArgs(selectedArgs)
	return freshRoot.Execute()
}
