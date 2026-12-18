# Gate A (static): oversight and tool policy over the parsed manifest.
# Input: the manifest as JSON. Output: data.aigovern.gate_a.violations (set of objects).
package aigovern.gate_a

import rego.v1

high_risk if input.system.risk_tier == "high-risk"

# Every write tool must declare an approval policy. Mode "never" on a write
# tool is allowed only for internal hand-offs declared in domain policy packs.

violations contains v if {
	some t in input.tools
	t.side_effect == "write"
	t.approval.mode == "never"
	not t.name in internal_handoffs
	high_risk
	v := {
		"rule": "A1-write-tool-needs-oversight",
		"tool": t.name,
		"message": sprintf("write tool %q has approval.mode=never in a high-risk system", [t.name]),
	}
}

# Tools that touch PII must not have write side effects to external systems
# without oversight.
violations contains v if {
	some t in input.tools
	"pii" in t.data_classes
	t.side_effect == "write"
	t.approval.mode == "never"
	v := {
		"rule": "A3-pii-write-needs-oversight",
		"tool": t.name,
		"message": sprintf("tool %q writes PII with no approval policy", [t.name]),
	}
}

# A high-risk system must declare at least one regulatory profile, so the
# evidence bundle knows which controls to map to.
violations contains v if {
	high_risk
	count(object.get(input.system, "regulatory_profiles", [])) == 0
	v := {
		"rule": "A4-high-risk-needs-profile",
		"tool": "",
		"message": "high-risk system declares no regulatory_profiles",
	}
}
