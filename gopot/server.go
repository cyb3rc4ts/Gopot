package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"sync"
	"sync/atomic"
	"time"
)

const (
	maxConns   = 200
	maxPerIP   = 5
	sessionTTL = 30 * time.Second
)

// Handler simule un protocole sur une connexion.
type Handler func(*Session)

type Service struct {
	Name, Port string
	Handle     Handler
}

type Server struct {
	host   string
	log    *slog.Logger
	mu     sync.Mutex
	perIP  map[string]int
	total  int
	closed bool
	conns  map[net.Conn]struct{}
	wg     sync.WaitGroup
	lastID atomic.Uint64
}

func NewServer(host string, log *slog.Logger) *Server {
	return &Server{host: host, log: log, perIP: map[string]int{}, conns: map[net.Conn]struct{}{}}
}

// Run écoute sur tous les services jusqu'à l'annulation du contexte.
func (s *Server) Run(ctx context.Context, services []Service) error {
	var listeners []net.Listener
	closeAll := func() {
		for _, l := range listeners {
			l.Close()
		}
	}
	for _, svc := range services {
		if svc.Port == "" {
			continue
		}
		l, err := net.Listen("tcp", net.JoinHostPort(s.host, svc.Port))
		if err != nil {
			closeAll()
			return fmt.Errorf("service %s : %w", svc.Name, err)
		}
		listeners = append(listeners, l)
		s.log.Info("écoute", "service", svc.Name, "addr", l.Addr().String())
		s.wg.Add(1)
		go s.accept(l, svc)
	}
	if len(listeners) == 0 {
		return errors.New("aucun service activé")
	}
	<-ctx.Done()
	closeAll()
	s.mu.Lock()
	s.closed = true
	for c := range s.conns {
		c.Close()
	}
	s.mu.Unlock()
	s.wg.Wait()
	return nil
}

func (s *Server) accept(l net.Listener, svc Service) {
	defer s.wg.Done()
	for {
		conn, err := l.Accept()
		if errors.Is(err, net.ErrClosed) {
			return
		}
		if err != nil {
			s.log.Error("accept", "err", err)
			time.Sleep(time.Second)
			continue
		}
		ip, _, _ := net.SplitHostPort(conn.RemoteAddr().String())
		key := limitKey(ip)
		if !s.acquire(key, conn) {
			conn.Close()
			continue
		}
		s.wg.Add(1)
		go func() {
			defer s.wg.Done()
			defer s.release(key, conn)
			defer conn.Close()
			conn.SetDeadline(time.Now().Add(sessionTTL))
			start := time.Now()
			sess := newSession(conn, s.log.With("service", svc.Name, "ip", ip,
				"session", s.lastID.Add(1)))
			sess.log.Info("connexion")
			svc.Handle(sess)
			sess.log.Info("fin", "duree_ms", time.Since(start).Milliseconds())
		}()
	}
}

// limitKey regroupe les adresses IPv6 par /64 : un seul attaquant en
// possède généralement des milliards.
func limitKey(ip string) string {
	addr, err := netip.ParseAddr(ip)
	if err != nil || addr.Unmap().Is4() {
		return ip
	}
	prefix, _ := addr.WithZone("").Prefix(64)
	return prefix.String()
}

func (s *Server) acquire(ip string, c net.Conn) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.total >= maxConns || s.perIP[ip] >= maxPerIP {
		return false
	}
	s.total++
	s.perIP[ip]++
	s.conns[c] = struct{}{}
	return true
}

func (s *Server) release(ip string, c net.Conn) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.total--
	if s.perIP[ip]--; s.perIP[ip] == 0 {
		delete(s.perIP, ip)
	}
	delete(s.conns, c)
}
