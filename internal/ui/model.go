package ui

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"unicode"

	tea "github.com/charmbracelet/bubbletea"

	"tracivra/internal/diagnostic"
	"tracivra/internal/target"
)

var tabs = [...]string{"Overview", "DNS Lookup", "Resolver Compare", "Registration", "Ping", "Settings / Help"}

type model struct {
	tab                   int
	input                 []rune
	editing               bool
	status                string
	resolver              string
	target                target.Target
	records               int
	lookupResolver        int
	results               [6]string
	registrationRaw       string
	showRaw               bool
	pingFamily            int
	cancel                context.CancelFunc
	job                   int
	width, height, scroll int
}

var recordTypes = [...]string{"A", "AAAA", "MX", "NS", "TXT", "CNAME", "SOA", "SRV", "CAA"}
var resolvers = [...]string{"system", "google", "cloudflare", "quad9"}
var families = [...]string{"auto", "4", "6"}

type completed struct {
	job, tab int
	text     string
	raw      string
}

type pingProgress struct {
	job    int
	text   string
	events <-chan tea.Msg
}

func readPingEvent(events <-chan tea.Msg) tea.Cmd {
	return func() tea.Msg { return <-events }
}

func New(initial, resolver string) tea.Model {
	m := model{input: []rune(initial), resolver: resolver, editing: initial == ""}
	if index := slices.Index(resolvers[:], resolver); index > 0 {
		m.lookupResolver = index
	}
	if initial != "" {
		m.validate()
	}
	return m
}

func (m model) Init() tea.Cmd { return nil }

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		return m, nil
	case completed:
		if msg.job == m.job && m.cancel != nil {
			m.cancel()
			m.cancel = nil
			m.results[msg.tab] = msg.text
			if msg.tab == 3 {
				m.registrationRaw = msg.raw
			}
		}
		return m, nil
	case pingProgress:
		if msg.job == m.job && m.cancel != nil {
			m.results[4] = msg.text
			return m, readPingEvent(msg.events)
		}
		return m, nil
	}
	key, ok := msg.(tea.KeyMsg)
	if !ok {
		return m, nil
	}
	if key.Type == tea.KeyCtrlC {
		m.stop()
		return m, tea.Quit
	}
	if m.editing {
		switch key.Type {
		case tea.KeyEnter:
			m.validate()
		case tea.KeyEsc, tea.KeyTab:
			m.editing = false
		case tea.KeyBackspace:
			if len(m.input) > 0 {
				m.input = m.input[:len(m.input)-1]
				m.resetTarget()
			}
		case tea.KeySpace:
			m.input = append(m.input, ' ')
			m.resetTarget()
		case tea.KeyRunes:
			for _, r := range key.Runes {
				if !unicode.IsControl(r) {
					m.input = append(m.input, r)
				}
			}
			m.resetTarget()
		}
		return m, nil
	}
	previousTab := m.tab
	switch key.String() {
	case "q":
		m.stop()
		return m, tea.Quit
	case "/":
		m.editing = true
	case "enter":
		if m.tab == 0 {
			m.editing = true
		} else {
			return m.start()
		}
	case "r":
		return m.start()
	case "esc":
		m.stop()
	case "t":
		if m.tab == 1 || m.tab == 2 {
			m.records = (m.records + 1) % len(recordTypes)
		}
	case "s":
		if m.tab == 1 {
			m.lookupResolver = (m.lookupResolver + 1) % len(resolvers)
		}
	case "v":
		if m.tab == 3 && m.registrationRaw != "" {
			m.showRaw = !m.showRaw
			m.scroll = 0
		}
	case "f":
		if m.tab == 4 {
			m.pingFamily = (m.pingFamily + 1) % len(families)
		}
	case "up":
		m.scroll = max(0, m.scroll-1)
	case "down":
		m.scroll = min(max(0, len(m.resultLines())-m.pageSize()), m.scroll+1)
	case "pgup":
		m.scroll = max(0, m.scroll-m.pageSize())
	case "pgdown":
		m.scroll = min(max(0, len(m.resultLines())-m.pageSize()), m.scroll+m.pageSize())
	case "tab":
		m.tab = (m.tab + 1) % len(tabs)
	case "shift+tab":
		m.tab = (m.tab + len(tabs) - 1) % len(tabs)
	case "1", "2", "3", "4", "5", "6":
		m.tab = int(key.String()[0] - '1')
	case "?":
		m.tab = len(tabs) - 1
	}
	if previousTab != m.tab {
		m.scroll = 0
	}
	return m, nil
}

func (m *model) stop() {
	if m.cancel != nil {
		m.cancel()
		m.cancel = nil
		for i, result := range m.results {
			if result == "Running…" {
				m.results[i] = "Cancelled"
			} else if strings.HasPrefix(result, "Running…\n") {
				m.results[i] = "Cancelled" + strings.TrimPrefix(result, "Running…")
			}
		}
	}
}

func (m *model) resetTarget() {
	m.stop()
	m.target = target.Target{}
	m.results = [6]string{}
	m.registrationRaw = ""
	m.showRaw = false
	m.status = ""
	m.scroll = 0
}

func (m model) record() string {
	if m.target.IP.IsValid() {
		return "PTR"
	}
	return recordTypes[m.records]
}

