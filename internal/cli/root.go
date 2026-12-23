package cli

import (
	"fmt"
	"log/slog"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/spf13/cobra"

	"tracivra/internal/config"
	"tracivra/internal/target"
	"tracivra/internal/ui"
)

var version = "1.0.0-dev"

func New() *cobra.Command {
	var debug bool
	command := &cobra.Command{
		Use:           "tracivra [target]",
		Short:         "Inspect a domain or IP from your terminal",
		Version:       version,
		Args:          cobra.MaximumNArgs(1),
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			initial := ""
			if len(args) == 1 {
				initial = args[0]
				if _, err := target.Parse(initial); err != nil {
					return err
				}
			}
			settings, err := config.Load()
			if err != nil {
				return err
			}
			if debug {
				logger := slog.New(slog.NewTextHandler(cmd.ErrOrStderr(), nil))
				logger.Info("starting terminal interface", "version", cmd.Version)
			}
			_, err = tea.NewProgram(ui.New(initial, settings.Resolver), tea.WithContext(cmd.Context())).Run()
			return err
		},
	}
	command.Flags().BoolVar(&debug, "debug", false, "Log startup diagnostics to stderr")
	command.AddCommand(dnsCommand(), registrationCommand(false), registrationCommand(true), pingCommand(), pingResolversCommand(), traceCommand(), healthCommand(), tcpCommand())
	command.AddCommand(&cobra.Command{
		Use:   "validate <target>",
		Short: "Normalize a target without making a network request",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			result, err := target.Parse(args[0])
			if err != nil {
				return err
			}
			if result.IP.IsValid() {
				_, err = fmt.Fprintln(cmd.OutOrStdout(), result.IP)
				return err
			}
			_, err = fmt.Fprintln(cmd.OutOrStdout(), result.Name)
			return err
		},
	})
	return command
}
