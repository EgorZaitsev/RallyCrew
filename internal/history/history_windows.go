// Package history stores the host's stage results in Windows' built-in SQLite.
package history

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"unsafe"
)

type Point struct {
	Distance float64 `json:"distance"`
	Speed    float64 `json:"speed"`
}

type Run struct {
	ID            string  `json:"id"`
	Route         string  `json:"route"`
	Direction     string  `json:"direction"`
	Pilot         string  `json:"pilot"`
	Navigator     string  `json:"navigator"`
	PilotName     string  `json:"pilotName"`
	NavigatorName string  `json:"navigatorName"`
	Status        string  `json:"status"`
	Time          float64 `json:"time"`
	RawTime       float64 `json:"rawTime"`
	Source        string  `json:"source"`
	Points        []Point `json:"points,omitempty"`
}

type Store struct {
	mu       sync.Mutex
	db       uintptr
	dll      *syscall.LazyDLL
	activeID string
}

var kernel = syscall.NewLazyDLL("kernel32.dll")

func Open(path string) (*Store, error) {
	// Resolve the system directory before loading the DLL beside user-selected files.
	var dir [261]uint16
	n, _, e := kernel.NewProc("GetSystemDirectoryW").Call(uintptr(unsafe.Pointer(&dir[0])), uintptr(len(dir)))
	if n == 0 || n >= uintptr(len(dir)) {
		return nil, fmt.Errorf("каталог Windows: %w", e)
	}
	dll := syscall.NewLazyDLL(filepath.Join(syscall.UTF16ToString(dir[:]), "winsqlite3.dll"))
	if err := dll.Load(); err != nil {
		return nil, fmt.Errorf("загрузка SQLite: %w", err)
	}
	name, err := syscall.BytePtrFromString(path)
	if err != nil {
		return nil, err
	}
	s := &Store{dll: dll}
	rc, _, _ := dll.NewProc("sqlite3_open_v2").Call(uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(&s.db)), 6, 0)
	if rc != 0 {
		err := s.check(rc)
		s.Close()
		return nil, err
	}
	if err := s.exec("PRAGMA busy_timeout=3000; CREATE TABLE IF NOT EXISTS attempts(id TEXT PRIMARY KEY, summary BLOB NOT NULL, points BLOB NOT NULL)"); err != nil {
		s.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) check(rc uintptr) error {
	if rc == 0 {
		return nil
	}
	if s.db != 0 {
		ptr, _, _ := s.dll.NewProc("sqlite3_errmsg16").Call(s.db)
		if ptr != 0 {
			n, _, _ := kernel.NewProc("lstrlenW").Call(ptr)
			if n > 0 && n < 65536 {
				buf := make([]uint16, n)
				kernel.NewProc("RtlMoveMemory").Call(uintptr(unsafe.Pointer(&buf[0])), ptr, n*2)
				return fmt.Errorf("SQLite (%d): %s", rc, syscall.UTF16ToString(buf))
			}
		}
	}
	return fmt.Errorf("SQLite (%d)", rc)
}

func (s *Store) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db == 0 {
		return nil
	}
	rc, _, _ := s.dll.NewProc("sqlite3_close").Call(s.db)
	if err := s.check(rc); err != nil {
		return err
	}
	s.db = 0
	return nil
}

func (s *Store) exec(query string) error {
	sql, err := syscall.BytePtrFromString(query)
	if err != nil {
		return err
	}
	rc, _, _ := s.dll.NewProc("sqlite3_exec").Call(s.db, uintptr(unsafe.Pointer(sql)), 0, 0, 0)
	return s.check(rc)
}

// Use SQLite blob literals for dynamic data; their alphabet is exclusively hex.
func blob(b []byte) string { return "X'" + hex.EncodeToString(b) + "'" }

// Save writes all transitions atomically, including both sides of a restart.
func (s *Store) Save(runs ...Run) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db == 0 {
		return os.ErrClosed
	}
	if err := s.exec("BEGIN IMMEDIATE"); err != nil {
		return err
	}
	committed := false
	defer func() {
		if !committed {
			_ = s.exec("ROLLBACK")
		}
	}()
	for _, run := range runs {
		if run.Status == "running" {
			// A new process opening the database sees an interrupted checkpoint.
			run.Status = "interrupted"
		}
		points, err := json.Marshal(run.Points)
		if err != nil {
			return err
		}
		run.Points = nil
		summary, err := json.Marshal(run)
		if err != nil {
			return err
		}
		id := "CAST(" + blob([]byte(run.ID)) + " AS TEXT)"
		// UPDATE keeps the rowid (start order) stable for amendments.
		if err := s.exec("INSERT OR IGNORE INTO attempts VALUES(" + id + ",X'',X''); UPDATE attempts SET summary=" + blob(summary) + ",points=" + blob(points) + " WHERE id=" + id); err != nil {
			return err
		}
	}
	if err := s.exec("COMMIT"); err != nil {
		return err
	}
	committed = true
	for _, run := range runs {
		if run.Status == "running" {
			s.activeID = run.ID
		} else if s.activeID == run.ID {
			s.activeID = ""
		}
	}
	return nil
}

func (s *Store) query(sql string, detail bool) ([]Run, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db == 0 {
		return nil, os.ErrClosed
	}
	q, err := syscall.BytePtrFromString(sql)
	if err != nil {
		return nil, err
	}
	var stmt uintptr
	rc, _, _ := s.dll.NewProc("sqlite3_prepare_v2").Call(s.db, uintptr(unsafe.Pointer(q)), uintptr(len(sql)), uintptr(unsafe.Pointer(&stmt)), 0)
	if err := s.check(rc); err != nil {
		return nil, err
	}
	defer s.dll.NewProc("sqlite3_finalize").Call(stmt)
	column := func(i uintptr) ([]byte, error) {
		p, _, _ := s.dll.NewProc("sqlite3_column_blob").Call(stmt, i)
		n, _, _ := s.dll.NewProc("sqlite3_column_bytes").Call(stmt, i)
		if p == 0 || n == 0 {
			return nil, errors.New("пустая запись в истории")
		}
		b := make([]byte, n)
		kernel.NewProc("RtlMoveMemory").Call(uintptr(unsafe.Pointer(&b[0])), p, n)
		return b, nil
	}
	rows := []Run{}
	for {
		rc, _, _ = s.dll.NewProc("sqlite3_step").Call(stmt)
		if rc == 101 {
			return rows, nil
		}
		if rc != 100 {
			return nil, s.check(rc)
		}
		var r Run
		b, err := column(0)
		if err != nil {
			return nil, err
		}
		if err = json.Unmarshal(b, &r); err != nil {
			return nil, err
		}
		if s.activeID != "" && s.activeID == r.ID {
			r.Status = "running"
		}
		if detail {
			b, err = column(1)
			if err != nil {
				return nil, err
			}
			if err = json.Unmarshal(b, &r.Points); err != nil {
				return nil, err
			}
		}
		rows = append(rows, r)
	}
}

func (s *Store) List() ([]Run, error) {
	return s.query("SELECT summary FROM attempts ORDER BY rowid DESC", false)
}

func (s *Store) Get(id string) (Run, error) {
	rows, err := s.query("SELECT summary,points FROM attempts WHERE id=CAST("+blob([]byte(id))+" AS TEXT)", true)
	if err != nil {
		return Run{}, err
	}
	if len(rows) == 0 {
		return Run{}, os.ErrNotExist
	}
	return rows[0], nil
}
