package api

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"lumieres/backend/internal/model"
)

// silence is a WAV file of half a second.
func silence() []byte {
	const rate, size = 8000, 8000
	var b bytes.Buffer
	b.WriteString("RIFF")
	_ = binary.Write(&b, binary.LittleEndian, uint32(36+size))
	b.WriteString("WAVEfmt ")
	for _, v := range []any{uint32(16), uint16(1), uint16(1), uint32(rate), uint32(rate * 2), uint16(2), uint16(16)} {
		_ = binary.Write(&b, binary.LittleEndian, v)
	}
	b.WriteString("data")
	_ = binary.Write(&b, binary.LittleEndian, uint32(size))
	b.Write(make([]byte, size))
	return b.Bytes()
}

func sendSound(t *testing.T, srv *Server, method, path, meta string, files map[string][]byte) (int, model.Sound) {
	t.Helper()
	names := map[string]string{"audio": "Klaxon été.wav", "image": "icone.PNG", "bad": "x.txt"}
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	_ = form.WriteField("meta", meta)
	for field, content := range files {
		name := names[field]
		if field == "bad" {
			field = "audio"
		}
		part, _ := form.CreateFormFile(field, name)
		_, _ = part.Write(content)
	}
	_ = form.Close()
	req := httptest.NewRequest(method, path, &body)
	req.Header.Set("Content-Type", form.FormDataContentType())
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	var snd model.Sound
	_ = json.Unmarshal(rec.Body.Bytes(), &snd)
	return rec.Code, snd
}

func fileCount(t *testing.T, srv *Server) int {
	t.Helper()
	entries, err := os.ReadDir(srv.soundsDir)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return len(entries)
}

func TestSoundLifecycle(t *testing.T) {
	srv, st := newDetectionServer(t, "")
	meta := `{"name":" Klaxon ","icon":"bugle","volume":3,"file":"../../etc/passwd"}`
	code, snd := sendSound(t, srv, "POST", "/api/sounds", meta, map[string][]byte{"audio": silence(), "image": []byte("png")})
	if code != http.StatusOK || snd.Name != "Klaxon" || snd.DurationMs != 500 || snd.Volume != 1 ||
		snd.FileName != "Klaxon été.wav" || snd.Image == "" {
		t.Fatalf("création : %d %+v", code, snd)
	}
	if n := fileCount(t, srv); n != 2 {
		t.Fatalf("%d fichiers, attendu 2", n)
	}

	// Renamed: the files stay.
	raw, _ := json.Marshal(snd)
	code, same := sendSound(t, srv, "PUT", "/api/sounds/"+snd.ID, string(raw), nil)
	if code != http.StatusOK || same != snd {
		t.Fatalf("modification : %d %+v", code, same)
	}
	// The file name the app gives wins over the one of the uploaded copy.
	_, named := sendSound(t, srv, "PUT", "/api/sounds/"+snd.ID, `{"name":"Klaxon","fileName":"vrai nom.mp3","image":"x"}`, map[string][]byte{"audio": silence()})
	if named.FileName != "vrai nom.mp3" || named.Image != snd.Image || fileCount(t, srv) != 2 {
		t.Fatalf("nom du fichier : %+v", named)
	}
	// New audio, icon removed: the old files go.
	code, next := sendSound(t, srv, "PUT", "/api/sounds/"+snd.ID, `{"name":"Klaxon"}`, map[string][]byte{"audio": silence()})
	if code != http.StatusOK || next.File == snd.File || next.Image != "" || fileCount(t, srv) != 1 {
		t.Fatalf("remplacement : %d %+v, %d fichiers", code, next, fileCount(t, srv))
	}

	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest("DELETE", "/api/sounds/"+snd.ID, nil))
	if rec.Code != http.StatusNoContent || len(st.Sounds()) != 0 || fileCount(t, srv) != 0 {
		t.Fatalf("suppression : %d, %d sons, %d fichiers", rec.Code, len(st.Sounds()), fileCount(t, srv))
	}
}

func TestSoundRefusals(t *testing.T) {
	srv, st := newDetectionServer(t, "")
	for name, c := range map[string]struct {
		meta  string
		files map[string][]byte
	}{
		"sans fichier":   {`{"name":"Klaxon"}`, nil},
		"sans texte":     {`{"name":" "}`, map[string][]byte{"audio": silence()}},
		"pas de l'audio": {`{"name":"Klaxon"}`, map[string][]byte{"audio": []byte("bonjour")}},
		"autre format":   {`{"name":"Klaxon"}`, map[string][]byte{"bad": silence()}},
	} {
		if code, _ := sendSound(t, srv, "POST", "/api/sounds", c.meta, c.files); code != http.StatusBadRequest {
			t.Errorf("%s : %d, attendu 400", name, code)
		}
	}
	if len(st.Sounds()) != 0 || fileCount(t, srv) != 0 {
		t.Fatalf("il reste %d sons et %d fichiers", len(st.Sounds()), fileCount(t, srv))
	}
}
