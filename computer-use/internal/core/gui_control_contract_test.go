package core

import (
	"encoding/json"
	"testing"

	"github.com/microsoft/Hybrid-Computer-Use/computer-use/internal/contract"
)

func boolPtr(v bool) *bool { return &v }
func intPtr(v int) *int    { return &v }

func TestGUIObservationFailureSerializesControlContractWithoutStrippingFalse(t *testing.T) {
	service := NewService()
	response := ProviderDesktopResult{
		OK:    false,
		Error: "GUI final desktop observation failed: Desktop layout changed during screenshot capture.",
		GUIResult: ProviderGUIResult{
			Dispatched:             intPtr(1),
			InputActionsDispatched: intPtr(1),
			InputEventsEmitted:     boolPtr(true),
			PartialInputPossible:   boolPtr(false),
			MutationUnknown:        boolPtr(true),
			EffectUnknown:          boolPtr(true),
		},
		Failure: &ProviderFailure{
			Code:           "gui_snapshot_failed",
			UnderlyingCode: "gui_snapshot_failed",
			Phase:          "observation",
			FactsComplete:  true,
		},
		Mutation: &ProviderMutationFacts{
			InputEventsEmitted:   true,
			PartialInputPossible: false,
			DesktopStateMutated:  true,
			MutationUnknown:      true,
		},
		ControlSchemaVersion: 2,
		InputRelease: &ProviderInputRelease{
			Path:              "global_hid",
			Scope:             "sender_posted",
			AllReleased:       true,
			ActionsCompleted:  1,
			ActionsRequested:  1,
			ActionTypes:       []string{"double_click"},
			UnreleasedButtons: []string{},
			UnreleasedKeys:    []string{},
		},
		Continuation: &ProviderContinuation{
			State:            "verify_only",
			RetrySameRequest: false,
		},
		ObservationDiagnostics: &ProviderObservationDiagnostics{
			SettleBudgetMS:      800,
			Attempts:            4,
			LayoutChangeRetries: 4,
			ElapsedMS:           812,
			LastErrorCode:       "desktop_capture_layout_changed",
		},
	}

	raw := withGUIRequested(service.guiResponse(response), []any{map[string]any{"type": "double_click", "x": 100, "y": 200}})
	finalized := FinalizeForModel(contract.PublicToolGUI, raw, false)
	if !finalized.IsError {
		t.Fatalf("expected IsError=true")
	}
	if len(finalized.Content) == 0 || finalized.Content[0].Type != "text" {
		t.Fatalf("expected first MCP content item to be text: %#v", finalized.Content)
	}

	var parsed map[string]any
	if err := json.Unmarshal([]byte(finalized.Content[0].Text), &parsed); err != nil {
		t.Fatalf("failed to parse first text item JSON: %v\nraw=%s", err, finalized.Content[0].Text)
	}
	if parsed["ok"] != false {
		t.Fatalf("expected ok=false, got %#v", parsed["ok"])
	}
	if parsed["code"] != contract.AXCodeEffectUnknown {
		t.Fatalf("expected code=effect_unknown, got %#v", parsed["code"])
	}
	if parsed["control_schema_version"] != float64(2) {
		t.Fatalf("expected control_schema_version=2, got %#v", parsed["control_schema_version"])
	}
	// Crucial invariant: false booleans must be explicitly serialized, never stripped.
	partial, present := parsed["partial_input_possible"]
	if !present || partial != false {
		t.Fatalf("expected explicit partial_input_possible=false, present=%v val=%#v", present, partial)
	}
	if parsed["input_emitted"] != true || parsed["input_events_emitted"] != true {
		t.Fatalf("expected input_emitted & input_events_emitted true: %#v", parsed)
	}
	if parsed["failure_phase"] != "observation" || parsed["underlying_failure_code"] != "gui_snapshot_failed" {
		t.Fatalf("unexpected failure metadata: %#v", parsed)
	}
	rel, ok := parsed["input_release"].(map[string]any)
	if !ok {
		t.Fatalf("expected input_release object, got %#v", parsed["input_release"])
	}
	if rel["path"] != "global_hid" || rel["scope"] != "sender_posted" || rel["all_released"] != true {
		t.Fatalf("unexpected input_release: %#v", rel)
	}
	if buttons, ok := rel["unreleased_buttons"].([]any); !ok || len(buttons) != 0 {
		t.Fatalf("expected empty unreleased_buttons slice, got %#v", rel["unreleased_buttons"])
	}
	cont, ok := parsed["continuation"].(map[string]any)
	if !ok || cont["state"] != "verify_only" {
		t.Fatalf("unexpected continuation: %#v", parsed["continuation"])
	}
	if retry, present := cont["retry_same_request"]; !present || retry != false {
		t.Fatalf("expected explicit retry_same_request=false, present=%v val=%#v", present, retry)
	}
	diag, ok := parsed["observation_diagnostics"].(map[string]any)
	if !ok || diag["attempts"] != float64(4) || diag["last_error_code"] != "desktop_capture_layout_changed" {
		t.Fatalf("unexpected observation_diagnostics: %#v", parsed["observation_diagnostics"])
	}
}

func TestGUIPasteboardRejectionRequiresCompleteZeroInputEvidence(t *testing.T) {
	response := ProviderDesktopResult{
		Error: "pasteboard unavailable", ControlSchemaVersion: 2,
		Failure: &ProviderFailure{Code: "pasteboard_snapshot_unavailable", Phase: "precondition", FactsComplete: true},
		GUIResult: ProviderGUIResult{
			Dispatched: intPtr(0), InputActionsDispatched: intPtr(0),
			InputEventsEmitted: boolPtr(false), PartialInputPossible: boolPtr(false),
			DesktopStateMutated: boolPtr(false), MutationUnknown: boolPtr(false), EffectUnknown: boolPtr(false),
		},
	}
	for _, screen := range []*AppSnapshot{nil, {
		ScreenshotPNGBase64: testPNGBase64(t, 10, 10), Width: 10, Height: 10, CoordinateSpace: "screen_image_px",
	}} {
		response.Snapshot = screen
		for _, tc := range []struct {
			change func(*ProviderGUIResult)
			want   bool
		}{
			{func(*ProviderGUIResult) {}, true},
			{func(g *ProviderGUIResult) { g.InputEventsEmitted = nil }, false},
			{func(g *ProviderGUIResult) { g.InputActionsDispatched = intPtr(1) }, false},
			{func(g *ProviderGUIResult) { g.PartialInputPossible = boolPtr(true) }, false},
		} {
			r := response
			tc.change(&r.GUIResult)
			result := withGUIRequested(NewService().guiResponse(r), []any{map[string]any{"type": "type"}})
			out := FinalizeForModel(contract.PublicToolGUI, result, false)
			var facts map[string]any
			if err := json.Unmarshal([]byte(out.Content[0].Text), &facts); err != nil {
				t.Fatal(err)
			}
			if (facts["rejected_before_input"] == true) != tc.want || !out.IsError {
				t.Fatalf("wrong rejection evidence: %v", facts)
			}
			if tc.want && (facts["code"] != "runtime_error" || facts["failure_phase"] != "precondition" ||
				facts["input_emitted"] != false || facts["partial_input_possible"] != false || facts["completed"] != float64(0)) {
				t.Fatalf("lost rejection facts: %v", facts)
			}
		}
	}
}
