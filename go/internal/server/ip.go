// Package server ports the gallery HTTP server contracts. The address
// whitelist is the first gate: its rules decide every request.
package server

import (
	"math"
	"regexp"
	"slices"
	"strings"

	"github.com/reveries-gallery/reveries/go/internal/common"
)

const localIPv6Prefix = "::ffff:"

var networkPattern = regexp.MustCompile(
	`^\d{1,3}(\.\d{1,3}(\.\d{1,3}(\.\d{1,3})?)?)?(/\d{1,2})?$`,
)

// WhitelistRule is one compiled allow or deny rule.
type WhitelistRule struct {
	Type  string
	Value string
	// NetworkPrefix and NetworkMask are JavaScript numbers: the mask of an
	// unmasked network is the unsigned 4294967295, while a masked one is a
	// negative signed 32-bit value.
	NetworkPrefix float64
	NetworkMask   float64
}

// DefaultIPWhitelistRules allows the loopback network and denies the rest.
func DefaultIPWhitelistRules() []Rule {
	return []Rule{
		{Type: "allow", Value: "127/8"},
		{Type: "deny", Value: "all"},
	}
}

// Rule is a configured whitelist rule before compilation.
type Rule struct {
	Type  string
	Value string
}

// ipToInt converts a dotted address to a number. An address without exactly
// four parts yields false, which the caller compares as zero.
func ipToInt(ip string) (float64, bool) {
	ip = strings.TrimPrefix(ip, localIPv6Prefix)

	parts := strings.Split(ip, ".")
	if len(parts) != 4 {
		return 0, false
	}

	// reduce without an initial value starts from the first part, so the
	// first multiplication coerces that string to a number.
	result := common.JSToNumber(parts[0])
	for _, part := range parts[1:] {
		result = result*256 + common.JSToNumber(part)
	}
	return result, true
}

// maskToInt builds a network mask. A mask of zero shifts by 32, which the
// shift count mask turns into a shift by zero, so the result stays -1.
func maskToInt(mask float64) float64 {
	return common.ShiftLeft(-1, 32-math.Min(32, mask))
}

// network compiles a value such as 10.1/16 into its prefix and mask.
func network(value string) (float64, float64) {
	address, mask, hasMask := strings.Cut(value, "/")

	parts := strings.Split(address, ".")
	for len(parts) < 4 {
		parts = append(parts, "0")
	}
	number, _ := ipToInt(strings.Join(parts, "."))

	networkMask := float64(math.MaxUint32)
	if hasMask && mask != "" {
		networkMask = maskToInt(common.JSToNumber(mask))
	}
	return common.BitwiseAnd(number, networkMask), networkMask
}

// IsRuleValue reports whether a rule value is one the whitelist understands:
// all, localhost or an IPv4 network.
func IsRuleValue(value string) bool {
	return value == "all" || value == "localhost" || networkPattern.MatchString(value)
}

// CompileRules turns configured rules into matchable ones. A value that is
// neither a network nor localhost matches nothing but the zero address.
func CompileRules(rules []Rule) []WhitelistRule {
	compiled := make([]WhitelistRule, len(rules))
	for index, rule := range rules {
		var prefix, mask float64
		switch {
		case networkPattern.MatchString(rule.Value):
			prefix, mask = network(rule.Value)
		case rule.Value == "localhost":
			prefix, mask = network("127/8")
		default:
			prefix, mask = 0, -1
		}
		compiled[index] = WhitelistRule{
			Type:          rule.Type,
			Value:         rule.Value,
			NetworkPrefix: prefix,
			NetworkMask:   mask,
		}
	}
	return compiled
}

// CompileTrusted turns the configured trusted proxy networks into matchable
// rules.
func CompileTrusted(networks []string) []WhitelistRule {
	rules := make([]Rule, len(networks))
	for index, value := range networks {
		rules[index] = Rule{Type: "allow", Value: value}
	}
	return CompileRules(rules)
}

func (rule WhitelistRule) matches(number float64) bool {
	return rule.Value == "all" ||
		common.BitwiseAnd(rule.NetworkMask, number) == rule.NetworkPrefix
}

// IsWhitelistIP reports whether an address passes the rules. The first
// matching rule decides, and an address matching no rule is allowed.
func IsWhitelistIP(rules []WhitelistRule, ip string) bool {
	number, _ := ipToInt(ip)

	for _, rule := range rules {
		if rule.matches(number) {
			return rule.Type == "allow"
		}
	}
	return true
}

func isTrusted(trusted []WhitelistRule, ip string) bool {
	number, valid := ipToInt(ip)
	if !valid {
		return false
	}
	return slices.ContainsFunc(trusted, func(rule WhitelistRule) bool {
		return rule.matches(number)
	})
}
