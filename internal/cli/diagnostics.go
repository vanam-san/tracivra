package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/spf13/cobra"

	"tracivra/internal/diagnostic"
	"tracivra/internal/target"
)

func dnsCommand() *cobra.Command {
	var kind, resolver, transport string
	var asJSON bool
	command := &cobra.Command{
		Use:   "dns <target>",
		Short: "Look up DNS records",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			t, err := target.Parse(args[0])
			if err != nil {
				return err
			}
			result := diagnostic.LookupDNS(cmd.Context(), t, kind, resolver, transport)
			if err := writeResult(cmd, result, asJSON); err != nil {
				return err
			}
			if result.Error != "" || (result.Status != "NOERROR" && !strings.HasPrefix(result.Status, "OK")) {
				return fmt.Errorf("DNS lookup: %s", result.Status)
			}
			return nil
		},
	}
	command.Flags().StringVar(&kind, "type", "", "Record type (A for a hostname, PTR for an IP by default)")
	command.Flags().StringVar(&resolver, "resolver", "system", "system, google, cloudflare, quad9, an IP endpoint, or an https:// address with doh")
	command.Flags().StringVar(&transport, "transport", "udp", "udp, tcp, dot, or doh for public and custom resolvers")
	command.Flags().BoolVar(&asJSON, "json", false, "Write JSON output")
	var compareKind string
	var compareJSON bool
	var providers []string
	compare := &cobra.Command{
		Use:   "compare <target>",
		Short: "Send the same DNS question to selected resolvers",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			t, err := target.Parse(args[0])
			if err != nil {
				return err
			}
			if len(providers) == 0 || len(providers) > 8 {
				return fmt.Errorf("select between one and eight resolvers explicitly with --providers")
			}
			results := diagnostic.CompareDNS(cmd.Context(), t, compareKind, providers)
			summary := diagnostic.ComparisonSummary(results)
			if compareJSON {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(struct {
					Results []diagnostic.DNSResult `json:"results"`
					Summary string                 `json:"summary"`
				}{results, summary})
			}
			for _, result := range results {
				if err := writeResult(cmd, result, false); err != nil {
					return err
				}
				fmt.Fprintln(cmd.OutOrStdout())
			}
			_, err = fmt.Fprintln(cmd.OutOrStdout(), summary)
			return err
		},
	}
	compare.Flags().StringVar(&compareKind, "type", "", "Record type")
	compare.Flags().StringSliceVar(&providers, "providers", nil, "Recipients, e.g. google,cloudflare,quad9")
	compare.Flags().BoolVar(&compareJSON, "json", false, "Write JSON output")
	command.AddCommand(compare, benchmarkCommand(), delegationCommand())
	return command
}

type benchmarkResult struct {
	Resolver string                 `json:"resolver"`
	Queries  []diagnostic.DNSResult `json:"queries"`
	Min      string                 `json:"min,omitempty"`
	Mean     string                 `json:"mean,omitempty"`
	Median   string                 `json:"median,omitempty"`
	Max      string                 `json:"max,omitempty"`
}

func benchmarkCommand() *cobra.Command {
	var providers []string
	var kind string
	var count int
	var asJSON bool
	command := &cobra.Command{
		Use: "benchmark <target>", Short: "Repeat DNS queries and summarize observed timings", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			t, err := target.Parse(args[0])
			if err != nil {
				return err
			}
			if len(providers) < 1 || len(providers) > 4 || count < 1 || count > 20 {
				return fmt.Errorf("select one to four resolvers and 1–20 samples")
			}
			results := make([]benchmarkResult, len(providers))
			for sample := 0; sample < count; sample++ {
				if err := cmd.Context().Err(); err != nil {
					return err
				}
				for i, query := range diagnostic.CompareDNS(cmd.Context(), t, kind, providers) {
					results[i].Resolver = query.Resolver
					results[i].Queries = append(results[i].Queries, query)
				}
			}
			for i := range results {
				results[i].summarize()
			}
			if asJSON {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(results)
			}
			for _, result := range results {
				label := "DNS query RTT to resolver"
				if result.Resolver == "system" {
					label = "OS lookup elapsed time"
				}
				fmt.Fprintf(cmd.OutOrStdout(), "%s · %s\n", terminalText(result.Resolver), label)
				for i, query := range result.Queries {
					fmt.Fprintf(cmd.OutOrStdout(), "  #%d %s %s\n", i+1, query.Status, query.RTT)
				}
				if result.Min != "" {
					fmt.Fprintf(cmd.OutOrStdout(), "  min/mean/median/max: %s / %s / %s / %s\n", result.Min, result.Mean, result.Median, result.Max)
				}
			}
			return nil
		},
	}
	command.Flags().StringSliceVar(&providers, "providers", nil, "Resolvers to query explicitly")
	command.Flags().StringVar(&kind, "type", "", "Record type")
	command.Flags().IntVar(&count, "samples", 5, "Queries per resolver")
	command.Flags().BoolVar(&asJSON, "json", false, "Write JSON output")
	return command
}

func (r *benchmarkResult) summarize() {
	var times []time.Duration
	var sum time.Duration
	for _, query := range r.Queries {
		if query.Error != "" || (query.Status != "NOERROR" && !strings.HasPrefix(query.Status, "OK")) {
			continue
		}
		if elapsed, err := time.ParseDuration(query.RTT); err == nil {
			times = append(times, elapsed)
			sum += elapsed
		}
	}
	if len(times) == 0 {
		return
	}
	slices.Sort(times)
	n := len(times)
	r.Min, r.Max = times[0].String(), times[n-1].String()
	r.Mean, r.Median = (sum / time.Duration(n)).String(), ((times[(n-1)/2] + times[n/2]) / 2).String()
}

