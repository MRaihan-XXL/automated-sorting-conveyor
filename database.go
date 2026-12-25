package main

import (
	"database/sql"
	"fmt"
	"regexp"
	"time"

	mysqlDriver "github.com/go-sql-driver/mysql"
	"golang.org/x/crypto/bcrypt"
)

type Database struct {
	db *sql.DB
}

func OpenDatabase(config DatabaseConfig) (*Database, error) {
	if !regexp.MustCompile(`^[A-Za-z0-9_]+$`).MatchString(config.Name) {
		return nil, fmt.Errorf("nama database tidak valid")
	}

	adminConfig := mysqlDriver.NewConfig()
	adminConfig.User = config.User
	adminConfig.Passwd = config.Password
	adminConfig.Net = "tcp"
	adminConfig.Addr = fmt.Sprintf("%s:%d", config.Host, config.Port)
	adminConfig.ParseTime = true

	adminDB, err := sql.Open("mysql", adminConfig.FormatDSN())
	if err != nil {
		return nil, err
	}
	defer adminDB.Close()
	if err := adminDB.Ping(); err != nil {
		return nil, fmt.Errorf("gagal terhubung ke MySQL: %w", err)
	}
	if _, err := adminDB.Exec("CREATE DATABASE IF NOT EXISTS `" + config.Name + "` CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci"); err != nil {
		return nil, fmt.Errorf("gagal membuat database %s: %w", config.Name, err)
	}

	adminConfig.DBName = config.Name
	db, err := sql.Open("mysql", adminConfig.FormatDSN())
	if err != nil {
		return nil, err
	}
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, err
	}
	database := &Database{db: db}
	if err := database.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	return database, nil
}

func (d *Database) Close() error { return d.db.Close() }

func (d *Database) migrate() error {
	statements := []string{
		`CREATE TABLE IF NOT EXISTS users (
 id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
 username VARCHAR(100) NOT NULL,
 password_hash TEXT NOT NULL,
 created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
 PRIMARY KEY(id),
 UNIQUE KEY users_username_idx(username)) ENGINE=InnoDB`,
		`CREATE TABLE IF NOT EXISTS login_sessions (
 token VARCHAR(64) NOT NULL,
 user_id BIGINT UNSIGNED NOT NULL,
 expires_at DATETIME NOT NULL,
 created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
 PRIMARY KEY(token),
 KEY login_sessions_user_idx(user_id),
 CONSTRAINT login_sessions_user_fk FOREIGN KEY(user_id) REFERENCES users(id)) ENGINE=InnoDB`,
		`CREATE TABLE IF NOT EXISTS conveyor_sessions (
 id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
 name VARCHAR(255) NOT NULL,
 status VARCHAR(20) NOT NULL DEFAULT 'active',
 started_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
 ended_at DATETIME NULL,
 PRIMARY KEY(id),
 KEY conveyor_sessions_status_idx(status)) ENGINE=InnoDB`,
		`CREATE TABLE IF NOT EXISTS conveyor_readings (
 id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
 session_id BIGINT UNSIGNED NOT NULL,
 masuk BIGINT UNSIGNED NOT NULL,
 normal BIGINT UNSIGNED NOT NULL,
 reject BIGINT UNSIGNED NOT NULL,
 tinggi DOUBLE NOT NULL,
 ldr INTEGER NOT NULL,
 hasil VARCHAR(50) NOT NULL,
 recorded_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
 PRIMARY KEY(id),
 KEY readings_session_idx(session_id),
 CONSTRAINT readings_session_fk FOREIGN KEY(session_id) REFERENCES conveyor_sessions(id)) ENGINE=InnoDB`,
	}
	for _, statement := range statements {
		if _, err := d.db.Exec(statement); err != nil {
			return err
		}
	}
	return nil
}

func (d *Database) EnsureUser(username, password string) (int64, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return 0, err
	}
	if _, err = d.db.Exec(`INSERT INTO users(username,password_hash) VALUES(?,?)
ON DUPLICATE KEY UPDATE password_hash=VALUES(password_hash)`, username, string(hash)); err != nil {
		return 0, err
	}
	return d.userID(username)
}

func (d *Database) userID(username string) (int64, error) {
	var id int64
	err := d.db.QueryRow("SELECT id FROM users WHERE username=?", username).Scan(&id)
	return id, err
}

