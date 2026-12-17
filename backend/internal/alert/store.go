package alert

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
)

// Filter narrows an alert history query. Zero values mean "no filter".
type Filter struct {
	Limit    int
	DeviceID int64
	Source   SourceType
	Status   Status
}

// Store persists alert events and their channel delivery results.
type Store interface {
	Record(ctx context.Context, event Event) (int64, error)
	MarkDelivery(ctx context.Context, id int64, sent bool, errMessage string, at time.Time) error
	MarkTelegramDelivery(ctx context.Context, id int64, sent bool, errMessage string, at time.Time) error
	List(ctx context.Context, filter Filter) ([]Event, error)
}

type MySQLStore struct {
	db *sql.DB
}

func NewMySQLStore(db *sql.DB) *MySQLStore {
	return &MySQLStore{db: db}
}

func (s *MySQLStore) Record(ctx context.Context, event Event) (int64, error) {
	result, err := s.db.ExecContext(ctx,
		`INSERT INTO alerts_log (
			device_id, metric_type, subject_type, subject_key, subject_name, status, message
		 ) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		event.DeviceID, metricType(event.Source), string(event.Source),
		event.SubjectKey, event.SubjectName, string(event.Status), event.Message,
	)
	if err != nil {
		return 0, fmt.Errorf("record alert: %w", err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("read alert id: %w", err)
	}
	return id, nil
}

func (s *MySQLStore) MarkDelivery(ctx context.Context, id int64, sent bool, errMessage string, at time.Time) error {
	if errMessage != "" {
		errMessage = errMessage[:min(len(errMessage), 500)]
	}
	// sent_at only makes sense for a successful delivery. Failed or skipped
	// deliveries keep it NULL and are explained by error_message instead.
	sentAt := time.Time{}
	if sent {
		sentAt = at
	}
	_, err := s.db.ExecContext(ctx,
		`UPDATE alerts_log SET sent_to_wa = ?, sent_at = ?, error_message = ? WHERE id = ?`,
		boolToTinyInt(sent), nullTime(sentAt), nullString(errMessage), id,
	)
	if err != nil {
		return fmt.Errorf("update alert delivery %d: %w", id, err)
	}
	return nil
}

func (s *MySQLStore) MarkTelegramDelivery(ctx context.Context, id int64, sent bool, errMessage string, at time.Time) error {
	if errMessage != "" {
		errMessage = errMessage[:min(len(errMessage), 500)]
	}
	sentAt := time.Time{}
	if sent {
		sentAt = at
	}
	_, err := s.db.ExecContext(ctx,
		`UPDATE alerts_log SET sent_to_telegram = ?, telegram_sent_at = ?, telegram_error_message = ? WHERE id = ?`,
		boolToTinyInt(sent), nullTime(sentAt), nullString(errMessage), id,
	)
	if err != nil {
		return fmt.Errorf("update alert telegram delivery %d: %w", id, err)
	}
	return nil
}

func (s *MySQLStore) List(ctx context.Context, filter Filter) ([]Event, error) {
	limit := filter.Limit
	if limit < 1 || limit > 200 {
		limit = 50
	}

	conditions := make([]string, 0, 3)
	args := make([]any, 0, 4)
	if filter.DeviceID > 0 {
		conditions = append(conditions, `a.device_id = ?`)
		args = append(args, filter.DeviceID)
	}
	if filter.Source.Valid() {
		conditions = append(conditions, `a.subject_type = ?`)
		args = append(args, string(filter.Source))
	}
	if filter.Status.Valid() {
		conditions = append(conditions, `a.status = ?`)
		args = append(args, string(filter.Status))
	}

	query := `SELECT a.id, a.device_id, d.name, a.subject_type, a.subject_key, a.subject_name,
		        a.status, a.message, a.created_at, a.sent_to_wa, a.sent_at, a.error_message,
		        a.sent_to_telegram, a.telegram_sent_at, a.telegram_error_message
		 FROM alerts_log a
		 INNER JOIN rtrwnet_devices d ON d.id = a.device_id`
	if len(conditions) > 0 {
		query += ` WHERE ` + strings.Join(conditions, ` AND `)
	}
	query += ` ORDER BY a.id DESC LIMIT ?`
	args = append(args, limit)

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list alerts: %w", err)
	}
	defer rows.Close()

	items := make([]Event, 0)
	for rows.Next() {
		var (
			event   Event
			status  sql.NullString
			message sql.NullString
			sentAt  sql.NullTime
			errMsg  sql.NullString
			tgAt    sql.NullTime
			tgErr   sql.NullString
		)
		if err := rows.Scan(
			&event.ID, &event.DeviceID, &event.DeviceName, &event.Source, &event.SubjectKey, &event.SubjectName,
			&status, &message, &event.CreatedAt, &event.SentToWA, &sentAt, &errMsg,
			&event.SentToTG, &tgAt, &tgErr,
		); err != nil {
			return nil, fmt.Errorf("scan alert: %w", err)
		}
		event.Status = Status(status.String)
		event.Message = message.String
		if sentAt.Valid {
			event.SentAt = &sentAt.Time
		}
		event.Error = errMsg.String
		if tgAt.Valid {
			event.TelegramAt = &tgAt.Time
		}
		event.TelegramError = tgErr.String
		items = append(items, event)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate alerts: %w", err)
	}
	return items, nil
}

// LatestAnomalyAlerts returns the most recent anomaly alert timestamp keyed by
// "<deviceID>:<category>:<subjectKey>" within the requested lookback window.
func (s *MySQLStore) LatestAnomalyAlerts(ctx context.Context, since time.Time) (map[string]time.Time, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT device_id, subject_key, MAX(created_at)
		 FROM alerts_log
		 WHERE subject_type = 'anomaly' AND created_at >= ?
		 GROUP BY device_id, subject_key`,
		since.UTC(),
	)
	if err != nil {
		return nil, fmt.Errorf("list latest anomaly alerts: %w", err)
	}
	defer rows.Close()

	result := make(map[string]time.Time)
	for rows.Next() {
		var (
			deviceID   int64
			subjectKey string
			createdAt  time.Time
		)
		if err := rows.Scan(&deviceID, &subjectKey, &createdAt); err != nil {
			return nil, fmt.Errorf("scan latest anomaly alert: %w", err)
		}
		result[fmt.Sprintf("%d:%s", deviceID, subjectKey)] = createdAt.UTC()
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate latest anomaly alerts: %w", err)
	}
	return result, nil
}

func boolToTinyInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

func nullString(v string) any {
	if strings.TrimSpace(v) == "" {
		return nil
	}
	return v
}

func nullTime(v time.Time) any {
	if v.IsZero() {
		return nil
	}
	return v.UTC()
}
