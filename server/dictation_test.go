package server

import (
	"os/exec"
	"strings"
	"testing"
)

func TestDictationDraft(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node executable not found")
	}
	script := workspaceScript + `
const assert = require('node:assert/strict');
let click, speech, feedback, changes = 0, focused = false;
const button = {
    addEventListener(name, fn) { click = fn; },
    setAttribute(name, value) { this[name] = value; }
};
const input = {
    value: 'Please',
    dispatchEvent(event) { assert.equal(event.type, 'input'); changes++; },
    focus() { focused = true; }
};
global.document = {addEventListener() {}};
global.window = {
    isSecureContext: true,
    addEventListener() {},
    confirm: () => true,
    webkitSpeechRecognition: class {
        start() { speech = this; }
        stop() { this.stopped = true; }
        abort() { this.aborted = true; }
    }
};
if (!global.navigator) global.navigator = {language: 'en-US'};
const mic = createDictation(button, input, text => feedback = text, () => {});
mic.update('first', true);
click();
assert.equal(mic.active(), true);
assert.equal(button['aria-pressed'], 'true');
speech.onresult({results: [[{transcript: 'check'}]]});
click();
assert.ok(speech.stopped);
speech.onresult({results: [[{transcript:'check'}], [{transcript:'the totals.'}]]});
speech.onend();
assert.equal(input.value, 'Please check the totals.');
assert.equal(changes, 1);
assert.equal(mic.active(), false);
click();
const previous = speech;
mic.update('second', true);
assert.ok(previous.aborted);
click();
previous.onresult({results: [[{transcript:'late text'}]]});
previous.onend();
assert.equal(mic.active(), true);
speech.onerror({error:'not-allowed'});
speech.onend();
assert.match(feedback, /Allow microphone/);
assert.equal(mic.active(), false);
assert.equal(changes, 1);
window.isSecureContext = false;
click();
assert.ok(focused);
assert.match(feedback, /HTTPS/);
assert.equal(input.value, 'Please check the totals.');
(async () => {
    window.isSecureContext = true;
    button.dataset = {local:'true'};
    let released = 0, uploaded = 0, stopped;
    const stream = {getTracks: () => [{stop() { released++; }}]};
    Object.defineProperty(navigator, 'mediaDevices', {value: {getUserMedia: async options => {
        assert.equal(options.video, false);
        return stream;
    }}});
    window.MediaRecorder = global.MediaRecorder = class {
        constructor(source) { assert.equal(source, stream); }
        start() { this.state = 'recording'; }
        stop() {
            this.ondataavailable({data:new Blob(['fixture'])});
            stopped = this.onstop();
        }
    };
    window.OfflineAudioContext = global.OfflineAudioContext = class {
        async decodeAudioData() {
            return {length:8000, getChannelData: () => new Float32Array(8000).fill(0.5)};
        }
    };
    global.fetch = async (url, options) => {
        assert.equal(url, '/api/voice');
        assert.equal(options.body.byteLength, 16000);
        assert.equal(new DataView(options.body).getInt16(0,true), 16383);
        uploaded++;
        return {ok:true, text: async () => 'Update the report.'};
    };
    await click();
    assert.ok(mic.active());
    click();
    await stopped;
    assert.equal(uploaded, 1);
    assert.ok(released);
    assert.equal(input.value, 'Please check the totals. Update the report.');
    assert.equal(changes, 2);
    const pending = click();
    mic.update('third', true);
    await pending;
    assert.equal(mic.active(), false);
    assert.equal(uploaded, 1);
})().catch(error => { console.error(error); process.exitCode = 1; });

`
	command := exec.Command(node, "-")
	command.Stdin = strings.NewReader(script)
	if out, err := command.CombinedOutput(); err != nil {
		t.Fatalf("dictation: %v: %s", err, out)
	}
}
