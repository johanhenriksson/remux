package spaces

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/johanhenriksson/remux/config"
	"github.com/johanhenriksson/remux/git"
)

// instructionsFile is the name of the rendered instructions file inside the
// worktree's git dir, where it stays out of `git status`.
const instructionsFile = "remux-instructions.md"

// agyInstructionsDir is the directory under destDir holding per-workspace
// AGENTS.md files for agy. Keeping it outside the main repo's .git dir stops
// agy's upward traversal from loading rules from the main checkout.
const agyInstructionsDir = ".instructions"

// Instructions renders the workspace instructions for the agent. env is the
// session env, visible to the template as {{ env.X }}.
func (s *Space) Instructions(env map[string]string) (string, error) {
	return s.config.ResolveInstructions(s.configSpace(), env)
}

// applyInstructions adds the workspace instructions to the agent tab's
// arguments, in the agent's system prompt (claude), developer instructions
// (codex), config instructions (opencode) or an added rules directory (agy).
// Other agent commands get nothing; a warning is printed only when the project
// set instructions explicitly.
func applyInstructions(tab *config.Tab, space *Space, env map[string]string) error {
	kind, _, known := config.AgentKind(tab.Cmd)
	if !known {
		if strings.TrimSpace(space.config.Instructions) != "" {
			fmt.Fprintf(os.Stderr, "warning: agent %q does not support workspace instructions; skipping them\n", tab.Cmd)
		}
		return nil
	}

	text, err := space.Instructions(env)
	if err != nil {
		return fmt.Errorf("failed to resolve instructions: %w", err)
	}
	if text == "" {
		return nil
	}

	switch kind {
	case "claude":
		// A file keeps the pane's command line short and avoids quoting
		// multi-line text through the backends
		path, err := writeInstructions(space, text)
		if err != nil {
			return err
		}
		tab.AgentArgs = append(tab.AgentArgs, "--append-system-prompt-file", path)
	case "opencode":
		// opencode has no flag for instructions, but reads extra config from
		// OPENCODE_CONFIG_CONTENT, whose "instructions" lists files to add to
		// the system prompt. The config is loaded by the server, so the agent
		// needs a private one: the shared background server was started
		// with some other env and never sees this one.
		path, err := writeInstructions(space, text)
		if err != nil {
			return err
		}
		content, err := json.Marshal(map[string][]string{"instructions": {path}})
		if err != nil {
			return err
		}
		tab.AgentArgs = append(tab.AgentArgs, "--standalone")
		if tab.AgentEnv == nil {
			tab.AgentEnv = map[string]string{}
		}
		tab.AgentEnv["OPENCODE_CONFIG_CONTENT"] = string(content)
	case "codex":
		// codex has no file option for extra instructions. Escaping the
		// newlines keeps the value on one line, which herdr requires.
		tab.AgentArgs = append(tab.AgentArgs, "-c", "developer_instructions="+tomlString(text))
	case "agy":
		// agy has no system-prompt flag, but loads AGENTS.md from any directory
		// added with --add-dir. Keeping the directory under destDir (not inside
		// the main repo's .git/worktrees) ensures agy's upward repo-root scan
		// does not walk into the main checkout and load its rules too.
		dir, err := writeAgyInstructions(space, text)
		if err != nil {
			return err
		}
		tab.AgentArgs = append(tab.AgentArgs, "--add-dir", dir)
	}
	return nil
}

// agyInstructionsPath returns the per-workspace directory holding AGENTS.md
// for agy under destDir.
func agyInstructionsPath(destDir, spaceName string) string {
	return filepath.Join(destDir, agyInstructionsDir, spaceName)
}

// writeAgyInstructions writes the rendered instructions as AGENTS.md inside a
// workspace-scoped directory under destDir and returns that directory's path.
func writeAgyInstructions(space *Space, text string) (string, error) {
	absPath, err := filepath.Abs(space.Path)
	if err != nil {
		return "", fmt.Errorf("failed to resolve space path: %w", err)
	}
	dir := agyInstructionsPath(filepath.Dir(absPath), space.Name)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", fmt.Errorf("failed to create instructions dir: %w", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "AGENTS.md"), []byte(text+"\n"), 0644); err != nil {
		return "", fmt.Errorf("failed to write instructions: %w", err)
	}
	return dir, nil
}

// writeInstructions writes the rendered instructions into the worktree's git
// dir, out of `git status`, and returns the file's path.
func writeInstructions(space *Space, text string) (string, error) {
	path, err := git.GitPath(space.Path, instructionsFile)
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(path, []byte(text+"\n"), 0644); err != nil {
		return "", fmt.Errorf("failed to write instructions: %w", err)
	}
	return path, nil
}

// tomlString encodes s as a single-line TOML basic string.
func tomlString(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\n':
			b.WriteString(`\n`)
		case '\t':
			b.WriteString(`\t`)
		case '\r':
			b.WriteString(`\r`)
		default:
			if r < 0x20 || r == 0x7f {
				fmt.Fprintf(&b, `\u%04X`, r)
			} else {
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte('"')
	return b.String()
}