func registrationCommand(whoisOnly bool) *cobra.Command {
	name, help := "registration", "Look up public registration details with RDAP and WHOIS fallback"
	if whoisOnly {
		name, help = "whois", "Look up registration details over TCP WHOIS"
	}
	var raw, asJSON bool
	command := &cobra.Command{
		Use: name + " <target>", Short: help, Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			t, err := target.Parse(args[0])
			if err != nil {
				return err
			}
			if raw && asJSON {
				return fmt.Errorf("choose one of --raw or --json")
			}
			result, err := diagnostic.Registration(cmd.Context(), t, whoisOnly)
			if err != nil {
				if result.Notice != "" {
					return fmt.Errorf("%s; WHOIS failed: %w", result.Notice, err)
				}
				return err
			}
			if raw {
				body := string(result.RDAP)
				if body == "" {
					body = result.WHOIS
				}
				_, err = fmt.Fprintln(cmd.OutOrStdout(), terminalText(body))
				return err
			}
			return writeResult(cmd, result, asJSON)
		},
	}
	command.Flags().BoolVar(&raw, "raw", false, "Print the registration response")
	command.Flags().BoolVar(&asJSON, "json", false, "Write JSON output")
	return command
}

func pingCommand() *cobra.Command {
	options := diagnostic.DefaultPingOptions()
	var asJSON bool
	command := &cobra.Command{
		Use: "ping <target>", Short: "Measure local ICMP echo reachability", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			t, err := target.Parse(args[0])
			if err != nil {
				return err
			}
			result, err := diagnostic.Ping(cmd.Context(), t, options)
			if errors.Is(err, context.Canceled) && options.Continuous {
				err = nil
			}
			if err == nil || result.Sent > 0 {
				if writeErr := writeResult(cmd, result, asJSON); writeErr != nil {
					return writeErr
				}
			}
			if err == nil && result.Received == 0 {
				return fmt.Errorf("no ICMP replies received")
			}
			return err
		},
	}
	command.Flags().IntVar(&options.Count, "count", options.Count, "Number of probes")
	command.Flags().BoolVar(&options.Continuous, "continuous", false, "Ping until Ctrl+C, then print the summary")
	command.Flags().DurationVar(&options.Interval, "interval", options.Interval, "Delay between probes")
	command.Flags().DurationVar(&options.Timeout, "timeout", options.Timeout, "Timeout per probe")
	command.Flags().IntVar(&options.Size, "size", options.Size, "ICMP payload bytes")
	command.Flags().StringVar(&options.Family, "family", options.Family, "Address family (auto, 4, or 6)")
	command.Flags().StringVar(&options.Resolver, "resolver", options.Resolver, "Resolver used for hostname targets")
	command.Flags().BoolVar(&asJSON, "json", false, "Write JSON output")
	return command
}

func pingResolversCommand() *cobra.Command {
	options := diagnostic.DefaultPingOptions()
	var providers []string
	var asJSON bool
	command := &cobra.Command{
		Use: "ping-resolvers", Short: "Send local ICMP probes to selected public resolver IPs", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if len(providers) < 1 || len(providers) > 3 {
				return fmt.Errorf("select one to three resolvers with --providers")
			}
			type outcome struct {
				Provider string                `json:"provider"`
				Ping     diagnostic.PingResult `json:"ping"`
				Error    string                `json:"error,omitempty"`
			}
			hosts := make([]target.Target, len(providers))
			for i, provider := range providers {
				address, ok := diagnostic.ResolverIP(provider)
				if !ok {
					return fmt.Errorf("unknown resolver %q", provider)
				}
				hosts[i] = target.Target{IP: address}
			}
			results := make([]outcome, 0, len(hosts))
			failed := false
			for i, host := range hosts {
				ping, err := diagnostic.Ping(cmd.Context(), host, options)
				result := outcome{Provider: providers[i], Ping: ping}
				if err != nil {
					result.Error = err.Error()
				} else if ping.Received == 0 {
					result.Error = "no ICMP replies received"
				}
				failed = failed || result.Error != ""
				results = append(results, result)
				if !asJSON {
					fmt.Fprintf(cmd.OutOrStdout(), "%s (%s)\n", result.Provider, host.IP)
					if ping.Address != "" {
						if err := writeResult(cmd, ping, false); err != nil {
							return err
						}
					}
					if result.Error != "" {
						fmt.Fprintln(cmd.OutOrStdout(), terminalText(result.Error))
					}
				}
				if cmd.Context().Err() != nil {
					break
				}
			}
			if asJSON {
				if err := json.NewEncoder(cmd.OutOrStdout()).Encode(results); err != nil {
					return err
				}
			}
			if failed {
				return fmt.Errorf("one or more resolver probes failed")
			}
			return nil
		},
	}
	command.Flags().StringSliceVar(&providers, "providers", nil, "Recipients, e.g. google,cloudflare,quad9")
	command.Flags().IntVar(&options.Count, "count", options.Count, "Probes per resolver")
	command.Flags().BoolVar(&asJSON, "json", false, "Write JSON output")
	return command
}

func writeResult(cmd *cobra.Command, result fmt.Stringer, asJSON bool) error {
	if asJSON {
		return json.NewEncoder(cmd.OutOrStdout()).Encode(result)
	}
	_, err := fmt.Fprintln(cmd.OutOrStdout(), terminalText(result.String()))
	return err
}

func terminalText(text string) string {
	return strings.Map(func(r rune) rune {
		if r == '\r' || r == '\n' || r == '\t' {
			return r
		}
		if unicode.IsControl(r) || unicode.In(r, unicode.Cf) {
			return '�'
		}
		return r
	}, text)
}
