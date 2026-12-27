package server

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/DGameking/taildesk/internal/config"
	"github.com/DGameking/taildesk/internal/engine"
	"github.com/DGameking/taildesk/internal/update"
)

//go:embed web/static
var staticFS embed.FS

type Updater interface {
	CheckAll(ctx context.Context, taildesk, tailscale, rustdesk string) ([]update.Info, error)
}

type Action struct {
	At      string `json:"at"`
	Message string `json:"message"`
	OK      bool   `json:"ok"`
}

type options struct {
	Engine  *engine.Engine
	Updater Updater
	Version string
	Token   string
	Repo    string
}

type Server struct {
	engine  *engine.Engine
	updater Updater
	version string
	token   string

	mu          sync.Mutex
	actions     []Action
	lastConnect time.Time
	autoMu      sync.Mutex
	autoStarted bool
	updatesMu   sync.Mutex
	updates     []update.Info
	updateAt    time.Time
}

func New(eng *engine.Engine, repo, version, token string) *Server {
	updater := update.NewClient(repo)
	if repo == "" {
		updater = update.NewClient("DGameking/taildesk")
	}
	s := &Server{engine: eng, updater: updater, version: version, token: token}
	if cfg, err := config.Load(); err == nil && cfg.AutoConnect && strings.TrimSpace(cfg.DefaultTarget) != "" {
		s.startAuto()
	}
	return s
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	sub, err := fs.Sub(staticFS, "web/static")
	if err != nil {
		// This is a build-time constant; fail loudly rather than serve a blank page.
		panic(err)
	}
	mux.HandleFunc("/api/", s.withAuth(s.handleAPI))
	mux.HandleFunc("/app.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		http.ServeFileFS(w, r, sub, "app.js")
	})
	mux.HandleFunc("/styles.css", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		http.ServeFileFS(w, r, sub, "styles.css")
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		b, err := fs.ReadFile(sub, "index.html")
		if err != nil {
			http.Error(w, "web UI missing", http.StatusInternalServerError)
			return
		}
		html := strings.ReplaceAll(string(b), "__TAILDESK_TOKEN__", s.token)
		html = strings.ReplaceAll(html, "__TAILDESK_VERSION__", s.version)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write([]byte(html))
	})
	return mux
}

func (s *Server) withAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+s.token {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "error": "unauthorized"})
			return
		}
		next(w, r)
	}
}

type connectRequest struct {
	Target string `json:"target"`
}

type passwordRequest struct {
	Password string `json:"password"`
}

type settingsRequest struct {
	DefaultTarget string `json:"default_target"`
	AutoConnect   bool   `json:"auto_connect"`
}

type apiResponse struct {
	OK    bool   `json:"ok"`
	Error string `json:"error,omitempty"`
	Data  any    `json:"data,omitempty"`
}

