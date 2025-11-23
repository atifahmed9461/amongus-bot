package main

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// InitDB initializes the SQLite database and creates tables if they don't exist
func InitDB(filepath string) (*sql.DB, error) {
	db, err := sql.Open("sqlite", filepath)
	if err != nil {
		return nil, err
	}

	if err = db.Ping(); err != nil {
		return nil, err
	}

	// Configure SQLite for better concurrency and reliability
	// WAL mode allows simultaneous readers and writers
	_, err = db.Exec("PRAGMA journal_mode=WAL;")
	if err != nil {
		return nil, fmt.Errorf("failed to set WAL mode: %w", err)
	}

	// Busy timeout waits for the lock to be free instead of failing immediately
	_, err = db.Exec("PRAGMA busy_timeout=5000;")
	if err != nil {
		return nil, fmt.Errorf("failed to set busy timeout: %w", err)
	}

	// Enforce foreign keys
	_, err = db.Exec("PRAGMA foreign_keys = ON;")
	if err != nil {
		return nil, fmt.Errorf("failed to enable foreign keys: %w", err)
	}

	// Limit open connections to avoid "database is locked" errors
	// Since SQLite is a file-based DB, one writer at a time is the rule.
	// Setting this to 1 ensures the Go SQL driver serializes access.
	db.SetMaxOpenConns(1)

	// Create tables
	createConfigTable := `CREATE TABLE IF NOT EXISTS configs (
		voice_channel_id TEXT PRIMARY KEY,
		guild_id TEXT,
		message_id TEXT
	);`

	createOwnersTable := `CREATE TABLE IF NOT EXISTS owners (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		voice_channel_id TEXT,
		user_id TEXT,
		FOREIGN KEY(voice_channel_id) REFERENCES configs(voice_channel_id) ON DELETE CASCADE
	);`

	createWhitelistTable := `CREATE TABLE IF NOT EXISTS whitelist (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		voice_channel_id TEXT,
		user_id TEXT,
		FOREIGN KEY(voice_channel_id) REFERENCES configs(voice_channel_id) ON DELETE CASCADE
	);`

	createBlacklistTable := `CREATE TABLE IF NOT EXISTS blacklist (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		voice_channel_id TEXT,
		user_id TEXT,
		FOREIGN KEY(voice_channel_id) REFERENCES configs(voice_channel_id) ON DELETE CASCADE
	);`

	_, err = db.Exec(createConfigTable)
	if err != nil {
		return nil, fmt.Errorf("failed to create configs table: %w", err)
	}

	_, err = db.Exec(createOwnersTable)
	if err != nil {
		return nil, fmt.Errorf("failed to create owners table: %w", err)
	}

	_, err = db.Exec(createWhitelistTable)
	if err != nil {
		return nil, fmt.Errorf("failed to create whitelist table: %w", err)
	}

	_, err = db.Exec(createBlacklistTable)
	if err != nil {
		return nil, fmt.Errorf("failed to create blacklist table: %w", err)
	}

	return db, nil
}

// AddConfig adds or updates a voice channel configuration
func AddConfig(voiceChannelID, guildID, messageID string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	query := `INSERT INTO configs (voice_channel_id, guild_id, message_id) 
			  VALUES (?, ?, ?) 
			  ON CONFLICT(voice_channel_id) DO UPDATE SET 
			  guild_id=excluded.guild_id, message_id=excluded.message_id;`
	
	_, err := DB.ExecContext(ctx, query, voiceChannelID, guildID, messageID)
	return err
}

// AddOwner adds a user as an owner for a voice channel
func AddOwner(voiceChannelID, userID string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// Check if already owner
	var count int
	err := DB.QueryRowContext(ctx, "SELECT COUNT(*) FROM owners WHERE voice_channel_id = ? AND user_id = ?", voiceChannelID, userID).Scan(&count)
	if err != nil {
		return err
	}
	if count > 0 {
		return nil // Already owner
	}

	_, err = DB.ExecContext(ctx, "INSERT INTO owners (voice_channel_id, user_id) VALUES (?, ?)", voiceChannelID, userID)
	return err
}

// IsOwner checks if a user is an owner of the voice channel
func IsOwner(voiceChannelID, userID string) (bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var count int
	err := DB.QueryRowContext(ctx, "SELECT COUNT(*) FROM owners WHERE voice_channel_id = ? AND user_id = ?", voiceChannelID, userID).Scan(&count)
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

// GetConfig retrieves configuration for a voice channel
func GetConfig(voiceChannelID string) (string, string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var guildID, messageID string
	err := DB.QueryRowContext(ctx, "SELECT guild_id, message_id FROM configs WHERE voice_channel_id = ?", voiceChannelID).Scan(&guildID, &messageID)
	if err != nil {
		return "", "", err
	}
	return guildID, messageID, nil
}

// DeleteConfig removes a configuration and associated owners (via cascade)
func DeleteConfig(voiceChannelID string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	_, err := DB.ExecContext(ctx, "DELETE FROM configs WHERE voice_channel_id = ?", voiceChannelID)
	return err
}

// AddToList adds a user to a specific list (owners, whitelist, blacklist)
func AddToList(table, voiceChannelID, userID string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// Check if already exists
	var count int
	queryCheck := fmt.Sprintf("SELECT COUNT(*) FROM %s WHERE voice_channel_id = ? AND user_id = ?", table)
	err := DB.QueryRowContext(ctx, queryCheck, voiceChannelID, userID).Scan(&count)
	if err != nil {
		return err
	}
	if count > 0 {
		return nil // Already in list
	}

	queryInsert := fmt.Sprintf("INSERT INTO %s (voice_channel_id, user_id) VALUES (?, ?)", table)
	_, err = DB.ExecContext(ctx, queryInsert, voiceChannelID, userID)
	return err
}

// RemoveFromList removes a user from a specific list
func RemoveFromList(table, voiceChannelID, userID string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	query := fmt.Sprintf("DELETE FROM %s WHERE voice_channel_id = ? AND user_id = ?", table)
	_, err := DB.ExecContext(ctx, query, voiceChannelID, userID)
	return err
}

// GetList retrieves all users in a specific list
func GetList(table, voiceChannelID string) ([]string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	query := fmt.Sprintf("SELECT user_id FROM %s WHERE voice_channel_id = ?", table)
	rows, err := DB.QueryContext(ctx, query, voiceChannelID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var users []string
	for rows.Next() {
		var userID string
		if err := rows.Scan(&userID); err != nil {
			return nil, err
		}
		users = append(users, userID)
	}
	return users, nil
}
