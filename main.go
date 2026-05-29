package main

import (
	"database/sql"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

type Session struct {
	ID         int64  `json:"id"`
	SessionNum string `json:"session_num"`
	BookTitle  string `json:"book_title"`
	Host       string `json:"host"`
	StartDate  string `json:"start_date"`
	EndDate    string `json:"end_date"`
	AdminToken string `json:"admin_token,omitempty"`
}

type Note struct {
	ID          int64  `json:"id"`
	SessionID   int64  `json:"session_id"`
	Nickname    string `json:"nickname"`
	Content     string `json:"content"`
	SubmittedAt string `json:"submitted_at"`
	IsFeatured  bool   `json:"is_featured"`
	LikeCount   int    `json:"like_count"`
}

type Comment struct {
	ID          int64  `json:"id"`
	NoteID      int64  `json:"note_id"`
	Nickname    string `json:"nickname"`
	Content     string `json:"content"`
	CreatedAt   string `json:"created_at"`
	NoteOwner   string `json:"note_owner,omitempty"`
}

type Like struct {
	NoteID   int64  `json:"note_id"`
	Nickname string `json:"nickname"`
}

type Stats struct {
	SubmitterCount int `json:"submitter_count"`
	CommentCount   int `json:"comment_count"`
}

var db *sql.DB

func main() {
	port := flag.Int("port", 7400, "server port")
	flag.Parse()

	var err error
	db, err = sql.Open("sqlite3", "./readingclub.db")
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	if err := initDB(); err != nil {
		log.Fatal(err)
	}

	http.HandleFunc("/", serveIndex)
	http.HandleFunc("/api/sessions", handleSessions)
	http.HandleFunc("/api/sessions/", handleSessionByID)
	http.HandleFunc("/api/notes", handleNotes)
	http.HandleFunc("/api/notes/", handleNoteByID)
	http.HandleFunc("/api/comments", handleComments)
	http.HandleFunc("/api/likes", handleLikes)
	http.HandleFunc("/api/stats/", handleStats)
	http.HandleFunc("/static/", serveStatic)

	addr := fmt.Sprintf(":%d", *port)
	log.Printf("Server starting on http://localhost%s", addr)
	log.Fatal(http.ListenAndServe(addr, nil))
}

func initDB() error {
	schema := `
	CREATE TABLE IF NOT EXISTS sessions (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		session_num TEXT NOT NULL UNIQUE,
		book_title TEXT NOT NULL,
		host TEXT NOT NULL,
		start_date TEXT NOT NULL,
		end_date TEXT NOT NULL,
		admin_token TEXT NOT NULL
	);

	CREATE TABLE IF NOT EXISTS notes (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		session_id INTEGER NOT NULL,
		nickname TEXT NOT NULL,
		content TEXT NOT NULL,
		submitted_at TEXT NOT NULL,
		is_featured INTEGER DEFAULT 0,
		FOREIGN KEY (session_id) REFERENCES sessions(id),
		UNIQUE(session_id, nickname)
	);

	CREATE TABLE IF NOT EXISTS comments (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		note_id INTEGER NOT NULL,
		nickname TEXT NOT NULL,
		content TEXT NOT NULL,
		created_at TEXT NOT NULL,
		FOREIGN KEY (note_id) REFERENCES notes(id)
	);

	CREATE TABLE IF NOT EXISTS likes (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		note_id INTEGER NOT NULL,
		nickname TEXT NOT NULL,
		created_at TEXT NOT NULL,
		FOREIGN KEY (note_id) REFERENCES notes(id)
	);

	CREATE INDEX IF NOT EXISTS idx_notes_session ON notes(session_id);
	CREATE INDEX IF NOT EXISTS idx_comments_note ON comments(note_id);
	CREATE INDEX IF NOT EXISTS idx_likes_note ON likes(note_id);
	`
	_, err := db.Exec(schema)
	if err != nil {
		return err
	}

	db.Exec(`ALTER TABLE sessions ADD COLUMN admin_token TEXT DEFAULT ''`)

	return nil
}

func generateToken() string {
	b := make([]byte, 16)
	for i := range b {
		b[i] = byte((i * 17) % 256)
	}
	return fmt.Sprintf("%x", b)
}

func serveIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	http.ServeFile(w, r, "./static/index.html")
}

func serveStatic(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/static/")
	fp := filepath.Join("./static", path)
	if _, err := os.Stat(fp); os.IsNotExist(err) {
		http.NotFound(w, r)
		return
	}
	http.ServeFile(w, r, fp)
}

func jsonResponse(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}

func errorResponse(w http.ResponseWriter, status int, msg string) {
	jsonResponse(w, status, map[string]string{"error": msg})
}