func (s *Server) handleAPI(w http.ResponseWriter, r *http.Request) {
	switch strings.TrimPrefix(r.URL.Path, "/api/") {
	case "status":
		if r.Method != http.MethodGet {
			methodNotAllowed(w)
			return
		}
		st, err := s.engine.Status()
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, apiResponse{OK: false, Error: err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, apiResponse{OK: true, Data: st})

	case "devices":
		if r.Method != http.MethodGet {
			methodNotAllowed(w)
			return
		}
		devices, err := s.engine.Devices()
		if err != nil {
			writeJSON(w, http.StatusBadGateway, apiResponse{OK: false, Error: err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, apiResponse{OK: true, Data: devices})

	case "connect":
		if r.Method != http.MethodPost {
			methodNotAllowed(w)
			return
		}
		var req connectRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, apiResponse{OK: false, Error: "invalid JSON body"})
			return
		}
		res, err := s.engine.ConnectTarget(req.Target)
		if err != nil {
			s.record(false, err.Error())
			writeJSON(w, http.StatusBadGateway, apiResponse{OK: false, Error: err.Error()})
			return
		}
		s.record(true, res.Message)
		writeJSON(w, http.StatusOK, apiResponse{OK: true, Data: res})

	case "password":
		if r.Method == http.MethodPost {
			var req passwordRequest
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
				writeJSON(w, http.StatusBadRequest, apiResponse{OK: false, Error: "invalid JSON body"})
				return
			}
			if err := s.engine.SetPassword(req.Password); err != nil {
				writeJSON(w, http.StatusBadRequest, apiResponse{OK: false, Error: err.Error()})
				return
			}
			s.record(true, "RustDesk 密码已更新")
			writeJSON(w, http.StatusOK, apiResponse{OK: true, Data: map[string]bool{"password_set": true}})
			return
		}
		if r.Method == http.MethodDelete {
			if err := s.engine.ClearPassword(); err != nil {
				writeJSON(w, http.StatusBadRequest, apiResponse{OK: false, Error: err.Error()})
				return
			}
			s.record(true, "RustDesk 密码已清除")
			writeJSON(w, http.StatusOK, apiResponse{OK: true, Data: map[string]bool{"password_set": false}})
			return
		}
		methodNotAllowed(w)

	case "settings":
		if r.Method != http.MethodPost {
			methodNotAllowed(w)
			return
		}
		var req settingsRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, apiResponse{OK: false, Error: "invalid JSON body"})
			return
		}
		cfg, err := config.Load()
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, apiResponse{OK: false, Error: err.Error()})
			return
		}
		cfg.DefaultTarget = strings.TrimSpace(req.DefaultTarget)
		cfg.AutoConnect = req.AutoConnect
		if cfg.Port == 0 {
			cfg.Port = config.DefaultPort
		}
		if err := config.Save(cfg); err != nil {
			writeJSON(w, http.StatusInternalServerError, apiResponse{OK: false, Error: err.Error()})
			return
		}
		if cfg.AutoConnect {
			s.startAuto()
			s.record(true, fmt.Sprintf("已启用自动连接: %s", cfg.DefaultTarget))
		} else {
			s.record(true, "自动连接已关闭")
		}
		writeJSON(w, http.StatusOK, apiResponse{OK: true, Data: cfg})

	case "doctor":
		if r.Method != http.MethodGet {
			methodNotAllowed(w)
			return
		}
		checks, err := s.engine.Doctor()
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, apiResponse{OK: false, Error: err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, apiResponse{OK: true, Data: checks})

	case "updates":
		if r.Method != http.MethodGet {
			methodNotAllowed(w)
			return
		}
		refresh := r.URL.Query().Get("refresh") == "true"
		infos, err := s.updatesFor(refresh)
		if err != nil {
			writeJSON(w, http.StatusBadGateway, apiResponse{OK: false, Error: err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, apiResponse{OK: true, Data: infos})

	case "activity":
		if r.Method != http.MethodGet {
			methodNotAllowed(w)
			return
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		writeJSON(w, http.StatusOK, apiResponse{OK: true, Data: s.actions})

	default:
		writeJSON(w, http.StatusNotFound, apiResponse{OK: false, Error: "not found"})
	}
}

func (s *Server) updatesFor(refresh bool) ([]update.Info, error) {
	s.updatesMu.Lock()
	defer s.updatesMu.Unlock()
	if !refresh && s.updates != nil && time.Since(s.updateAt) < 6*time.Hour {
		return s.updates, nil
	}
	st, err := s.engine.Status()
	if err != nil {
		return nil, err
	}
	infos, err := s.updater.CheckAll(context.Background(), s.version, st.Tailscale.Version, st.RustDesk.Version)
	if err != nil {
		return infos, err
	}
	s.updates = infos
	s.updateAt = time.Now()
	return infos, nil
}

func (s *Server) record(ok bool, message string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.actions = append(s.actions, Action{At: time.Now().Format(time.RFC3339), Message: message, OK: ok})
	if len(s.actions) > 50 {
		s.actions = append(s.actions[:0], s.actions[len(s.actions)-50:]...)
	}
}

func (s *Server) startAuto() {
	s.mu.Lock()
	if s.autoStarted {
		s.mu.Unlock()
		return
	}
	s.autoStarted = true
	s.mu.Unlock()

	go func() {
		time.Sleep(3 * time.Second)
		s.tryAuto()
		ticker := time.NewTicker(60 * time.Second)
		defer ticker.Stop()
		for range ticker.C {
			s.tryAuto()
		}
	}()
}

func (s *Server) tryAuto() {
	s.autoMu.Lock()
	defer s.autoMu.Unlock()
	if time.Since(s.lastConnect) < 2*time.Minute {
		return
	}
	cfg, err := config.Load()
	if err != nil || !cfg.AutoConnect || strings.TrimSpace(cfg.DefaultTarget) == "" {
		return
	}
	res, err := s.engine.ConnectTarget(cfg.DefaultTarget)
	if err != nil {
		s.record(false, "自动连接失败: "+err.Error())
		return
	}
	s.lastConnect = time.Now()
	s.record(true, "自动连接: "+res.Message)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func methodNotAllowed(w http.ResponseWriter) {
	writeJSON(w, http.StatusMethodNotAllowed, apiResponse{OK: false, Error: "method not allowed"})
}
