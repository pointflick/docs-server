package adminui_test

import (
	"os/exec"
	"testing"
)

// TestKindCheckboxToggleSemantics runs the Node DOM regression test for
// UI.kindCheckbox (ui/js/util.js): every click on a kind checkbox — input,
// icon, or label text — must toggle it exactly once. Regression history:
// a manual label handler double-toggled direct input clicks, so kinds
// could not be unchecked in the Admin UI. Skipped when node is absent.
func TestKindCheckboxToggleSemantics(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not available for JS regression test")
	}
	t.Log("step 1: running node --test kindcheckbox.test.mjs")
	cmd := exec.Command(node, "--test", "kindcheckbox.test.mjs")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("kindcheckbox regression test: %v\n%s", err, out)
	}
	t.Logf("step 2: node regression output:\n%s", out)
}
