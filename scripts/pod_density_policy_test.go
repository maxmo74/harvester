package scripts

import (
	"os/exec"
	"testing"

	"github.com/google/cel-go/cel"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

// Evaluate the actual rendered expression, not a second copy of the rule.
// This does not replace a live admission test of the binding and match conditions.
func TestPodDensityAdmission(t *testing.T) {
	data, err := exec.Command("helm", "template", "harvester", "../deploy/charts/harvester",
		"--show-only", "templates/validating-admission-policy.yaml").Output()
	require.NoError(t, err)
	var policy struct {
		Spec struct {
			Validations []struct{ Expression, Message string }
		}
	}
	require.NoError(t, yaml.Unmarshal(data, &policy))
	var expression string
	for _, v := range policy.Spec.Validations {
		if v.Message == "The per-node pod CIDR prefix is immutable." {
			expression = v.Expression
		}
	}
	require.NotEmpty(t, expression)
	env, err := cel.NewEnv(cel.Variable("oldObject", cel.DynType), cel.Variable("object", cel.DynType))
	require.NoError(t, err)
	ast, issues := env.Compile(expression)
	require.NoError(t, issues.Err())
	program, err := env.Program(ast)
	require.NoError(t, err)
	chart := func(value any) map[string]any {
		values := map[string]any{}
		if value != "no-parent" {
			promote := map[string]any{}
			if value != "omitted" {
				promote["nodeCIDRMaskSize"] = value
			}
			values["promote"] = promote
		}
		return map[string]any{"spec": map[string]any{"values": values}}
	}
	for _, tc := range []struct {
		old, next any
		allow     bool
	}{
		{"omitted", "omitted", true}, {"omitted", 24, true}, {24, "omitted", true},
		{nil, 24, true}, {22, 22, true}, {24, 22, false}, {22, 21, false},
		{22, "omitted", false}, {22, 24, false}, {22, nil, false},
		{22, "22", false}, {22, "no-parent", false},
	} {
		out, _, err := program.Eval(map[string]any{"oldObject": chart(tc.old), "object": chart(tc.next)})
		require.NoError(t, err)
		require.Equal(t, tc.allow, out.Value(), "%v -> %v", tc.old, tc.next)
	}
}
