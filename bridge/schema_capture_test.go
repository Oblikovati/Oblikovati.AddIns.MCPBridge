// SPDX-License-Identifier: GPL-2.0-only

package bridge

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"oblikovati.org/api/wire"
)

type callbackHost struct {
	fn func(method string, req []byte) ([]byte, error)
}

func (h *callbackHost) Call(method string, req []byte) ([]byte, error) {
	return h.fn(method, req)
}

func TestAddInsCallAutomationAcceptsJSONObjectArgs(t *testing.T) {
	host := &fakeHost{reply: []byte(`{"result":{"id":"WING_1"}}`)}
	cs := connect(t, host)
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "addins_call_automation",
		Arguments: map[string]any{
			"id":     "org.oblikovati.openvsp",
			"method": "openvsp.component.add",
			"args":   map[string]any{"typeName": "Wing"},
		},
	})
	if err != nil {
		t.Fatalf("CallTool protocol error: %v", err)
	}
	if res.IsError {
		t.Fatalf("addins_call_automation returned error: %s", firstText(t, res))
	}
	if host.lastMethod != wire.MethodAddInsCallAutomation {
		t.Fatalf("method = %q, want %q", host.lastMethod, wire.MethodAddInsCallAutomation)
	}
	var forwarded struct {
		ID     string          `json:"id"`
		Method string          `json:"method"`
		Args   json.RawMessage `json:"args"`
	}
	if err := json.Unmarshal(host.lastReq, &forwarded); err != nil {
		t.Fatalf("unmarshal forwarded req: %v (%s)", err, host.lastReq)
	}
	if string(forwarded.Args) != `{"typeName":"Wing"}` {
		t.Fatalf("forwarded args = %s, want {\"typeName\":\"Wing\"}", forwarded.Args)
	}
}

func TestSetClippingPlanesAcceptsArrayPointAndVector(t *testing.T) {
	host := &fakeHost{reply: []byte(`{"planes":[{"origin":[500,0,0],"normal":[1,0,0]}],"capVisible":true}`)}
	cs := connect(t, host)
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "set_clipping_planes",
		Arguments: map[string]any{
			"planes": []map[string]any{
				{"origin": []float64{500, 0, 0}, "normal": []float64{1, 0, 0}},
			},
			"capVisible": true,
		},
	})
	if err != nil {
		t.Fatalf("CallTool protocol error: %v", err)
	}
	if res.IsError {
		t.Fatalf("set_clipping_planes returned error: %s", firstText(t, res))
	}
	if host.lastMethod != wire.MethodViewSetClippingPlanes {
		t.Fatalf("method = %q, want %q", host.lastMethod, wire.MethodViewSetClippingPlanes)
	}
	var forwarded wire.SetClippingPlanesArgs
	if err := json.Unmarshal(host.lastReq, &forwarded); err != nil {
		t.Fatalf("unmarshal forwarded req: %v (%s)", err, host.lastReq)
	}
	if len(forwarded.Planes) != 1 || forwarded.Planes[0].Origin.X != 500 || forwarded.Planes[0].Normal.X != 1 {
		t.Fatalf("unexpected forwarded planes: %+v", forwarded)
	}
}

func TestCaptureWindowHandlesSynchronousAndAsyncWrites(t *testing.T) {
	pngBytes := []byte("\x89PNG\r\n\x1a\nfake-png-data")

	t.Run("synchronous write with coarse mtime", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "sync.png")
		host := &callbackHost{fn: func(_ string, _ []byte) ([]byte, error) {
			if err := os.WriteFile(path, pngBytes, 0o600); err != nil {
				return nil, err
			}
			// Simulate Linux coarse kernel mtime slightly before time.Now().
			coarse := time.Now().Add(-5 * time.Millisecond)
			_ = os.Chtimes(path, coarse, coarse)
			return json.Marshal(captureReply{Path: path, Width: 1280, Height: 720})
		}}
		cs := connect(t, host)
		res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
			Name:      "capture_window",
			Arguments: map[string]any{"path": path},
		})
		if err != nil || res.IsError {
			t.Fatalf("capture_window failed: err=%v res=%+v", err, res)
		}
		img, ok := res.Content[0].(*mcp.ImageContent)
		if !ok || string(img.Data) != string(pngBytes) {
			t.Fatalf("unexpected image content: %#v", res.Content[0])
		}
	})

	t.Run("asynchronous overwrite waits for fresh frame", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "async.png")
		oldBytes := []byte("old-stale-png")
		if err := os.WriteFile(path, oldBytes, 0o600); err != nil {
			t.Fatalf("seed old file: %v", err)
		}
		oldTime := time.Now().Add(-2 * time.Second)
		_ = os.Chtimes(path, oldTime, oldTime)

		host := &callbackHost{fn: func(_ string, _ []byte) ([]byte, error) {
			go func() {
				time.Sleep(60 * time.Millisecond)
				_ = os.WriteFile(path, pngBytes, 0o600)
			}()
			return json.Marshal(captureReply{Path: path, Width: 640, Height: 480})
		}}
		cs := connect(t, host)
		res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
			Name:      "capture_viewport",
			Arguments: map[string]any{"path": path},
		})
		if err != nil || res.IsError {
			t.Fatalf("capture_viewport failed: err=%v res=%+v", err, res)
		}
		img, ok := res.Content[0].(*mcp.ImageContent)
		if !ok || string(img.Data) != string(pngBytes) {
			t.Fatalf("got stale or invalid image bytes: %q", string(img.Data))
		}
	})
}
