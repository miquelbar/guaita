package managed

import (
	"bufio"
	"encoding/json"
	"io"
	"time"

	"guaita/request"
)

// Import an explicit adapter export into a new session before it is visible.
// This copies messages only. The previous process and its grants stay separate.
func (o owner) importHistory(r io.Reader) error {
	tx, err := o.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	scanner := bufio.NewScanner(r)
	scanner.Buffer(nil, 2<<20)
	count := 0
	for scanner.Scan() {
		var row request.ChatRow
		if json.Unmarshal(scanner.Bytes(), &row) != nil || row.ID == "" || len(row.ID) > 240 || row.Text == "" || len(row.Text) > 1<<20 || (row.Role != "agent" && row.Role != "user" && row.Role != "terminal") {
			return request.ErrInvalid
		}
		if row.Timestamp != "" {
			if _, err = time.Parse(time.RFC3339Nano, row.Timestamp); err != nil {
				return request.ErrInvalid
			}
		}
		_, err = tx.Exec("INSERT INTO events(session,event,role,body,stamp) VALUES(?,?,?,?,?)", o.id, "import:"+row.ID, row.Role, row.Text, row.Timestamp)
		if err != nil {
			return err
		}
		count++
	}
	if err = scanner.Err(); err != nil {
		return err
	}
	if count == 0 {
		return request.ErrInvalid
	}
	return tx.Commit()
}
