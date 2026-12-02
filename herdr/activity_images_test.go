package herdr

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"
)

func sampleActivityImage(t *testing.T) (string, []byte) {
	t.Helper()
	picture := image.NewRGBA(image.Rect(0, 0, 2, 1))
	picture.SetRGBA(0, 0, color.RGBA{R: 220, A: 255})
	picture.SetRGBA(1, 0, color.RGBA{B: 220, A: 255})
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, picture); err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(encoded.Bytes()), encoded.Bytes()
}

func TestCodexActivityImagesMatchVisibleMessage(t *testing.T) {
	picture, expected := sampleActivityImage(t)
	user := `{"type":"event_msg","payload":{"type":"item_completed","item":{"id":"fixture","type":"UserMessage","content":[{"type":"text","text":"  First line.\n\nSecond line."},{"type":"local_image","path":"/fixture/picture.png"}]}}}`
	inline := `{"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"<image>"},{"type":"input_image","image_url":"data:image/png;base64,` + picture + `"},{"type":"input_text","text":"</image>"},{"type":"input_text","text":"  First line.\n\nSecond line."}]}}`
	generated := `{"type":"response_item","payload":{"type":"image_generation_call","id":"fixture-output","result":"` + picture + `"}}`
	for _, rows := range []string{
		strings.Join([]string{user, inline, generated}, "\n"),
		strings.Join([]string{inline, user, generated}, "\n"),
	} {
		messages := parseActivityLines("codex", []byte(rows), 0)
		indexed := indexActivityImages(messages)
		if len(messages) != 2 || messages[0].ID != "fixture" || messages[0].Text != "  First line.\n\nSecond line." ||
			messages[1].Role != "agent" || messages[1].Text != "" || len(messages[0].Images) != 1 ||
			len(messages[1].Images) != 1 || len(indexed) != 1 {
			t.Fatalf("unexpected messages or index: %+v, %d images", messages, len(indexed))
		}
		attachment := indexed[messages[0].Images[0]]
		if attachment.mediaType != "image/png" || !bytes.Equal(attachment.data, expected) {
			t.Fatal("image bytes changed")
		}
		body, err := json.Marshal(messages)
		if err != nil || bytes.Contains(body, []byte(picture)) || bytes.Contains(body, []byte("/fixture/")) {
			t.Fatal("snapshot must carry image IDs without payloads or local paths")
		}
	}
}

func TestActivityImagesAcceptOnlyEmbeddedRasterContent(t *testing.T) {
	picture, _ := sampleActivityImage(t)
	rows := `{"type":"user","uuid":"example","message":{"role":"user","content":[
{"type":"image","source":{"type":"base64","media_type":"image/png","data":"` + picture + `"}},
{"type":"image","source":{"type":"url","url":"https://example.test/fixture.png"}},
{"type":"image","source":{"type":"base64","media_type":"image/svg+xml","data":"` + picture + `"}},
{"type":"image","source":{"type":"base64","media_type":"image/jpeg","data":"` + picture + `"}}]}}`
	messages := parseActivityLines("claude", []byte(strings.ReplaceAll(rows, "\n", "")), 0)
	indexed := indexActivityImages(messages)
	if len(messages) != 1 || messages[0].Text != "" || len(messages[0].Images) != 1 || len(indexed) != 1 {
		t.Fatalf("unexpected image-only message: %+v", messages)
	}
}

func TestCodexImageOnlyMessageRequiresVisibleUserEvent(t *testing.T) {
	picture, _ := sampleActivityImage(t)
	user := `{"type":"event_msg","payload":{"type":"item_completed","item":{"id":"fixture","type":"UserMessage","content":[{"type":"local_image","path":"/fixture/picture.png"}]}}}`
	inline := `{"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_image","image_url":"data:image/png;base64,` + picture + `"}]}}`
	if messages := parseActivityLines("codex", []byte(inline), 0); len(messages) != 0 {
		t.Fatal("a raw user context item cannot create a gallery message")
	}
	messages := parseActivityLines("codex", []byte(inline+"\n"+user), 0)
	indexActivityImages(messages)
	if len(messages) != 1 || messages[0].ID != "fixture" || messages[0].Text != "" || len(messages[0].Images) != 1 {
		t.Fatalf("unexpected image-only message: %+v", messages)
	}
}

func TestCodexResumeThreadUsesExplicitLocalThread(t *testing.T) {
	id := "00000000-0000-4000-8000-000000000123"
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"/fixture/bin/codex", "resume", id}, id},
		{[]string{"codex", "resume", "--last", id}, ""},
		{[]string{"codex", "resume", id, "--remote=example.test"}, ""},
		{[]string{"codex", "exec", id}, ""},
		{[]string{"launcher", "resume", id}, ""},
	} {
		if got := codexResumeThread(tc.args); got != tc.want {
			t.Errorf("got %q for %v, want %q", got, tc.args, tc.want)
		}
	}
}
