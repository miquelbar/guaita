package server

import (
	"os/exec"
	"strings"
	"testing"
)

func TestCodexTranscriptIgnoresToolRows(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node executable not found")
	}
	script := workspaceScript + `
const assert = require('node:assert/strict');
const footer = '\n\n› unsent draft\n  GPT-6.2-Sol · Main\n  ← for agents · ? for shortcuts';
assert.deepEqual(codexMessages('• Totals match.  │\n  │\n  More details.  │' + footer), [
    {role:'agent', text:'Totals match.\n\nMore details.'}
]);
const exchange = '› Review the sample\n\n• I will check it.';
for (const menu of [
    'Would you like to run the following command?\n$ check\n› 1. Yes, proceed (y)\n  2. No (esc)\nPress enter to confirm or esc to cancel',
    '• Queued follow-up inputs\nWhich environment?\n  1. Staging\n› 2. Production\nenter submit   ⌃] skip   ⇧→ main prompt',
    'Update Model Permissions\n› 1. Ask for approval (current)\n  2. Review actions\n  enter select · esc back'
]) {
    for (const logical of [false, true]) {
        const later = '\n\n› Continue\n\n• Done.';
        assert.deepEqual(codexMessages(exchange + '\n\n' + menu + later, logical), codexMessages(exchange + later));
        assert.deepEqual(codexMessages(exchange + '\n\n' + menu, logical), codexMessages(exchange));
    }
}
const tip = '\n  └ Tip: Press ⌃o to copy the latest agent response as Markdown.';
const reply = '• Ready.\n\n  Open https://example.org/\n\n  Use the same network.';
const screen = '› Start the demo\n\n' + reply + tip + '\n\n  1 background terminal running' + footer;
for (const capture of ['', screen]) {
    assert.deepEqual(codexActivityCapture(screen, capture), [
        {role:'user', text:'Start the demo'},
        {role:'agent', text:reply.slice(2).replaceAll('\n  ', '\n')}
    ]);
}
assert.deepEqual(codexMessages('• Completed.' + tip + footer), [{role:'agent', text:'Completed.'}]);
assert.deepEqual(codexMessages('• List files\n  └ example.txt' + footer), []);
const variants = [
    '\n  + 16 lines (⌃t to expand)',
    '\n  example-ui and example-modules.',
    '\n\n  337:        &models.ExampleRule{},\n  + 225 lines (⌃t to expand)',
    '\n  + Show details'
];
for (const variant of variants) {
    assert.deepEqual(codexMessages('› continue' + variant + footer), [{role:'user', text:'continue'}]);
}
assert.deepEqual(codexMessages('› Please compare the available versions of\n  staging and production.\n\n• I will check.' + footer), [
    {role:'user', text:'Please compare the available versions of\nstaging and production.'}, {role:'agent', text:'I will check.'}
]);
assert.deepEqual(codexMessages('› First paragraph.\n\n  Second paragraph.\n\n• Understood.' + footer, true), [
    {role:'user', text:'First paragraph.\n\nSecond paragraph.'}, {role:'agent', text:'Understood.'}
]);
assert.deepEqual(codexMessages('› 1. First example.\n  2. Second example.\n\n• 1. First reply.' + footer, true), [
    {role:'user', text:'1. First example.\n2. Second example.'}, {role:'agent', text:'1. First reply.'}
]);
const report = '• The next step is the private slot.\n\n' +
    '   Area                 Pending\n' +
    '  ━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━\n' +
    '   Scheduling           Add private offers.\n' +
    '                         Close expired offers.\n' +
    '  ───────────────────────────────\n' +
    '   Payments             Verify reconciliation.\n\n' +
    '  The broader roadmap follows.\n\n' +
    '  Example project · Release roadmap\n\n' +
    '  Worked for 1m 22s';
assert.deepEqual(codexMessages(report + footer), [{
    role:'agent',
    text:'The next step is the private slot.\n\n' +
        ' Area                 Pending\n' +
        '━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━\n' +
        ' Scheduling           Add private offers.\n' +
        '                       Close expired offers.\n' +
        '───────────────────────────────\n' +
        ' Payments             Verify reconciliation.\n\n' +
        'The broader roadmap follows.\n\n' +
        'Example project · Release roadmap'
}]);
const tableRow = (heading, value) => (' ' + heading).padEnd(15) + value;
const cells = [
    ' Intro',
    '',
    tableRow('Area', 'Pending'),
    '━━━━━━━━━━━━  ━━━━━━━━━━━━━━━━━━',
    tableRow('Scheduling', 'Add private offers.'),
    tableRow('', 'Close expired offers.'),
    '────────────  ──────────────────',
    tableRow('Payments', 'Verify reconciliation.'),
    '',
    'The broader roadmap follows.'
];
assert.deepEqual(readTerminalTable(cells, 2), {
    headers: ['Area', 'Pending'],
    rows: [['Scheduling', 'Add private offers. Close expired offers.'], ['Payments', 'Verify reconciliation.']],
    end: 8
});
assert.equal(readTerminalTable(['Heading', '━━━━━━━━', 'ordinary text'], 0), null);
let sequence = 0;
const nextID = () => String(++sequence);
const first = reconcileCapture([], codexMessages('• Previously seen.\n\n• An incomplete reply'), nextID);
const updated = reconcileCapture(first, codexMessages('• Previously seen.\n\n• A complete reply\n  with a second line.'), nextID);
assert.equal(updated[0].id, first[0].id);
assert.deepEqual(updated.map(item => item.text), ['Previously seen.', 'A complete reply\nwith a second line.']);
const repeated = reconcileCapture(updated, codexMessages('• Previously seen.\n\n• Previously seen.'), nextID);
assert.equal(new Set(repeated.map(item => item.id)).size, 2);
const previousThread = '› Old request\n\n• I checked the example configuration.\n  The previous test failed.';
const visibleThread = '› New request\n\n• I checked the example configuration.\n  The new test passed.';
assert.deepEqual(codexActivityCapture(visibleThread, previousThread).map(item => item.text),
    ['New request', 'I checked the example configuration.\nThe new test passed.']);
assert.deepEqual(codexActivityCapture(visibleThread, visibleThread).map(item => item.text),
    ['New request', 'I checked the example configuration.\nThe new test passed.']);
const earlier = '› Inspect the example report.\n\n• The report is ready.\n\n';
const overlap = '› Check the totals.\n\n• Both totals match.\n\n';
const newTail = '› Include the matching totals in the notes.\n\n• The notes now include both totals.';
assert.deepEqual(codexActivityCapture(overlap + newTail, earlier + overlap).map(item => item.text), [
    'Inspect the example report.', 'The report is ready.', 'Check the totals.', 'Both totals match.',
    'Include the matching totals in the notes.', 'The notes now include both totals.'
]);
`
	command := exec.Command(node, "-")
	command.Stdin = strings.NewReader(script)
	if out, err := command.CombinedOutput(); err != nil {
		t.Fatalf("transcript regression: %v\n%s", err, out)
	}
}

