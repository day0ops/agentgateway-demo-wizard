package scenarios

import (
	"encoding/json"
	"testing"
)

func TestRegistryIncludesPillar1Routing(t *testing.T) {
	reg := Registry()
	if len(reg) != 8 {
		t.Fatalf("expected 8 pillars (intro, routing, auth, guardrails, cost, agent, tenants, wrap), got %d", len(reg))
	}

	routing := reg[1]
	if routing.ID != "routing" {
		t.Fatalf("expected pillar[1].ID 'routing', got %q", routing.ID)
	}
	if len(routing.Steps) != 5 {
		t.Fatalf("expected 5 routing steps, got %d", len(routing.Steps))
	}

	wantStepIDs := []string{"routing-by-name", "routing-dynamic", "routing-fallback", "routing-virtual", "routing-streaming"}
	for i, want := range wantStepIDs {
		if routing.Steps[i].ID != want {
			t.Fatalf("expected step[%d].ID %q, got %q", i, want, routing.Steps[i].ID)
		}
	}
}

func TestRoutingPoliciesAreReadOnlyAndNeverApply(t *testing.T) {
	routing := Registry()[1]

	wantViewRefNames := map[string][]string{
		"routing-by-name":  {"routing-by-name-openai", "routing-by-name-anthropic"},
		"routing-dynamic":  {"routing-dynamic-fast", "routing-dynamic-premium"},
		"routing-fallback": {"routing-fallback"},
		"routing-virtual":  {"routing-virtual-auto", "routing-virtual-fast", "routing-virtual-premium"},
	}
	wantResources := map[string]string{"routing-virtual": "agentgatewaymodels"}

	for _, step := range routing.Steps {
		want, hasPolicy := wantViewRefNames[step.ID]
		if !hasPolicy {
			continue // routing-streaming has no policy of its own
		}
		if len(step.Policies) != 1 {
			t.Fatalf("step %q: expected exactly 1 policy, got %d", step.ID, len(step.Policies))
		}
		p := step.Policies[0]

		if !p.ReadOnly {
			t.Fatalf("step %q: expected policy to be ReadOnly", step.ID)
		}
		if p.ManifestPath != "" {
			t.Fatalf("step %q: expected empty ManifestPath on a read-only policy, got %q", step.ID, p.ManifestPath)
		}

		if len(p.ViewRefs) != len(want) {
			t.Fatalf("step %q: expected %d ViewRefs, got %d", step.ID, len(want), len(p.ViewRefs))
		}
		wantResource, ok := wantResources[step.ID]
		if !ok {
			wantResource = "enterpriseagentgatewaybackends"
		}
		for i, name := range want {
			if p.ViewRefs[i].Name != name {
				t.Fatalf("step %q: ViewRefs[%d].Name = %q, want %q", step.ID, i, p.ViewRefs[i].Name, name)
			}
			if p.ViewRefs[i].GVR.Resource != wantResource {
				t.Fatalf("step %q: ViewRefs[%d].GVR.Resource = %q, want %q", step.ID, i, p.ViewRefs[i].GVR.Resource, wantResource)
			}
		}

		docs, err := p.Render(ManifestParams{Namespace: "agentgateway-system"})
		if err != nil {
			t.Fatalf("step %q: Render errored: %v", step.ID, err)
		}
		if docs != nil {
			t.Fatalf("step %q: expected a read-only policy to render nothing, got %v", step.ID, docs)
		}
	}
}

func TestVirtualModelPresetsAlwaysAskForAuto(t *testing.T) {
	for _, step := range Registry()[1].Steps {
		if step.ID != "routing-virtual" {
			continue
		}
		if len(step.Presets) != 2 {
			t.Fatalf("expected an easy and a hard preset, got %d", len(step.Presets))
		}
		for _, p := range step.Presets {
			var body struct {
				Model string `json:"model"`
			}
			if err := json.Unmarshal([]byte(p.Body), &body); err != nil {
				t.Fatalf("preset %q: invalid body: %v", p.ID, err)
			}
			if body.Model != "auto" {
				t.Errorf("preset %q: model = %q, want auto", p.ID, body.Model)
			}
			if p.Path != "/chat/auto/v1/chat/completions" {
				t.Errorf("preset %q: path = %q", p.ID, p.Path)
			}
		}
		return
	}
	t.Fatal("routing-virtual step not found")
}

// The gateway routes /chat/by-name on the body's model field, so a header
// naming the model would only mislead the presenter.
func TestByNamePresetsSelectModelInBodyOnly(t *testing.T) {
	want := map[string]string{
		"ask-gpt-4o-mini": "gpt-4o-mini",
		"ask-claude":      "claude-sonnet-5",
		"ask-streaming":   "gpt-4o-mini",
	}
	seen := 0
	for _, step := range Registry()[1].Steps {
		for _, p := range step.Presets {
			if p.Path != "/chat/by-name" {
				continue
			}
			seen++
			var body struct {
				Model string `json:"model"`
			}
			if err := json.Unmarshal([]byte(p.Body), &body); err != nil {
				t.Fatalf("preset %q: invalid body: %v", p.ID, err)
			}
			if body.Model != want[p.ID] {
				t.Errorf("preset %q: model = %q, want %q", p.ID, body.Model, want[p.ID])
			}
			if len(p.Headers) != 0 {
				t.Errorf("preset %q: unexpected headers %v", p.ID, p.Headers)
			}
		}
	}
	if seen != len(want) {
		t.Errorf("found %d by-name presets, want %d", seen, len(want))
	}
}
