package storage

import "time"

// InsertNotification persists a notification and returns its ID.
func (db *DB) InsertNotification(n *Notification) (int64, error) {
	if n.Timestamp.IsZero() {
		n.Timestamp = time.Now()
	}
	result, err := db.Exec(
		`INSERT INTO notifications (title, body, severity, source, category, timestamp)
		 VALUES (?, ?, ?, ?, ?, ?)`,
		n.Title, n.Body, n.Severity, n.Source, n.Category, n.Timestamp,
	)
	if err != nil {
		return 0, err
	}
	id, _ := result.LastInsertId()
	n.ID = id
	return id, nil
}

// GetNotifications returns recent notifications (not dismissed), newest first.
func (db *DB) GetNotifications(limit int) ([]Notification, error) {
	var notifs []Notification
	err := db.Select(&notifs,
		`SELECT * FROM notifications WHERE dismissed = false
		 ORDER BY timestamp DESC LIMIT ?`, limit,
	)
	return notifs, err
}

// GetUnreadCount returns the number of unread, non-dismissed notifications.
func (db *DB) GetUnreadCount() (int, error) {
	var count int
	err := db.Get(&count,
		`SELECT COUNT(*) FROM notifications WHERE read = false AND dismissed = false`,
	)
	return count, err
}

// MarkNotificationRead marks a single notification as read.
func (db *DB) MarkNotificationRead(id int64) error {
	_, err := db.Exec(`UPDATE notifications SET read = true WHERE id = ?`, id)
	return err
}

// MarkAllRead marks all unread notifications as read.
func (db *DB) MarkAllRead() error {
	_, err := db.Exec(`UPDATE notifications SET read = true WHERE read = false`)
	return err
}

// DismissNotification hides a notification from the list.
func (db *DB) DismissNotification(id int64) error {
	_, err := db.Exec(`UPDATE notifications SET dismissed = true WHERE id = ?`, id)
	return err
}