func handleSessions(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		rows, err := db.Query(`SELECT id, session_num, book_title, host, start_date, end_date FROM sessions ORDER BY id DESC`)
		if err != nil {
			errorResponse(w, http.StatusInternalServerError, err.Error())
			return
		}
		defer rows.Close()

		sessions := []Session{}
		for rows.Next() {
			var s Session
			if err := rows.Scan(&s.ID, &s.SessionNum, &s.BookTitle, &s.Host, &s.StartDate, &s.EndDate); err != nil {
				errorResponse(w, http.StatusInternalServerError, err.Error())
				return
			}
			sessions = append(sessions, s)
		}
		jsonResponse(w, http.StatusOK, sessions)

	case http.MethodPost:
		var s Session
		if err := json.NewDecoder(r.Body).Decode(&s); err != nil {
			errorResponse(w, http.StatusBadRequest, "Invalid request body")
			return
		}
		if s.SessionNum == "" || s.BookTitle == "" || s.Host == "" || s.StartDate == "" || s.EndDate == "" {
			errorResponse(w, http.StatusBadRequest, "All fields are required")
			return
		}

		s.AdminToken = generateToken()

		res, err := db.Exec(`INSERT INTO sessions (session_num, book_title, host, start_date, end_date, admin_token) VALUES (?, ?, ?, ?, ?, ?)`,
			s.SessionNum, s.BookTitle, s.Host, s.StartDate, s.EndDate, s.AdminToken)
		if err != nil {
			if strings.Contains(err.Error(), "UNIQUE constraint failed") {
				errorResponse(w, http.StatusConflict, "Session number already exists")
				return
			}
			errorResponse(w, http.StatusInternalServerError, err.Error())
			return
		}
		s.ID, _ = res.LastInsertId()
		jsonResponse(w, http.StatusCreated, s)

	default:
		errorResponse(w, http.StatusMethodNotAllowed, "Method not allowed")
	}
}

func handleSessionByID(w http.ResponseWriter, r *http.Request) {
	idStr := strings.TrimPrefix(r.URL.Path, "/api/sessions/")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		errorResponse(w, http.StatusBadRequest, "Invalid session ID")
		return
	}

	switch r.Method {
	case http.MethodGet:
		var s Session
		err := db.QueryRow(`SELECT id, session_num, book_title, host, start_date, end_date FROM sessions WHERE id = ?`, id).
			Scan(&s.ID, &s.SessionNum, &s.BookTitle, &s.Host, &s.StartDate, &s.EndDate)
		if err == sql.ErrNoRows {
			errorResponse(w, http.StatusNotFound, "Session not found")
			return
		}
		if err != nil {
			errorResponse(w, http.StatusInternalServerError, err.Error())
			return
		}
		jsonResponse(w, http.StatusOK, s)

	case http.MethodPut:
		var s Session
		if err := json.NewDecoder(r.Body).Decode(&s); err != nil {
			errorResponse(w, http.StatusBadRequest, "Invalid request body")
			return
		}
		_, err := db.Exec(`UPDATE sessions SET session_num=?, book_title=?, host=?, start_date=?, end_date=? WHERE id=?`,
			s.SessionNum, s.BookTitle, s.Host, s.StartDate, s.EndDate, id)
		if err != nil {
			errorResponse(w, http.StatusInternalServerError, err.Error())
			return
		}
		s.ID = id
		jsonResponse(w, http.StatusOK, s)

	case http.MethodDelete:
		_, err := db.Exec(`DELETE FROM sessions WHERE id=?`, id)
		if err != nil {
			errorResponse(w, http.StatusInternalServerError, err.Error())
			return
		}
		w.WriteHeader(http.StatusNoContent)

	default:
		errorResponse(w, http.StatusMethodNotAllowed, "Method not allowed")
	}
}

