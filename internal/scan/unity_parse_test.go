package scan

import (
	"context"
	"io"
	"reflect"
	"testing"
	"testing/iotest"
)

func parsedUnityObjects(t *testing.T, file, body string) (unityFile, [][3]string) {
	t.Helper()
	parsed, err := parseUnityFile(context.Background(), FileRecord{Path: file}, body)
	if err != nil {
		t.Fatal(err)
	}
	var objects [][3]string
	for _, object := range parsed.objects {
		objects = append(objects, [3]string{object.node.LocalID, object.node.Kind, object.node.Name})
	}
	return parsed, objects
}

func TestParseUnityFileDocumentHeaders(t *testing.T) {
	tests := []struct {
		name    string
		body    string
		want    [][3]string
		invalid bool
	}{
		{
			name: "CRLF line endings with stripped and tag directive",
			body: "%YAML 1.1\r\n%TAG !u! tag:unity3d.com,2011:\r\n--- !u!1 &100\r\nGameObject:\r\n  m_Name: A\r\n--- !u!4 &-7 stripped\r\nTransform:\r\n  m_Name: B\r\n",
			want: [][3]string{{"100", "GameObject", "A"}, {"-7", "Transform", "B"}},
		},
		{
			name: "trailing blanks after the header are part of the match",
			body: "--- !u!1 &100 \t\nGameObject:\n  m_Name: A\n--- !u!1 &101 stripped \nGameObject:\n  m_Name: B",
			want: [][3]string{{"100", "GameObject", "A"}, {"101", "GameObject", "B"}},
		},
		{
			name: "unterminated final header line",
			body: "--- !u!1 &100\nGameObject:\n  m_Name: A\n--- !u!1 &101",
			want: [][3]string{{"100", "GameObject", "A"}},
		},
		{
			name: "header-like text inside a block scalar or indented is not a header",
			body: "--- !u!1 &100\nGameObject:\n  m_Name: A\n  note: |\n    --- !u!1 &999\n",
			want: [][3]string{{"100", "GameObject", "A"}},
		},
		{
			name:    "indented header-like line stays plain YAML and breaks the mapping",
			body:    "--- !u!1 &100\nGameObject:\n  m_Name: A\n  --- !u!1 &998\n",
			invalid: true,
		},
		{
			name:    "header with trailing token is not a header and stays an undeclared tag",
			body:    "--- !u!1 &100 extra\nGameObject:\n  m_Name: A\n",
			invalid: false,
		},
		{
			name: "no headers means no decoding even for malformed YAML",
			body: "{{{ not: yaml: at all\n%TAG !u! tag:unity3d.com,2011:\n",
		},
		{
			name: "tag directive only counts at the start of a line",
			body: "--- !u!1 &100\nGameObject:\n  m_Name: 'a %TAG b'\n  other: x %TAG y\n",
			want: [][3]string{{"100", "GameObject", "a %TAG b"}},
		},
		{
			name:    "malformed document after a header marks the asset invalid",
			body:    "--- !u!1 &100\nGameObject:\n  m_Name: [unterminated\n",
			invalid: true,
		},
		{
			name: "document without header takes the ID of the header at the same position",
			body: "a: 1\n---\nb: 2\n--- !u!1 &5\nGameObject:\n  m_Name: X\n",
			want: [][3]string{{"5", "a", "a 5"}},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			parsed, got := parsedUnityObjects(t, "Assets/Scene.unity", test.body)
			if !reflect.DeepEqual(got, test.want) {
				t.Fatalf("objects = %#v, want %#v", got, test.want)
			}
			if parsed.invalidAsset != test.invalid {
				t.Fatalf("invalidAsset = %v, want %v", parsed.invalidAsset, test.invalid)
			}
		})
	}
}

func TestUnityNormalizerOutput(t *testing.T) {
	body := "%YAML 1.1\r\n%TAG !u! tag:unity3d.com,2011:\r\n%TAG bare\n--- !u!1 &100\r\nA: 1\n--- !u!2 &-3 stripped \nB: '--- !u!1 &9'\n  --- !u!1 &9\n--- !u!1 &1 x\n--- !u!1 &4"
	want := "%YAML 1.1\r\n# Unity tag directive\r\n# Unity tag directive\n---\nA: 1\n---\nB: '--- !u!1 &9'\n  --- !u!1 &9\n--- !u!1 &1 x\n---"
	readers := map[string]func(io.Reader) io.Reader{
		"whole":    func(r io.Reader) io.Reader { return r },
		"one byte": iotest.OneByteReader,
		"half":     iotest.HalfReader,
		"data err": iotest.DataErrReader,
	}
	for name, wrap := range readers {
		t.Run(name, func(t *testing.T) {
			headers := unityDocumentHeaders(body)
			got, err := io.ReadAll(wrap(&unityNormalizer{body: body, headers: headers}))
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != want {
				t.Fatalf("normalized = %q, want %q", got, want)
			}
		})
	}
}

func TestUnityDocumentHeadersReportLocalIDs(t *testing.T) {
	body := "x\n--- !u!1 &100\r\n--- !u!4 &-7 stripped\n--- !u!4 &x\n"
	var ids []string
	for _, header := range unityDocumentHeaders(body) {
		ids = append(ids, body[header.idStart:header.idEnd])
	}
	if !reflect.DeepEqual(ids, []string{"100", "-7"}) {
		t.Fatalf("ids = %#v", ids)
	}
}
