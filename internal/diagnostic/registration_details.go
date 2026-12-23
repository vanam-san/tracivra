package diagnostic

import (
	"encoding/json"
	"slices"
	"strings"
)

// RegistrationDetails holds the fields people look for first. Empty means the
// source did not publish the field; Redacted means it said it was withheld.
type RegistrationDetails struct {
	Name          string   `json:"name,omitempty"`
	Handle        string   `json:"handle,omitempty"`
	Registrar     string   `json:"registrar,omitempty"`
	Status        []string `json:"status,omitempty"`
	Created       string   `json:"created,omitempty"`
	Updated       string   `json:"updated,omitempty"`
	Expires       string   `json:"expires,omitempty"`
	NameServers   []string `json:"name_servers,omitempty"`
	DNSSEC        string   `json:"dnssec,omitempty"`
	Registrant    string   `json:"registrant,omitempty"`
	Redacted      bool     `json:"registrant_redacted,omitempty"`
	AbuseContact  string   `json:"abuse_contact,omitempty"`
	NetworkRange  string   `json:"network_range,omitempty"`
	NetworkRegion string   `json:"country,omitempty"`
}

type rdapEntity struct {
	Roles    []string          `json:"roles"`
	Handle   string            `json:"handle"`
	VCard    []json.RawMessage `json:"vcardArray"`
	Entities []rdapEntity      `json:"entities"`
}

func parseRDAP(raw json.RawMessage) *RegistrationDetails {
	var object struct {
		LDHName     string   `json:"ldhName"`
		Name        string   `json:"name"`
		Handle      string   `json:"handle"`
		Status      []string `json:"status"`
		Start       string   `json:"startAddress"`
		End         string   `json:"endAddress"`
		Country     string   `json:"country"`
		Events      []struct{ EventAction, EventDate string }
		Nameservers []struct {
			LDHName string `json:"ldhName"`
		}
		SecureDNS *struct {
			DelegationSigned *bool `json:"delegationSigned"`
		} `json:"secureDNS"`
		Entities []rdapEntity `json:"entities"`
		Redacted []struct {
			Name struct{ Type, Description string }
		} `json:"redacted"`
	}
	if json.Unmarshal(raw, &object) != nil {
		return nil
	}
	details := &RegistrationDetails{Name: strings.ToLower(object.LDHName), Handle: object.Handle, Status: object.Status, NetworkRegion: object.Country}
	if details.Name == "" {
		details.Name = object.Name
	}
	if object.Start != "" {
		details.NetworkRange = object.Start + " – " + object.End
	}
	for _, event := range object.Events {
		switch event.EventAction {
		case "registration":
			details.Created = event.EventDate
		case "last changed":
			details.Updated = event.EventDate
		case "expiration":
			details.Expires = event.EventDate
		}
	}
	for _, server := range object.Nameservers {
		details.NameServers = append(details.NameServers, strings.ToLower(server.LDHName))
	}
	if object.SecureDNS != nil && object.SecureDNS.DelegationSigned != nil {
		details.DNSSEC = "unsigned"
		if *object.SecureDNS.DelegationSigned {
			details.DNSSEC = "signed"
		}
	}
	visitEntities(object.Entities, 0, func(entity rdapEntity) {
		name, email := vcard(entity.VCard)
		if slices.Contains(entity.Roles, "registrar") && details.Registrar == "" {
			details.Registrar = first(name, entity.Handle)
		}
		if slices.Contains(entity.Roles, "registrant") && details.Registrant == "" {
			details.Registrant = name
		}
		if slices.Contains(entity.Roles, "abuse") && details.AbuseContact == "" {
			details.AbuseContact = email
		}
	})
	for _, field := range object.Redacted {
		if strings.Contains(strings.ToLower(field.Name.Type+field.Name.Description), "registrant") {
			details.Redacted = true
		}
	}
	if strings.Contains(strings.ToLower(details.Registrant), "redacted") {
		details.Registrant, details.Redacted = "", true
	}
	return details
}

func visitEntities(entities []rdapEntity, depth int, visit func(rdapEntity)) {
	if depth > 3 {
		return
	}
	for _, entity := range entities {
		visit(entity)
		visitEntities(entity.Entities, depth+1, visit)
	}
}

// vcard reads the name and email from jCard's ["vcard", [[name, params, type, value]…]].
func vcard(raw []json.RawMessage) (name, email string) {
	if len(raw) != 2 {
		return "", ""
	}
	var properties [][]json.RawMessage
	if json.Unmarshal(raw[1], &properties) != nil {
		return "", ""
	}
	for _, property := range properties {
		var key, value string
		if len(property) < 4 || json.Unmarshal(property[0], &key) != nil || json.Unmarshal(property[3], &value) != nil {
			continue
		}
		switch {
		case key == "fn" || (key == "org" && name == ""):
			name = first(value, name)
		case key == "email" && email == "":
			email = value
		}
	}
	return name, email
}

// parseWhois reads common labels only. Registrar formats vary, so the raw text stays authoritative.
func parseWhois(body string) *RegistrationDetails {
	details := &RegistrationDetails{}
	set := func(field *string, value string) {
		if *field == "" {
			*field = value
		}
	}
	for _, line := range strings.Split(body, "\n") {
		key, value, ok := strings.Cut(line, ":")
		value = strings.TrimSpace(value)
		if !ok || value == "" {
			continue
		}
		switch strings.ToLower(strings.TrimSpace(key)) {
		case "domain name", "domain":
			set(&details.Name, strings.ToLower(value))
		case "registrar":
			set(&details.Registrar, value)
		case "creation date", "created", "registered on":
			set(&details.Created, value)
		case "updated date", "last-modified", "changed", "last updated":
			set(&details.Updated, value)
		case "registry expiry date", "registrar registration expiration date", "expiry date", "paid-till":
			set(&details.Expires, value)
		case "name server", "nserver":
			details.NameServers = append(details.NameServers, strings.ToLower(strings.Fields(value)[0]))
		case "domain status", "status":
			details.Status = append(details.Status, strings.Fields(value)[0])
		case "dnssec":
			set(&details.DNSSEC, value)
		case "registrant organization", "registrant name", "registrant":
			if strings.Contains(strings.ToLower(value), "redacted") {
				details.Redacted = true
			} else {
				set(&details.Registrant, value)
			}
		case "registrar abuse contact email", "orgabuseemail", "abuse-mailbox":
			set(&details.AbuseContact, value)
		case "netrange", "inetnum", "inet6num":
			set(&details.NetworkRange, value)
		case "country":
			set(&details.NetworkRegion, value)
		}
	}
	return details
}

func first(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}
