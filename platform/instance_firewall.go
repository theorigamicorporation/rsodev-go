package platform

import "context"

// Directions of a firewall rule.
const (
	FirewallIn  = "IN"
	FirewallOut = "OUT"
)

// What a firewall rule or a default policy does with traffic. FirewallReject
// answers the sender, FirewallDrop does not.
const (
	FirewallAccept = "ACCEPT"
	FirewallDrop   = "DROP"
	FirewallReject = "REJECT"
)

// Protocols a firewall rule can match.
const (
	FirewallTCP    = "TCP"
	FirewallUDP    = "UDP"
	FirewallICMP   = "ICMP"
	FirewallICMPv6 = "ICMPV6"
)

// FirewallRule is a rule of an instance's firewall as it is written. A nil
// field matches anything.
type FirewallRule struct {
	Direction string  `json:"direction"`
	Action    string  `json:"action"`
	Protocol  *string `json:"protocol"`
	// Source and Dest are literal addresses or networks, comma-separated, all
	// of one family.
	Source *string `json:"source"`
	Dest   *string `json:"dest"`
	// DestPorts and SourcePorts are ports and from:to ranges, comma-separated.
	// They need TCP or UDP.
	DestPorts   *string `json:"dport"`
	SourcePorts *string `json:"sport"`
	Comment     *string `json:"comment"`
	Enabled     bool    `json:"enabled"`
}

// HeldFirewallRule is a rule in the list of an instance.
type HeldFirewallRule struct {
	FirewallRule
	// Position is the rule's place in the list, from 0 at the top.
	Position int `json:"pos"`
	// Editable is false for a rule an administrator set with features this
	// API does not offer. It cannot be changed, moved or deleted, and
	// Direction and Action may be empty; Description tells it in one line.
	Editable    bool    `json:"editable"`
	Description *string `json:"description"`
}

// InstanceFirewall is the firewall of an instance.
type InstanceFirewall struct {
	InstanceID int `json:"vmid"`
	// Enabled says whether the rules and policies are applied at all.
	Enabled bool `json:"enabled"`
	// PolicyIn and PolicyOut are for the traffic no rule matches.
	PolicyIn  string `json:"policyIn"`
	PolicyOut string `json:"policyOut"`
	// OptionsDigest is the version of Enabled and the policies.
	OptionsDigest *string `json:"optionsDigest"`
	// Rules are matched top to bottom; the first that matches decides.
	Rules []HeldFirewallRule `json:"rules"`
	// RulesDigest is the version of the list: every change of a rule names
	// it. nil while there are no rules.
	RulesDigest *string `json:"rulesDigest"`
	// SiteFirewallEnabled false means that no rule of any instance is
	// applied; nil that the platform could not tell.
	SiteFirewallEnabled *bool `json:"siteFirewallEnabled"`
}

const instanceFirewallFields = `vmid enabled policyIn policyOut optionsDigest rulesDigest siteFirewallEnabled rules { pos editable enabled direction action protocol source dest dport sport comment description }`

// GetInstanceFirewall returns the firewall of an instance. Every instance has
// one; it is off until it is turned on.
func (c *Client) GetInstanceFirewall(ctx context.Context, instance int) (*InstanceFirewall, error) {
	var out struct {
		Firewall InstanceFirewall `json:"instanceFirewall"`
	}
	err := c.Do(ctx, `query($vmid: Int!) { instanceFirewall(vmid: $vmid) { `+instanceFirewallFields+` } }`, map[string]any{"vmid": instance}, &out)
	if err != nil {
		return nil, err
	}
	return &out.Firewall, nil
}

// FirewallOptions change an instance's firewall; what is nil stays as it is.
type FirewallOptions struct {
	Enabled   *bool   `json:"enabled,omitempty"`
	PolicyIn  *string `json:"policyIn,omitempty"`
	PolicyOut *string `json:"policyOut,omitempty"`
	// Digest is the OptionsDigest the change was made from: it is refused
	// with a conflict when the options changed since. nil does not check.
	Digest *string `json:"digest,omitempty"`
}

// SetInstanceFirewallOptions turns the firewall on or off and sets its
// default policies.
func (c *Client) SetInstanceFirewallOptions(ctx context.Context, instance int, in FirewallOptions) (*InstanceFirewall, error) {
	return c.changeFirewall(ctx, `mutation($vmid: Int!, $input: InstanceFirewallOptionsInput!) { changed: setInstanceFirewallOptions(vmid: $vmid, input: $input) { `+instanceFirewallFields+` } }`,
		map[string]any{"vmid": instance, "input": in})
}

// AddFirewallRule adds a rule at the top of the list. A rule that is at the
// top already is not added again. MoveFirewallRule puts it where it belongs.
func (c *Client) AddFirewallRule(ctx context.Context, instance int, rule FirewallRule) (*InstanceFirewall, error) {
	return c.changeFirewall(ctx, `mutation($vmid: Int!, $rule: InstanceFirewallRuleInput!) { changed: addInstanceFirewallRule(vmid: $vmid, rule: $rule) { `+instanceFirewallFields+` } }`,
		map[string]any{"vmid": instance, "rule": rule})
}

// UpdateFirewallRule replaces the rule at a position. digest is the
// RulesDigest the position was read with: the change is refused with a
// conflict when the list changed since.
func (c *Client) UpdateFirewallRule(ctx context.Context, instance, position int, digest string, rule FirewallRule) (*InstanceFirewall, error) {
	return c.changeFirewall(ctx, `mutation($vmid: Int!, $pos: Int!, $digest: String!, $rule: InstanceFirewallRuleInput!) { changed: updateInstanceFirewallRule(vmid: $vmid, pos: $pos, digest: $digest, rule: $rule) { `+instanceFirewallFields+` } }`,
		map[string]any{"vmid": instance, "pos": position, "digest": digest, "rule": rule})
}

// DeleteFirewallRule deletes the rule at a position. digest as in
// UpdateFirewallRule.
func (c *Client) DeleteFirewallRule(ctx context.Context, instance, position int, digest string) (*InstanceFirewall, error) {
	return c.changeFirewall(ctx, `mutation($vmid: Int!, $pos: Int!, $digest: String!) { changed: deleteInstanceFirewallRule(vmid: $vmid, pos: $pos, digest: $digest) { `+instanceFirewallFields+` } }`,
		map[string]any{"vmid": instance, "pos": position, "digest": digest})
}

// MoveFirewallRule moves the rule at a position so that it ends up at
// position to. digest as in UpdateFirewallRule.
func (c *Client) MoveFirewallRule(ctx context.Context, instance, position, to int, digest string) (*InstanceFirewall, error) {
	return c.changeFirewall(ctx, `mutation($vmid: Int!, $pos: Int!, $to: Int!, $digest: String!) { changed: moveInstanceFirewallRule(vmid: $vmid, pos: $pos, to: $to, digest: $digest) { `+instanceFirewallFields+` } }`,
		map[string]any{"vmid": instance, "pos": position, "to": to, "digest": digest})
}

func (c *Client) changeFirewall(ctx context.Context, document string, variables map[string]any) (*InstanceFirewall, error) {
	var out struct {
		Firewall InstanceFirewall `json:"changed"`
	}
	if err := c.Do(ctx, document, variables, &out); err != nil {
		return nil, err
	}
	return &out.Firewall, nil
}