func (d *Database) Authenticate(username, password string) (int64, error) {
	var id int64
	var hash string
	if err := d.db.QueryRow("SELECT id,password_hash FROM users WHERE username=?", username).Scan(&id, &hash); err != nil {
		return 0, err
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) != nil {
		return 0, fmt.Errorf("credentials rejected")
	}
	return id, nil
}

func (d *Database) CreateLoginSession(token string, userID int64, ttl time.Duration) error {
	_, err := d.db.Exec("INSERT INTO login_sessions(token,user_id,expires_at) VALUES(?,?,?)",
		token, userID, time.Now().Add(ttl))
	return err
}

func (d *Database) ValidLoginSession(token string) bool {
	if token == "" {
		return false
	}
	var expires time.Time
	err := d.db.QueryRow("SELECT expires_at FROM login_sessions WHERE token=?", token).Scan(&expires)
	return err == nil && time.Now().Before(expires)
}

func (d *Database) DeleteLoginSession(token string) error {
	_, err := d.db.Exec("DELETE FROM login_sessions WHERE token=?", token)
	return err
}

func (d *Database) StartConveyorSession(name string) (int64, error) {
	_, _ = d.db.Exec("UPDATE conveyor_sessions SET status='closed',ended_at=CURRENT_TIMESTAMP WHERE status='active'")
	res, err := d.db.Exec("INSERT INTO conveyor_sessions(name,status) VALUES(?,'active')", name)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (d *Database) StopConveyorSession() error {
	_, err := d.db.Exec("UPDATE conveyor_sessions SET status='closed',ended_at=CURRENT_TIMESTAMP WHERE status='active'")
	return err
}

func (d *Database) ActiveConveyorSessionID() (int64, bool) {
	var id int64
	err := d.db.QueryRow("SELECT id FROM conveyor_sessions WHERE status='active' LIMIT 1").Scan(&id)
	return id, err == nil
}

func (d *Database) InsertReading(sessionID int64, data ConveyorData) error {
	_, err := d.db.Exec(`INSERT INTO conveyor_readings
(session_id,masuk,normal,reject,tinggi,ldr,hasil) VALUES(?,?,?,?,?,?,?)`,
		sessionID, data.Masuk, data.Normal, data.Reject, data.Tinggi, data.Ldr, data.Hasil)
	return err
}

type ConveyorSessionRecord struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	Status  string `json:"status"`
	Started string `json:"started_at"`
	Ended   string `json:"ended_at"`
}

type ConveyorReadingRecord struct {
	ID         int64   `json:"id"`
	SessionID  int64   `json:"session_id"`
	Masuk      uint64  `json:"masuk"`
	Normal     uint64  `json:"normal"`
	Reject     uint64  `json:"reject"`
	Tinggi     float64 `json:"tinggi"`
	Ldr        int     `json:"ldr"`
	Hasil      string  `json:"hasil"`
	RecordedAt string  `json:"recorded_at"`
}

func (d *Database) ListConveyorSessions() ([]ConveyorSessionRecord, error) {
	rows, err := d.db.Query(`SELECT id,name,status,
COALESCE(DATE_FORMAT(started_at,'%Y-%m-%d %H:%i:%s'),''),
COALESCE(DATE_FORMAT(ended_at,'%Y-%m-%d %H:%i:%s'),'')
FROM conveyor_sessions ORDER BY id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var sessions []ConveyorSessionRecord
	for rows.Next() {
		var session ConveyorSessionRecord
		if err := rows.Scan(&session.ID, &session.Name, &session.Status, &session.Started, &session.Ended); err != nil {
			return nil, err
		}
		sessions = append(sessions, session)
	}
	return sessions, rows.Err()
}

func (d *Database) ListConveyorReadings(sessionID int64) ([]ConveyorReadingRecord, error) {
	rows, err := d.db.Query(`SELECT id,session_id,masuk,normal,reject,tinggi,ldr,hasil,
COALESCE(DATE_FORMAT(recorded_at,'%Y-%m-%d %H:%i:%s'),'')
FROM conveyor_readings WHERE session_id=? ORDER BY id DESC LIMIT 500`, sessionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var readings []ConveyorReadingRecord
	for rows.Next() {
		var reading ConveyorReadingRecord
		if err := rows.Scan(&reading.ID, &reading.SessionID, &reading.Masuk, &reading.Normal,
			&reading.Reject, &reading.Tinggi, &reading.Ldr, &reading.Hasil, &reading.RecordedAt); err != nil {
			return nil, err
		}
		readings = append(readings, reading)
	}
	return readings, rows.Err()
}
