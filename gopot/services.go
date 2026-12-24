package main

import (
	"bufio"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"
)

const (
	maxInput    = 16 << 10 // octets lus par session
	maxField    = 256      // longueur maximale d'un champ journalisé
	maxAttempts = 3
	maxLines    = 30 // évite qu'une session inonde le journal
)

type Session struct {
	conn    net.Conn
	r       *bufio.Reader
	log     *slog.Logger
	lines   int
	afterCR bool
}

func newSession(c net.Conn, log *slog.Logger) *Session {
	return &Session{conn: c, r: bufio.NewReader(io.LimitReader(c, maxInput)), log: log}
}

func (s *Session) send(msg string) { io.WriteString(s.conn, msg) }

// line lit une ligne, y compris la dernière sans retour à la ligne.
func (s *Session) line() (string, bool) {
	if s.lines >= maxLines {
		return "", false
	}
	var raw []byte // borné par maxInput
	for {
		c, err := s.r.ReadByte()
		if err != nil {
			if len(raw) == 0 {
				return "", false
			}
			break
		}
		// "\r\n" et "\r\x00" : ignorer le second octet sans bloquer après "\r".
		afterCR := s.afterCR
		s.afterCR = c == '\r'
		if afterCR && (c == '\n' || c == 0) {
			continue
		}
		if c == '\r' || c == '\n' {
			break
		}
		raw = append(raw, c)
	}
	s.lines++
	return clean(string(raw)), true
}

// clean retire les négociations Telnet et les caractères de contrôle.
func clean(raw string) string {
	var b []byte
	for i := 0; i < len(raw); i++ {
		switch c := raw[i]; {
		case c == 0xff && i+1 < len(raw): // IAC
			switch cmd := raw[i+1]; {
			case cmd == 0xfa: // sous-négociation, jusqu'à IAC SE
				end := strings.Index(raw[i+2:], "\xff\xf0")
				if end < 0 {
					return clip(string(b))
				}
				i += end + 3
			case cmd >= 0xfb && cmd <= 0xfe:
				i += 2
			default:
				i++
			}
		case c >= 0x20 && c != 0x7f:
			b = append(b, c)
		}
	}
	return clip(string(b))
}

// clip borne la longueur d'un champ et garantit un UTF-8 valide.
func clip(v string) string {
	if len(v) > maxField {
		v = v[:maxField]
	}
	return strings.ToValidUTF8(v, "")
}

func serveFTP(s *Session) {
	s.send("220 (vsFTPd 3.0.3)\r\n")
	user, attempts := "", 0
	for attempts < maxAttempts {
		l, ok := s.line()
		if !ok {
			return
		}
		cmd, arg, _ := strings.Cut(l, " ")
		switch strings.ToUpper(cmd) {
		case "USER":
			user = arg
			s.send("331 Please specify the password.\r\n")
		case "PASS":
			attempts++
			s.log.Info("identifiants", "user", user, "password", arg)
			s.send("530 Login incorrect.\r\n")
		case "QUIT":
			s.send("221 Goodbye.\r\n")
			return
		default:
			s.log.Info("commande", "data", l)
			s.send("530 Please login with USER and PASS.\r\n")
		}
	}
}

func serveTelnet(s *Session) {
	s.send("Ubuntu 22.04 LTS\r\n")
	for i := 0; i < maxAttempts; i++ {
		s.send("login: ")
		user, ok := s.line()
		if !ok {
			return
		}
		s.send("\xff\xfb\x01Password: ") // masque la saisie
		pass, ok := s.line()
		if !ok {
			return
		}
		s.log.Info("identifiants", "user", user, "password", pass)
		s.send("\xff\xfc\x01\r\nLogin incorrect\r\n")
	}
}

const loginPage = `<!doctype html><meta charset="utf-8"><title>Admin</title>
<h1>Administration</h1>
<form method="post" action="/login">
<input name="username" placeholder="Utilisateur">
<input name="password" type="password" placeholder="Mot de passe">
<button>Connexion</button></form>`

// serveHTTP traite une seule requête puis ferme la connexion.
func serveHTTP(s *Session) {
	req, err := http.ReadRequest(s.r)
	if err != nil {
		return
	}
	s.log.Info("requête", "method", clip(req.Method), "path", clip(req.URL.RequestURI()),
		"user_agent", clip(req.UserAgent()))

	status, body := http.StatusOK, loginPage
	switch {
	case req.Method == http.MethodPost && req.URL.Path == "/login":
		req.Body = io.NopCloser(io.LimitReader(req.Body, 4096))
		if req.ParseForm() == nil {
			s.log.Info("identifiants", "user", clip(req.PostFormValue("username")),
				"password", clip(req.PostFormValue("password")))
		}
		status = http.StatusUnauthorized
	case req.URL.Path != "/" && req.URL.Path != "/admin":
		status, body = http.StatusNotFound, "Not Found"
	}
	res := &http.Response{
		Request: req, StatusCode: status, ProtoMajor: 1, ProtoMinor: 1, Close: true,
		Header:        http.Header{"Server": {"nginx/1.18.0"}, "Content-Type": {"text/html; charset=utf-8"}},
		ContentLength: int64(len(body)),
		Body:          io.NopCloser(strings.NewReader(body)),
	}
	res.Write(s.conn)
}