func (m model) start() (tea.Model, tea.Cmd) {
	if m.tab == 0 || m.tab == 5 || m.cancel != nil {
		return m, nil
	}
	if m.target.Name == "" && !m.target.IP.IsValid() {
		m.editing = true
		m.status = "Enter and validate a target first"
		return m, nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	m.cancel = cancel
	m.job++
	m.scroll = 0
	m.results[m.tab] = "Running…"
	if m.tab == 3 {
		m.registrationRaw = ""
		m.showRaw = false
	}
	job, tab, t, record := m.job, m.tab, m.target, m.record()
	resolver := resolvers[m.lookupResolver]
	family := families[m.pingFamily]
	if tab == 4 {
		options := diagnostic.DefaultPingOptions()
		options.Family = family
		return m, func() tea.Msg {
			events := make(chan tea.Msg, options.Count+1)
			go func() {
				defer close(events)
				result, err := diagnostic.RunPing(ctx, t, options, func(snapshot diagnostic.PingResult) {
					events <- pingProgress{job: job, text: "Running…\n" + snapshot.String(), events: events}
				})
				output := render(result, err)
				if err != nil && result.Sent > 0 {
					output = result.String() + "\n" + err.Error()
				}
				events <- completed{job: job, tab: tab, text: output}
			}()
			return <-events
		}
	}
	return m, func() tea.Msg {
		reply := completed{job: job, tab: tab}
		switch tab {
		case 1:
			reply.text = diagnostic.LookupDNS(ctx, t, record, resolver, "udp").String()
		case 2:
			results := diagnostic.CompareDNS(ctx, t, record, resolvers[1:])
			parts := make([]string, 0, len(results)+1)
			for _, result := range results {
				parts = append(parts, result.String())
			}
			parts = append(parts, diagnostic.ComparisonSummary(results))
			reply.text = strings.Join(parts, "\n\n")
		case 3:
			result, err := diagnostic.Registration(ctx, t, false)
			reply.text = render(result, err)
			if err != nil && result.Notice != "" {
				reply.text = result.Notice + "\nWHOIS failed: " + reply.text
			}
			reply.raw = result.WHOIS
			if len(result.RDAP) > 0 {
				reply.raw = string(result.RDAP)
			}
		}
		return reply
	}
}

func render(result fmt.Stringer, err error) string {
	if err != nil {
		return err.Error()
	}
	return result.String()
}

func (m *model) validate() {
	result, err := target.Parse(string(m.input))
	if err != nil {
		m.status = err.Error()
		return
	}
	m.target = result
	m.editing = false
	if result.IP.IsValid() {
		m.status = fmt.Sprintf("IP address: %s", result.IP)
		return
	}
	m.status = "Hostname: " + result.Name
}

func (m model) View() string {
	var screen strings.Builder
	fmt.Fprintf(&screen, "TRACIVRA\n\nTarget: %s", string(m.input))
	if m.editing {
		screen.WriteString("_")
	}
	fmt.Fprintf(&screen, "\n%s\n\n", m.status)
	for i, name := range tabs {
		marker := " "
		if m.tab == i {
			marker = ">"
		}
		fmt.Fprintf(&screen, "%s %d %s\n", marker, i+1, name)
	}
	switch m.tab {
	case 0:
		screen.WriteString("\nEnter a domain, hostname, URL, or IP address. Select a view to run a check.\n")
		for tab := 1; tab <= 4; tab++ {
			if result := m.results[tab]; result != "" {
				first, _, _ := strings.Cut(result, "\n")
				fmt.Fprintf(&screen, "%s: %s\n", tabs[tab], safeOutput(first))
			}
		}
	case 1:
		fmt.Fprintf(&screen, "\n%s via %s · Enter lookup · t record type · s resolver\n", m.record(), resolvers[m.lookupResolver])
	case 2:
		fmt.Fprintf(&screen, "\n%s · Enter sends this query to Google, Cloudflare and Quad9 · t record type\n", m.record())
	case 3:
		screen.WriteString("\nEnter looks up public registration data · v toggles raw response\n")
	case 4:
		fmt.Fprintf(&screen, "\nFamily %s · Enter sends four local ICMP probes · f changes family\n", families[m.pingFamily])
	case 5:
		fmt.Fprintf(&screen, "\nDefault resolver: %s · r rerun · Esc cancel · ↑/↓ scroll results\n", m.resolver)
	}
	if lines := m.resultLines(); len(lines) > 0 {
		size := m.pageSize()
		start := min(m.scroll, max(0, len(lines)-size))
		end := min(start+size, len(lines))
		fmt.Fprintf(&screen, "\n%s\n", strings.Join(lines[start:end], "\n"))
		if len(lines) > size {
			fmt.Fprintf(&screen, "Lines %d–%d of %d · ↑/↓ or PgUp/PgDn\n", start+1, end, len(lines))
		}
	}
	if m.editing {
		screen.WriteString("\nEnter validate · Esc leave target field · Ctrl+C quit\n")
	} else {
		screen.WriteString("\n/ edit target · Tab or 1–6 change view · ? help · q quit\n")
	}
	return screen.String()
}

func safeOutput(value string) string {
	return strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' {
			return r
		}
		if unicode.IsControl(r) || unicode.In(r, unicode.Cf) {
			return '�'
		}
		return r
	}, value)
}

func (m model) resultLines() []string {
	if m.tab == 0 || m.results[m.tab] == "" {
		return nil
	}
	width := m.width
	if width < 20 {
		width = 80
	}
	var output []string
	result := m.results[m.tab]
	if m.tab == 3 && m.showRaw {
		result = m.registrationRaw
	}
	text := strings.ReplaceAll(safeOutput(strings.ReplaceAll(result, "\r\n", "\n")), "\t", "  ")
	for _, line := range strings.Split(text, "\n") {
		runes := []rune(line)
		for len(runes) > width {
			output = append(output, string(runes[:width]))
			runes = runes[width:]
		}
		output = append(output, string(runes))
	}
	return output
}

func (m model) pageSize() int {
	if m.height == 0 {
		return 12
	}
	return max(2, m.height-17)
}
