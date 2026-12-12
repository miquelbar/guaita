package request

import (
	"encoding/json"
	"testing"
)

func TestCodexApprovalOnlyOffersExplicitSingleRequestChoices(t *testing.T) {
	message := rpcMessage{
		Method: "item/commandExecution/requestApproval", ID: json.RawMessage("5"),
		Params: json.RawMessage(`{"threadId":"fixture-thread","itemId":"fixture-item","turnId":"fixture-turn",
			"command":"printf fictional","cwd":"/workspace","availableDecisions":["acceptForSession","decline"]}`),
	}
	r, encode := codexRequest(message)
	if encode == nil || len(r.Questions) != 1 || len(r.Questions[0].Options) != 1 ||
		r.Questions[0].Options[0].Value != "decline" {
		t.Fatalf("unexpected approval choices: %+v", r.Questions)
	}
	got, err := json.Marshal(encode(Answers{"decision": {"decline"}}))
	if err != nil || string(got) != `{"decision":"decline"}` {
		t.Fatalf("invalid wire decision: %s (%v)", got, err)
	}
}
