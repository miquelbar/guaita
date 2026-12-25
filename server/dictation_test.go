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
const bars = [], clock = {};
const wave = {
    replaceChildren() { bars.length = 0; },
    get firstElementChild() { return bars[0]; },
    append(bar) {
        if (bar === bars[0]) bars.shift();
        bars.push(bar);
    }
};
const classes = new Set();
const input = {
    form: {
        classList: {add: name => classes.add(name), remove: name => classes.delete(name)},
        querySelector: selector => selector === '.voice-wave' ? wave : clock
    },
    value: 'Please',
    dispatchEvent(event) { assert.equal(event.type, 'input'); changes++; },
    focus() { focused = true; }
};
global.document = {addEventListener() {}, createElement: () => ({style:{}})};
let tick, now = 0;
global.setInterval = fn => { tick = fn; return 42; };
global.clearInterval = id => { assert.equal(id, 42); tick = null; };
global.performance = {now: () => now};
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
speech.onaudiostart();
assert.equal(clock.textContent, '0:00');
assert.equal(bars.length, 0);
speech.onresult({results: [[{transcript: 'check'}]]});
click();
assert.ok(speech.stopped);
assert.equal(tick, null);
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
    const saved = new Map();
    window.localStorage = {
        getItem: key => saved.get(key),
        setItem: (key, value) => saved.set(key, value)
    };
    let released = 0, uploaded = 0, stopped;
    const stream = {getTracks: () => [{stop() { released++; }}]};
    Object.defineProperty(navigator, 'mediaDevices', {value: {getUserMedia: async options => {
        assert.equal(options.video, false);
        return stream;
    }}});
    let amplitude = 0, closed = 0;
    window.AudioContext = class {
        createMediaStreamSource(source) {
            assert.equal(source, stream);
            return {connect() {}};
        }
        createAnalyser() { return {getFloatTimeDomainData: data => data.fill(amplitude)}; }
        async resume() {}
        async close() { closed++; }
    };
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
            // Include a late recorder frame beyond the five-minute boundary.
            const length = 300 * 16000 + 320;
            return {length, getChannelData: () => new Float32Array(length).fill(0.5)};
        }
    };
    global.fetch = async (url, options) => {
        assert.equal(url, '/api/voice');
        assert.equal(options.body.byteLength, 9600000);
        assert.equal(new DataView(options.body).getInt16(0,true), 16383);
        uploaded++;
        return {ok:true, text: async () => 'Update the report.'};
    };
    let autoStop;
    const schedule = global.setTimeout;
    global.setTimeout = (fn, delay) => {
        if (delay === 300000) autoStop = fn;
        return schedule(fn, delay);
    };
    window.confirm = () => false;
    await click();
    assert.equal(saved.size, 0);
    assert.equal(mic.active(), false);
    window.confirm = () => true;
    await click();
    assert.equal(saved.size, 1);
    global.setTimeout = schedule;
    assert.ok(mic.active());
    assert.ok(classes.has('is-recording'));
    now = 2100;
    tick();
    assert.equal(clock.textContent, '0:02');
    assert.equal(bars.at(-1).style.height, '3px');
    amplitude = 0.1;
    tick();
    assert.ok(parseInt(bars.at(-1).style.height) > 3);
    now = 299000;
    tick();
    assert.equal(clock.textContent, '4:59');
    autoStop();
    assert.equal(tick, null);
    assert.equal(closed, 1);
    assert.equal(classes.size, 0);
    await stopped;
    await new Promise(resolve => setImmediate(resolve));
    assert.equal(uploaded, 1);
    assert.ok(released);
    assert.equal(input.value, 'Please check the totals. Update the report.');
    assert.equal(changes, 2);
    await click();
    assert.equal(clock.textContent, '0:00');
    mic.update('another', true);
    assert.equal(closed, 2);
    assert.equal(tick, null);
    const pending = click();
    mic.update('third', true);
    await pending;
    assert.equal(mic.active(), false);
    assert.equal(uploaded, 1);
    let prompts = 0;
    window.confirm = () => { prompts++; return false; };
    const reloaded = createDictation(button, input, () => {}, () => {});
    await click();
    assert.equal(prompts, 0);
    assert.ok(reloaded.active());
    reloaded.update('next', false);
    button.dataset.local = 'false';
    reloaded.update('next', true);
    click();
    assert.equal(prompts, 1);
    assert.equal(reloaded.active(), false);

    button.dataset.local = 'true';
    Object.defineProperty(window, 'localStorage', {get() { throw new Error('Storage blocked'); }});
    window.confirm = () => { prompts++; return true; };
    const restricted = createDictation(button, input, () => {}, () => {});
    await click();
    assert.ok(restricted.active());
    restricted.update('new', true);
    await click();
    restricted.update('end', false);
    assert.equal(prompts, 2);
    // Keep a selected file and an existing draft while the recorder delays its stop event.
    const element = () => ({
        children: [], append(...items) { this.children.push(...items); },
        replaceChildren() { this.children = []; }, prepend() {}, setAttribute() {}
    });
    document.createElement = element;
    const picker = {}, attach = {};
    const files = createAttachments({
        querySelector: selector => selector === '.session-attach' ? attach : picker,
        before() {}
    }, {addEventListener() {}}, () => {}, () => {});
    const voice = createDictation(button, input, text => feedback = text, refresh);
    function refresh() { files.update('session', !voice.update('pane', true)); }
    refresh();
    picker.click = () => {};
    attach.onclick();
    picker.files = [{name:'example.txt',size:10}];
    picker.onchange();
    assert.ok(files.ready());
    let reply, lateStop;
    openVoiceStream = async () => ({finish: () => new Promise(resolve => { reply = resolve; })});
    MediaRecorder.prototype.stop = function() {
        this.state = 'inactive';
        lateStop = this.onstop;
    };
    await click();
    click();
    reply({status:200, text:'Check the file.'});
    await new Promise(resolve => setImmediate(resolve));
    assert.equal(voice.active(), false, 'stream result must not wait for recorder stop');
    assert.ok(input.value.endsWith('Update the report. Check the file.'));
    assert.ok(files.ready());
    lateStop();
    await click();
    click();
    assert.equal(button.disabled, false);
    assert.equal(button['aria-label'], 'Cancel transcription');
    click();
    assert.equal(voice.active(), false);
    assert.ok(files.ready());
    await click();
    reply({status:200, text:'Discard this.'});
    lateStop();
    await new Promise(resolve => setImmediate(resolve));
    assert.ok(voice.active());
    assert.ok(!input.value.includes('Discard'));
    click();
    reply({status:200, text:'Try again.'});
    await new Promise(resolve => setImmediate(resolve));
    assert.ok(input.value.endsWith('Check the file. Try again.'));
    let expire;
    global.setTimeout = (fn, delay) => {
        if (delay === 5000) { expire = fn; return; }
        return schedule(fn, delay);
    };
    await click();
    click();
    reply(null);
    await new Promise(resolve => setImmediate(resolve));
    expire();
    await new Promise(resolve => setImmediate(resolve));
    global.setTimeout = schedule;
    assert.equal(voice.active(), false);
    assert.ok(files.ready());
    assert.match(feedback, /Try again/);
    assert.equal(uploaded, 1);

})().catch(error => { console.error(error); process.exit(1); });

`
	command := exec.Command(node, "-")
	command.Stdin = strings.NewReader(script)
	if out, err := command.CombinedOutput(); err != nil {
		t.Fatalf("dictation: %v: %s", err, out)
	}
}
