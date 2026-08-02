package server

import (
	"math"
	"testing"
)

func TestDefaultIPWhitelistRulesAllowLoopback(t *testing.T) {
	rules := CompileRules(DefaultIPWhitelistRules())

	allowed := []string{"127.0.0.1", "127.1.2.3", "::ffff:127.0.0.1"}
	for _, ip := range allowed {
		if !IsWhitelistIP(rules, ip) {
			t.Errorf("%s denied by the default rules", ip)
		}
	}

	denied := []string{"8.8.8.8", "10.0.0.1", "192.168.1.5", "0.0.0.0"}
	for _, ip := range denied {
		if IsWhitelistIP(rules, ip) {
			t.Errorf("%s allowed by the default rules", ip)
		}
	}
}

func TestCompileRulesBuildsNetworkPrefixes(t *testing.T) {
	tests := []struct {
		value  string
		prefix float64
		mask   float64
	}{
		{value: "127/8", prefix: 2130706432, mask: -16777216},
		{value: "10/8", prefix: 167772160, mask: -16777216},
		{value: "10.0/16", prefix: 167772160, mask: -65536},
		{value: "192.168.1.0/24", prefix: -1062731520, mask: -256},
		{value: "127.0.0.1", prefix: 2130706433, mask: math.MaxUint32},
		{value: "localhost", prefix: 2130706432, mask: -16777216},
		// A mask of zero shifts by 32, which the shift count mask turns into
		// no shift at all, so the mask stays -1 rather than becoming 0.
		{value: "1/0", prefix: 16777216, mask: -1},
		{value: "unknown", prefix: 0, mask: -1},
		{value: "all", prefix: 0, mask: -1},
	}

	for _, test := range tests {
		compiled := CompileRules([]Rule{{Type: "allow", Value: test.value}})
		if len(compiled) != 1 {
			t.Fatalf("%s: compiled %d rules", test.value, len(compiled))
		}
		if compiled[0].NetworkPrefix != test.prefix {
			t.Errorf("%s: prefix = %v, want %v",
				test.value, compiled[0].NetworkPrefix, test.prefix)
		}
		if compiled[0].NetworkMask != test.mask {
			t.Errorf("%s: mask = %v, want %v",
				test.value, compiled[0].NetworkMask, test.mask)
		}
	}
}

func TestIsWhitelistIPUsesTheFirstMatchingRule(t *testing.T) {
	tests := []struct {
		label string
		rules []Rule
		ip    string
		want  bool
	}{
		{
			label: "first rule wins over a later allow",
			rules: []Rule{{"deny", "10/8"}, {"allow", "all"}},
			ip:    "10.0.0.1",
		},
		{
			label: "a later allow still applies to other addresses",
			rules: []Rule{{"deny", "10/8"}, {"allow", "all"}},
			ip:    "8.8.8.8",
			want:  true,
		},
		{
			label: "an empty rule set allows everything",
			ip:    "8.8.8.8",
			want:  true,
		},
		{
			label: "an unmatched address is allowed",
			rules: []Rule{{"deny", "10/8"}},
			ip:    "8.8.8.8",
			want:  true,
		},
		{
			label: "a subnet rule matches inside its range",
			rules: []Rule{{"allow", "192.168.1.0/24"}, {"deny", "all"}},
			ip:    "192.168.1.200",
			want:  true,
		},
		{
			label: "a subnet rule rejects outside its range",
			rules: []Rule{{"allow", "192.168.1.0/24"}, {"deny", "all"}},
			ip:    "192.168.2.200",
		},
		{
			label: "the ipv4 mapped prefix is stripped",
			rules: []Rule{{"allow", "10/8"}, {"deny", "all"}},
			ip:    "::ffff:10.1.2.3",
			want:  true,
		},
		{
			// An address that is not four parts becomes false, which compares
			// as the zero address.
			label: "an unparsable address matches the zero network",
			rules: []Rule{{"allow", "0/0"}},
			ip:    "not-an-ip",
			want:  true,
		},
		{
			label: "an unparsable address is denied by a loopback rule",
			rules: []Rule{{"allow", "127/8"}, {"deny", "all"}},
			ip:    "not-an-ip",
		},
	}

	for _, test := range tests {
		rules := CompileRules(test.rules)
		if got := IsWhitelistIP(rules, test.ip); got != test.want {
			t.Errorf("%s: IsWhitelistIP(%q) = %v, want %v",
				test.label, test.ip, got, test.want)
		}
	}
}

func TestIPToIntRejectsMalformedAddresses(t *testing.T) {
	if _, ok := ipToInt("1.2.3"); ok {
		t.Error("three part address accepted")
	}
	if _, ok := ipToInt("1.2.3.4.5"); ok {
		t.Error("five part address accepted")
	}

	value, ok := ipToInt("0.0.1.0")
	if !ok || value != 256 {
		t.Errorf("0.0.1.0 = %v/%v, want 256", value, ok)
	}
	value, _ = ipToInt("255.255.255.255")
	if value != 4294967295 {
		t.Errorf("255.255.255.255 = %v, want 4294967295", value)
	}

	// A non numeric part poisons the whole address.
	if value, _ := ipToInt("1.x.3.4"); !math.IsNaN(value) {
		t.Errorf("1.x.3.4 = %v, want NaN", value)
	}
}

func TestMaskToIntMasksTheShiftCount(t *testing.T) {
	tests := []struct {
		mask float64
		want float64
	}{
		{mask: 0, want: -1},
		{mask: 1, want: -2147483648},
		{mask: 8, want: -16777216},
		{mask: 16, want: -65536},
		{mask: 24, want: -256},
		{mask: 32, want: -1},
		{mask: 33, want: -1},
		{mask: 99, want: -1},
	}

	for _, test := range tests {
		if got := maskToInt(test.mask); got != test.want {
			t.Errorf("maskToInt(%v) = %v, want %v", test.mask, got, test.want)
		}
	}
}