func handleNotes(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		sessionIDStr := r.URL.Query().Get("session_id")
		if sessionIDStr == "" {
			errorResponse(w, http.StatusBadRequest, "session_id is required")
			return
		}
		sessionID, err := strconv.ParseInt(sessionIDStr, 10, 64)
		if err != nil {
			errorResponse(w, http.StatusBadRequest, "Invalid session_id")
			return
		}

		rows, err := db.Query(`
			SELECT n.id, n.session_id, n.nickname, n.content, n.submitted_at, n.is_featured,
				   COALESCE(l.like_count, 0) as like_count
			FROM notes n
			LEFT JOIN (SELECT note_id, COUNT(*) as like_count FROM likes GROUP BY note_id) l ON n.id = l.note_id
			WHERE n.session_id = ?
			ORDER BY n.submitted_at DESC`, sessionID)
		if err != nil {
			errorResponse(w, http.StatusInternalServerError, err.Error())
			return
		}
		defer rows.Close()

		notes := []Note{}
		for rows.Next() {
			var n Note
			var featuredInt int
			if err := rows.Scan(&n.ID, &n.SessionID, &n.Nickname, &n.Content, &n.SubmittedAt, &featuredInt, &n.LikeCount); err != nil {
				errorResponse(w, http.StatusInternalServerError, err.Error())
				return
			}
			n.IsFeatured = featuredInt == 1
			notes = append(notes, n)
		}
		jsonResponse(w, http.StatusOK, notes)

	case http.MethodPost:
		var n Note
		if err := json.NewDecoder(r.Body).Decode(&n); err != nil {
			errorResponse(w, http.StatusBadRequest, "Invalid request body")
			return
		}
		if n.SessionID == 0 || n.Nickname == "" || n.Content == "" {
			errorResponse(w, http.StatusBadRequest, "session_id, nickname and content are required")
			return
		}
		n.SubmittedAt = time.Now().Format("2006-01-02 15:04:05")

		res, err := db.Exec(`INSERT INTO notes (session_id, nickname, content, submitted_at) VALUES (?, ?, ?, ?)`,
			n.SessionID, n.Nickname, n.Content, n.SubmittedAt)
		if err != nil {
			if strings.Contains(err.Error(), "UNIQUE constraint failed") {
				errorResponse(w, http.StatusConflict, "You have already submitted a note for this session")
				return
			}
			errorResponse(w, http.StatusInternalServerError, err.Error())
			return
		}
		n.ID, _ = res.LastInsertId()
		n.IsFeatured = false
		n.LikeCount = 0
		jsonResponse(w, http.StatusCreated, n)

	default:
		errorResponse(w, http.StatusMethodNotAllowed, "Method not allowed")
	}
}

func handleNoteByID(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/api/notes/")
	parts := strings.Split(path, "/")
	if len(parts) < 1 {
		errorResponse(w, http.StatusBadRequest, "Invalid note ID")
		return
	}

	id, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		errorResponse(w, http.StatusBadRequest, "Invalid note ID")
		return
	}

	if len(parts) >= 2 && parts[1] == "feature" {
		handleNoteFeature(w, r, id)
		return
	}

	errorResponse(w, http.StatusNotFound, "Not found")
}

