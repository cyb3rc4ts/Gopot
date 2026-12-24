package main

import (
	"bytes"
	"io"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

// play envoie input au handler et retourne le journal produit.
func play(t *testing.T, h Handler, input string) string {
	t.Helper()
	client, server := net.Pipe()
	var logs bytes.Buffer
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer server.Close()
		h(newSession(server, slog.New(slog.NewJSONHandler(&logs, nil))))
	}()
	go io.Copy(io.Discard, client)
	io.WriteString(client, input)
	client.Close()
	<-done
	return logs.String()
}

func TestCredentialsAreLogged(t *testing.T) {
	form := "username=root&password=toor"
	cases := map[string]struct {
		h     Handler
		input string
	}{
		"ftp":    {serveFTP, "USER root\r\nPASS toor\r\n"},
		"telnet": {serveTelnet, "\xff\xfb\x01root\r\ntoor\r\n"},
		"http": {serveHTTP, "POST /login HTTP/1.1\r\nHost: x\r\n" +
			"Content-Type: application/x-www-form-urlencoded\r\nContent-Length: 27\r\n\r\n" + form},
	}
	for name, c := range cases {
		out := play(t, c.h, c.input)
		if !strings.Contains(out, `"user":"root","password":"toor"`) {
			t.Errorf("%s : identifiants absents : %s", name, out)
		}
	}
}

func TestPerIPLimit(t *testing.T) {
	s := NewServer("127.0.0.1", slog.Default())
	for i := 0; i < maxPerIP; i++ {
		c, _ := net.Pipe()
		if !s.acquire("1.2.3.4", c) {
			t.Fatal("refus prématuré")
		}
	}
	c, _ := net.Pipe()
	if s.acquire("1.2.3.4", c) {
		t.Fatal("limite par IP non appliquée")
	}
}

func TestInputEdgeCases(t *testing.T) {
	out := play(t, serveFTP, "USER été\r\nPASS "+strings.Repeat("a", 5000))
	if !strings.Contains(out, `"user":"été","password":"aaaa`) {
		t.Errorf("accents ou dernière ligne perdus : %.300s", out)
	}
	if n := strings.Count(play(t, serveFTP, strings.Repeat("X\n", 1000)), "\n"); n > maxLines {
		t.Errorf("journal inondé : %d lignes", n)
	}
	if got := clean("\xff\xfa\x1f\x00P\x00\x18\xff\xf0root\r\n"); got != "root" {
		t.Errorf("sous-négociation mal filtrée : %q", got)
	}
}

func TestRotation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "e.jsonl")
	r, err := openLog(path, 10)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	r.Write([]byte("12345678"))
	r.Write([]byte("abcdefgh"))
	old, _ := os.ReadFile(path + ".1")
	cur, _ := os.ReadFile(path)
	if string(old) != "12345678" || string(cur) != "abcdefgh" {
		t.Errorf("rotation incorrecte : %q %q", old, cur)
	}
}

func TestLineEndings(t *testing.T) {
	for _, end := range []string{"\r\n", "\n", "\r\x00", "\r"} {
		out := play(t, serveTelnet, "root"+end+"toor"+end)
		if !strings.Contains(out, `"user":"root","password":"toor"`) {
			t.Errorf("fin de ligne %q : %s", end, out)
		}
	}
}

func TestLimitKey(t *testing.T) {
	if limitKey("2001:db8::1") != limitKey("2001:db8::ffff") {
		t.Error("même /64 compté séparément")
	}
	if limitKey("1.2.3.4") == limitKey("1.2.3.5") {
		t.Error("IPv4 regroupées")
	}
}

func TestRotationFailureKeepsEvents(t *testing.T) {
	path := filepath.Join(t.TempDir(), "e.jsonl")
	if err := os.MkdirAll(filepath.Join(path+".1", "bloque"), 0o700); err != nil {
		t.Fatal(err)
	}
	r, err := openLog(path, 10)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	r.Write([]byte("12345678"))
	r.Write([]byte("abcdefgh"))
	if got, _ := os.ReadFile(path); string(got) != "12345678abcdefgh" {
		t.Errorf("événement perdu : %q", got)
	}
}

func FuzzClean(f *testing.F) {
	f.Add("\xff\xfa\x1f\xff\xf0root")
	f.Fuzz(func(t *testing.T, in string) {
		if out := clean(in); len(out) > maxField || !utf8.ValidString(out) {
			t.Errorf("sortie invalide : %q", out)
		}
	})
}