// TestScrollBehavior_TemplateContracts verifies that both mobile and admin templates
// adhere to the non-locking, touch-preserving, and non-flapping contracts.
func TestScrollBehavior_TemplateContracts(t *testing.T) {
	mobileHTML := RenderMobileHTML(7)
	adminHTML := RenderAdminHTML(AdminPageData{
		LocalIP:      "127.0.0.1",
		Port:         "8085",
		QRCodeBase64: "dummy",
		PairingURL:   "http://127.0.0.1:8085/?token=xyz",
		SessionDays:  7,
		CSPNonce:     "test-nonce",
	})

	for name, html := range map[string]string{
		"mobile": mobileHTML,
		"admin":  adminHTML,
	} {
		// 1. Must use the tight 15px threshold rather than the old buggy 48px deadband
		if strings.Contains(html, "<= 48") {
			t.Errorf("[%s] found obsolete 48px threshold; must use <= 15", name)
		}
		if !strings.Contains(html, "<= 15") {
			t.Errorf("[%s] missing 15px tolerance threshold (<= 15)", name)
		}

		// 2. Must register touch and wheel listeners to detect human scroll intent
		for _, event := range []string{"touchstart", "touchend", "touchcancel", "wheel"} {
			if !strings.Contains(html, event) {
				t.Errorf("[%s] missing user interaction listener for %q", name, event)
			}
		}

		// 3. Must guard against DOM mutations during active touch swiping
		if !strings.Contains(html, "pendingMutate") {
			t.Errorf("[%s] missing pendingMutate buffer to prevent touch interruption", name)
		}

		// 4. Must NOT aggressively force ws.close() inside onerror (preventing flapping)
		if strings.Contains(html, "ws.onerror = () => { ws.close(); };") {
			t.Errorf("[%s] found aggressive ws.close() in ws.onerror; leads to flapping cycles", name)
		}

		// 6. Must guard connect() against multiple concurrent sockets if CONNECTING or OPEN
		if !strings.Contains(html, "WebSocket.CONNECTING") || !strings.Contains(html, "WebSocket.OPEN") {
			t.Errorf("[%s] connect() must guard against concurrent sockets when readyState is CONNECTING or OPEN", name)
		}
	}

	// Mobile specific: Jump button for both snippets and raw view
	if !strings.Contains(mobileHTML, "btnJumpTermMobile") {
		t.Errorf("[mobile] missing btnJumpTermMobile")
	}
	if !strings.Contains(mobileHTML, "btnJumpRawMobile") {
		t.Errorf("[mobile] missing btnJumpRawMobile")
	}

	// Admin specific: Jump button for snippet
	if !strings.Contains(adminHTML, "btnJumpTermAdmin") {
		t.Errorf("[admin] missing btnJumpTermAdmin")
	}
}

