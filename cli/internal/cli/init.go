package cli

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/spf13/cobra"

	"github.com/HugoSkylight/truth-driven-lifecycle-engineering"
	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/cli/internal/config"
	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/cli/internal/skillinstall"
)

func init() {
	var scope, binDir string
	var force, noBin bool
	cmd := &cobra.Command{
		Use:   "init",
		Short: "安装当前版本的 ssotctl 和 TDLE 技能",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			root, err := initRoot(cmd, scope)
			if err != nil {
				return err
			}
			windows := runtime.GOOS == "windows"
			out := cmd.OutOrStdout()
			dir := binDir
			if !noBin {
				if dir == "" {
					dir, err = defaultBinDir(windows)
					if err != nil {
						return err
					}
				}
				dir, err = filepath.Abs(dir)
				if err != nil {
					return err
				}
			}

			src, err := fs.Sub(tdle.Skills, "skills")
			if err != nil {
				return err
			}
			result, err := skillinstall.Install(src, skillinstall.Options{
				Root:     root,
				Version:  Version,
				LinkDirs: []string{".claude/skills"},
				Force:    force,
				Windows:  windows,
			})
			fmt.Fprintf(out, "写入 %d，删除 %d，链接 %d，未变 %d\n", len(result.Written), len(result.Deleted), len(result.Linked), len(result.Unchanged))
			fmt.Fprintf(out, "技能目录：%s\n", filepath.Join(root, ".agents", "skills"))
			if len(result.Conflicts) > 0 {
				blocked := false
				for _, conflict := range result.Conflicts {
					fmt.Fprintf(cmd.ErrOrStderr(), "冲突 %s（%s）\n", conflict.Path, conflict.Reason)
					blocked = blocked || conflict.Reason == "link-blocked"
				}
				fmt.Fprintln(cmd.ErrOrStderr(), "--force 会覆盖或删除冲突文件，保留阻挡链接的现有路径。")
				if err != nil && force {
					return &ExitCodeError{Code: ExitViolations, Err: err}
				}
				if !force || blocked {
					return &ExitCodeError{Code: ExitViolations, Rendered: true}
				}
			}
			if err != nil || noBin {
				return err
			}
			binPath, _, err := skillinstall.InstallSelf(dir)
			if err != nil {
				return fmt.Errorf("安装二进制 %s: %w", binPath, err)
			}
			fmt.Fprintf(out, "二进制路径：%s\n", binPath)
			if !skillinstall.OnPath(dir) {
				printPathCommand(out, dir, windows)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&scope, "scope", "", "安装范围（project 或 user）")
	cmd.Flags().BoolVar(&force, "force", false, "覆盖或删除冲突文件")
	cmd.Flags().StringVar(&binDir, "bin-dir", "", "二进制安装目录")
	cmd.Flags().BoolVar(&noBin, "no-bin", false, "只安装技能")
	RootCmd.AddCommand(cmd)
}

func initRoot(cmd *cobra.Command, scope string) (string, error) {
	switch scope {
	case "project":
		return config.ResolveRepo(Opts.Repo)
	case "user":
		return os.UserHomeDir()
	case "":
		stdin, ok := cmd.InOrStdin().(*os.File)
		if !ok {
			return "", errors.New("非交互模式请传入 --scope project 或 --scope user")
		}
		info, err := stdin.Stat()
		if err != nil || info.Mode()&os.ModeCharDevice == 0 {
			return "", errors.New("非交互模式请传入 --scope project 或 --scope user")
		}
		root, err := config.ResolveRepo(Opts.Repo)
		if err != nil {
			return "", err
		}
		fmt.Fprintf(cmd.OutOrStdout(), "选择 TDLE 安装位置：\n1) 本项目（%s，随 Git 提交，团队共用）\n2) 用户目录（~，本机所有项目）\n请选择 1 或 2：", root)
		choice, err := bufio.NewReader(stdin).ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return "", err
		}
		switch strings.TrimSpace(choice) {
		case "1":
			return root, nil
		case "2":
			return os.UserHomeDir()
		default:
			return "", errors.New("请选择 1 或 2，也可直接传入 --scope")
		}
	default:
		return "", fmt.Errorf("无效的 --scope %q，请使用 project 或 user", scope)
	}
}

func defaultBinDir(windows bool) (string, error) {
	if windows {
		if local := os.Getenv("LOCALAPPDATA"); local != "" {
			return filepath.Join(local, "Programs", "tdle", "bin"), nil
		}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	if windows {
		return filepath.Join(home, "AppData", "Local", "Programs", "tdle", "bin"), nil
	}
	return filepath.Join(home, ".local", "bin"), nil
}

func printPathCommand(out io.Writer, dir string, windows bool) {
	if windows {
		fmt.Fprintf(out, "[Environment]::SetEnvironmentVariable('Path', (([Environment]::GetEnvironmentVariable('Path', 'User'), '%s') -join ';').TrimStart(';'), 'User')\n", strings.ReplaceAll(dir, "'", "''"))
		return
	}
	escape := strings.NewReplacer("\\", "\\\\", "\"", "\\\"", "$", "\\$", "`", "\\`")
	fmt.Fprintf(out, "export PATH=\"%s:$PATH\"\n", escape.Replace(dir))
}
