package cmd

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/mattn/go-isatty"
	"github.com/spf13/cobra"

	"github.com/krystof/worktree-workflow/internal/config"
	"github.com/krystof/worktree-workflow/internal/git"
	"github.com/krystof/worktree-workflow/internal/ui"
)

var rmCmd = &cobra.Command{
	Use:     "rm [branch]",
	Aliases: []string{"remove"},
	Short:   "Remove a worktree, prune, and clean up",
	Long: `Remove a worktree, prune, and clean up.

Without a branch, wtw opens a picker:
  space  mark or unmark a worktree
  enter  remove the marked worktrees, or the highlighted one if none is marked`,
	Args: cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		clean, _ := cmd.Flags().GetBool("clean")
		if clean {
			if len(args) != 0 {
				return fmt.Errorf("--clean cannot be combined with a branch")
			}
			return cleanWorktrees(cmd)
		}
		root, err := git.MainRoot()
		if err != nil {
			return fmt.Errorf("not a git repository")
		}

		// Run git from the main worktree: the current directory may be a
		// worktree that this command removes.
		if err := os.Chdir(root); err != nil {
			return err
		}

		globalForce, _ := cmd.Root().PersistentFlags().GetBool("force")

		globalCfg, err := config.LoadGlobal()
		if err != nil {
			fmt.Fprintf(os.Stderr, "Warning: failed to load global config: %s\n", err)
		}

		// If branch given, remove directly
		if len(args) == 1 {
			branch := args[0]
			worktreeDir := git.WorktreeDir(root, globalCfg.Naming.WorktreeDirSuffix, globalCfg.Naming.BranchSeparator, branch)
			return removeWorktree(worktreeDir, branch, globalForce)
		}

		// No branch given — interactive picker
		worktrees, err := git.WorktreeList()
		if err != nil {
			return err
		}

		if len(worktrees) == 0 {
			fmt.Println("No worktrees found.")
			return nil
		}

		model := ui.NewPickerModel("Remove worktree", worktrees, ui.RemoveWorktreeAction(globalForce), root, root, "Removing").WithMultiSelect()
		p := tea.NewProgram(model, tea.WithAltScreen())

		finalModel, err := p.Run()
		if err != nil {
			return err
		}

		if m, ok := finalModel.(ui.PickerModel); ok {
			if msg := m.ResultMessage(); msg != "" {
				fmt.Print(msg)
			}
		}

		return nil
	},
}

func removeWorktree(worktreeDir, branch string, force bool) error {
	out, err := git.WorktreeRemove(worktreeDir, force)
	if err != nil {
		if !force && errors.Is(err, git.ErrWorktreeModified) {
			if !isatty.IsTerminal(os.Stdin.Fd()) {
				return fmt.Errorf("worktree '%s' has modified/untracked files (use -f to force remove)", branch)
			}

			fmt.Printf("! Worktree '%s' contains modified or untracked files.\n", branch)
			fmt.Print("  Force remove? [y/N] ")

			reader := bufio.NewReader(os.Stdin)
			answer, _ := reader.ReadString('\n')
			answer = strings.TrimSpace(strings.ToLower(answer))

			if answer == "y" {
				if _, err = git.WorktreeRemove(worktreeDir, true); err != nil {
					return err
				}
				fmt.Printf("✓ Force removed worktree at %s\n", worktreeDir)
			} else {
				fmt.Println("Aborted.")
				return nil
			}
		} else {
			return err
		}
	} else {
		if out != "" {
			fmt.Print(out)
		}
		fmt.Printf("✓ Removed worktree at %s\n", worktreeDir)
	}

	if out, err := git.WorktreePrune(); err != nil {
		fmt.Fprintf(os.Stderr, "Warning: git worktree prune failed: %s\n", err)
	} else {
		if out != "" {
			fmt.Print(out)
		}
		fmt.Println("✓ Pruned stale worktree references")
	}
	return nil
}

func init() {
	rmCmd.Flags().Bool("clean", false, "Remove clean worktrees that exactly match their remote upstream (never pushes)")
}
