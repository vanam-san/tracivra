package cli

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"tracivra/internal/diagnostic"
	"tracivra/internal/target"
)

func delegationCommand() *cobra.Command {
	var kind string
	var asJSON bool
	command := &cobra.Command{
		Use: "trace <domain>", Short: "Follow name server referrals from the root", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			t, err := target.Parse(args[0])
			if err != nil {
				return err
			}
			result, err := diagnostic.TraceDelegation(cmd.Context(), t, kind)
			if len(result.Steps) > 0 {
				err = errors.Join(writeResult(cmd, result, asJSON), err)
			}
			return err
		},
	}
	command.Flags().StringVar(&kind, "type", "A", "Record type")
	command.Flags().BoolVar(&asJSON, "json", false, "Write JSON output")
	return command
}

func traceCommand() *cobra.Command {
	options := diagnostic.DefaultRouteOptions()
	var asJSON bool
	command := &cobra.Command{
		Use: "trace <target>", Short: "Trace the ICMP route from this computer", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			t, err := target.Parse(args[0])
			if err != nil {
				return err
			}
			result, err := diagnostic.TraceRoute(cmd.Context(), t, options, nil)
			if len(result.Hops) > 0 {
				err = errors.Join(writeResult(cmd, result, asJSON), err)
			}
			return err
		},
	}
	command.Flags().IntVar(&options.MaxHops, "max-hops", options.MaxHops, "Highest hop limit to try")
	command.Flags().IntVar(&options.Probes, "probes", options.Probes, "Probes per hop")
	command.Flags().DurationVar(&options.Timeout, "timeout", options.Timeout, "Timeout per probe")
	command.Flags().StringVar(&options.Family, "family", options.Family, "Address family (auto, 4, or 6)")
	command.Flags().StringVar(&options.Resolver, "resolver", options.Resolver, "Resolver used for hostname targets")
	command.Flags().BoolVar(&asJSON, "json", false, "Write JSON output")
	return command
}

func healthCommand() *cobra.Command {
	var selectors []string
	var asJSON bool
	command := &cobra.Command{
		Use: "health <domain>", Short: "Check email records, the website certificate, delegation, and DNSSEC", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			t, err := target.Parse(args[0])
			if err != nil {
				return err
			}
			result, err := diagnostic.Health(cmd.Context(), t, selectors)
			if err != nil {
				return err
			}
			if err := writeResult(cmd, result, asJSON); err != nil {
				return err
			}
			if failed := result.Count(diagnostic.CheckFail); failed > 0 {
				return fmt.Errorf("%d health check(s) failed", failed)
			}
			return nil
		},
	}
	command.Flags().StringSliceVar(&selectors, "dkim-selector", nil, "DKIM selector to check as well as the common ones (repeatable)")
	command.Flags().BoolVar(&asJSON, "json", false, "Write JSON output")
	return command
}

func tcpCommand() *cobra.Command {
	var port int
	var family, resolver string
	var asJSON bool
	command := &cobra.Command{
		Use: "tcp <target>", Short: "Measure TCP connect time to one port (not ICMP ping)", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			t, err := target.Parse(args[0])
			if err != nil {
				return err
			}
			result, err := diagnostic.TCPConnect(cmd.Context(), t, port, family, resolver)
			if err != nil {
				return err
			}
			if err := writeResult(cmd, result, asJSON); err != nil {
				return err
			}
			if result.Status != "connected" {
				return fmt.Errorf("TCP connect: %s", result.Status)
			}
			return nil
		},
	}
	command.Flags().IntVar(&port, "port", 443, "TCP port")
	command.Flags().StringVar(&family, "family", "auto", "Address family (auto, 4, or 6)")
	command.Flags().StringVar(&resolver, "resolver", "system", "Resolver used for hostname targets")
	command.Flags().BoolVar(&asJSON, "json", false, "Write JSON output")
	return command
}