func TestScrollBehavior_NodeSimulation(t *testing.T) {
	nodePath, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node executable not found")
	}
	script := workspaceScript + `
const assert = require('node:assert/strict');

class Scroller {
    clientHeight = 300;
    scrollHeight = 1000;
    children = [];
    listeners = {};
    top = 700;
    get scrollTop() { return this.top; }
    set scrollTop(top) { this.top = Math.max(0, Math.min(top, this.scrollHeight - this.clientHeight)); }
    getBoundingClientRect() { return { top: 0, bottom: this.clientHeight }; }
    addEventListener(event, callback) { this.listeners[event] = callback; }
    fire(event, payload = {}) { this.listeners[event](payload); }
}
const el = new Scroller();
const jump = { style: {}, addEventListener(event, callback) { this[event] = callback; } };
const tracker = createScrollTracker(el, jump, true);
tracker.update(() => { el.scrollHeight += 100; });
assert.equal(el.scrollTop, 800);
el.fire('wheel', { deltaY: -6 });
assert.equal(jump.style.display, 'none', 'wheel intent alone does not expose the shortcut');
el.scrollTop = 794;
el.fire('scroll');
assert.equal(jump.style.display, 'none', 'hide the shortcut when the last message is still in view');
tracker.update(() => { el.scrollHeight += 100; });
assert.equal(el.scrollTop, 794, 'an upward scroll of even six pixels releases the bottom');
assert.equal(jump.style.display, 'block', 'show the shortcut when content grows below the viewport');

el.scrollTop = 500;
el.fire('scroll');
let position = 470;
el.children = [{
    parentElement: el,
    getClientRects: () => [{}],
    getBoundingClientRect: () => ({ top: position - el.scrollTop, bottom: position + 300 - el.scrollTop })
}];
tracker.update(() => { position += 90; el.scrollHeight += 90; });
assert.equal(el.scrollTop, 590, 'growing content above the visible message keeps its offset');
tracker.update(() => { position -= 130; el.scrollHeight -= 130; });
assert.equal(el.scrollTop, 460, 'trimming earlier history keeps the visible message in place');

el.fire('touchstart');
const rendered = [];
tracker.update(() => rendered.push('stale'));
tracker.update(() => rendered.push('latest'));
tracker.update(() => rendered.push('sent'), false);
tracker.update(() => rendered.push('next'));
el.fire('touchend', { touches: [{}] });
assert.deepEqual(rendered, []);
el.fire('touchend', { touches: [] });
assert.deepEqual(rendered, ['latest', 'sent', 'next']);
assert.equal(el.scrollTop, 460);

el.clientHeight = el.scrollHeight - el.scrollTop;
tracker.show();
assert.equal(jump.style.display, 'none', 'showing a resized conversation at the bottom hides the shortcut');
el.clientHeight = 300;
tracker.show();
assert.equal(jump.style.display, 'block', 'a smaller viewport exposes the shortcut again');

jump.click();
assert.equal(el.scrollTop, el.scrollHeight - el.clientHeight);
assert.equal(jump.style.display, 'none');
`
	cmd := exec.Command(nodePath, "-")
	cmd.Stdin = strings.NewReader(script)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("scroll regression: %v\n%s", err, out)
	}
}
