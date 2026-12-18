package aigovern.gate_a

import rego.v1

internal_handoffs contains "refer_to_underwriter" if {
 input.system.use_case == "credit_decisioning"
}

# Adverse decisions (tools that require adverse-action reasons) must always
# go to a human in a high-risk system.
violations contains v if {
	some t in input.tools
	"adverse_action_reasons" in t.requires
	t.approval.mode != "always"
	high_risk
	v := {
		"rule": "A2-adverse-decision-needs-human",
		"tool": t.name,
		"message": sprintf("adverse-decision tool %q must use approval.mode=always (got %q)", [t.name, t.approval.mode]),
	}
}