func handleNoteFeature(w http.ResponseWriter, r *http.Request, noteID int64) {
	if r.Method != http.MethodPost {
		errorResponse(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	var req struct {
		AdminToken string `json:"admin_token"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		errorResponse(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	if req.AdminToken == "" {
		errorResponse(w, http.StatusBadRequest, "admin_token is required")
		return
	}

	var sessionToken string
	err := db.QueryRow(`
		SELECT s.admin_token
		FROM notes n
		JOIN sessions s ON n.session_id = s.id
		WHERE n.id = ?`, noteID).Scan(&sessionToken)
	if err == sql.ErrNoRows {
		errorResponse(w, http.StatusNotFound, "Note not found")
		return
	}
	if err != nil {
		errorResponse(w, http.StatusInternalServerError, err.Error())
		return
	}

	if sessionToken != req.AdminToken {
		errorResponse(w, http.StatusForbidden, "Invalid admin token")
		return
	}

	_, err = db.Exec(`UPDATE notes SET is_featured = 1 - is_featured WHERE id = ?`, noteID)
	if err != nil {
		errorResponse(w, http.StatusInternalServerError, err.Error())
		return
	}

	var featuredInt int
	db.QueryRow(`SELECT is_featured FROM notes WHERE id = ?`, noteID).Scan(&featuredInt)

	jsonResponse(w, http.StatusOK, map[string]interface{}{
		"id":          noteID,
		"is_featured": featuredInt == 1,
	})
}

func handleComments(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		noteIDStr := r.URL.Query().Get("note_id")
		if noteIDStr == "" {
			errorResponse(w, http.StatusBadRequest, "note_id is required")
			return
		}
		noteID, err := strconv.ParseInt(noteIDStr, 10, 64)
		if err != nil {
			errorResponse(w, http.StatusBadRequest, "Invalid note_id")
			return
		}

		rows, err := db.Query(`
			SELECT c.id, c.note_id, c.nickname, c.content, c.created_at, n.nickname as note_owner
			FROM comments c
			JOIN notes n ON c.note_id = n.id
			WHERE c.note_id = ?
			ORDER BY c.created_at ASC`, noteID)
		if err != nil {
			errorResponse(w, http.StatusInternalServerError, err.Error())
			return
		}
		defer rows.Close()

		comments := []Comment{}
		for rows.Next() {
			var c Comment
			if err := rows.Scan(&c.ID, &c.NoteID, &c.Nickname, &c.Content, &c.CreatedAt, &c.NoteOwner); err != nil {
				errorResponse(w, http.StatusInternalServerError, err.Error())
				return
			}
			comments = append(comments, c)
		}
		jsonResponse(w, http.StatusOK, comments)

	case http.MethodPost:
		var c Comment
		if err := json.NewDecoder(r.Body).Decode(&c); err != nil {
			errorResponse(w, http.StatusBadRequest, "Invalid request body")
			return
		}
		if c.NoteID == 0 || c.Nickname == "" || c.Content == "" {
			errorResponse(w, http.StatusBadRequest, "note_id, nickname and content are required")
			return
		}

		var noteOwner string
		err := db.QueryRow(`SELECT nickname FROM notes WHERE id = ?`, c.NoteID).Scan(&noteOwner)
		if err == sql.ErrNoRows {
			errorResponse(w, http.StatusNotFound, "Note not found")
			return
		}
		if err != nil {
			errorResponse(w, http.StatusInternalServerError, err.Error())
			return
		}

		if noteOwner == c.Nickname {
			errorResponse(w, http.StatusForbidden, "You cannot comment on your own note")
			return
		}

		c.CreatedAt = time.Now().Format("2006-01-02 15:04:05")
		res, err := db.Exec(`INSERT INTO comments (note_id, nickname, content, created_at) VALUES (?, ?, ?, ?)`,
			c.NoteID, c.Nickname, c.Content, c.CreatedAt)
		if err != nil {
			errorResponse(w, http.StatusInternalServerError, err.Error())
			return
		}
		c.ID, _ = res.LastInsertId()
		c.NoteOwner = noteOwner
		jsonResponse(w, http.StatusCreated, c)

	default:
		errorResponse(w, http.StatusMethodNotAllowed, "Method not allowed")
	}
}

func handleLikes(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		noteIDStr := r.URL.Query().Get("note_id")
		if noteIDStr == "" {
			errorResponse(w, http.StatusBadRequest, "note_id is required")
			return
		}
		noteID, err := strconv.ParseInt(noteIDStr, 10, 64)
		if err != nil {
			errorResponse(w, http.StatusBadRequest, "Invalid note_id")
			return
		}

		var count int
		err = db.QueryRow(`SELECT COUNT(*) FROM likes WHERE note_id = ?`, noteID).Scan(&count)
		if err != nil {
			errorResponse(w, http.StatusInternalServerError, err.Error())
			return
		}

		jsonResponse(w, http.StatusOK, map[string]interface{}{
			"note_id":    noteID,
			"like_count": count,
		})

	case http.MethodPost:
		var l Like
		if err := json.NewDecoder(r.Body).Decode(&l); err != nil {
			errorResponse(w, http.StatusBadRequest, "Invalid request body")
			return
		}
		if l.NoteID == 0 || l.Nickname == "" {
			errorResponse(w, http.StatusBadRequest, "note_id and nickname are required")
			return
		}

		var noteOwner string
		err := db.QueryRow(`SELECT nickname FROM notes WHERE id = ?`, l.NoteID).Scan(&noteOwner)
		if err == sql.ErrNoRows {
			errorResponse(w, http.StatusNotFound, "Note not found")
			return
		}
		if err != nil {
			errorResponse(w, http.StatusInternalServerError, err.Error())
			return
		}

		if noteOwner == l.Nickname {
			errorResponse(w, http.StatusForbidden, "You cannot like your own note")
			return
		}

		_, err = db.Exec(`INSERT INTO likes (note_id, nickname, created_at) VALUES (?, ?, ?)`,
			l.NoteID, l.Nickname, time.Now().Format("2006-01-02 15:04:05"))
		if err != nil {
			errorResponse(w, http.StatusInternalServerError, err.Error())
			return
		}

		var count int
		db.QueryRow(`SELECT COUNT(*) FROM likes WHERE note_id = ?`, l.NoteID).Scan(&count)

		jsonResponse(w, http.StatusCreated, map[string]interface{}{
			"note_id":    l.NoteID,
			"like_count": count,
		})

	default:
		errorResponse(w, http.StatusMethodNotAllowed, "Method not allowed")
	}
}

func handleStats(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		errorResponse(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	idStr := strings.TrimPrefix(r.URL.Path, "/api/stats/")
	sessionID, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		errorResponse(w, http.StatusBadRequest, "Invalid session ID")
		return
	}

	var submitterCount int
	err = db.QueryRow(`SELECT COUNT(DISTINCT nickname) FROM notes WHERE session_id = ?`, sessionID).Scan(&submitterCount)
	if err != nil {
		errorResponse(w, http.StatusInternalServerError, err.Error())
		return
	}

	var commentCount int
	err = db.QueryRow(`
		SELECT COUNT(*) FROM comments c
		JOIN notes n ON c.note_id = n.id
		WHERE n.session_id = ?`, sessionID).Scan(&commentCount)
	if err != nil {
		errorResponse(w, http.StatusInternalServerError, err.Error())
		return
	}

	jsonResponse(w, http.StatusOK, Stats{
		SubmitterCount: submitterCount,
		CommentCount:   commentCount,
	})
}
